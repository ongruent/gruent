package runtimes

import (
	"context"
	"fmt"
	"strings"

	"github.com/ongruent/gruent/libs/engine/routing"
	"github.com/ongruent/gruent/libs/engine/workers"
)

// Sandbox restricts what sandbox workers can reach. Production workers are not affected. Both restrictions
// are optional, so that open core and local development work without a Vault token role or a cluster network
// that enforces policies.
type Sandbox struct {
	// Tokens gives each sandbox a Vault token for its own space. Without it, sandboxes use the login that
	// production workers share, which can read every space's secrets.
	Tokens SpaceTokens
	// Network limits the network access of sandboxes. Without it, their traffic isn't restricted.
	Network *SandboxNetwork
}

// VaultTokenSecretName is the name of the Secret with a sandbox worker's own Vault token.
func VaultTokenSecretName(workerName string) string {
	return workerName + "-vault"
}

const sandboxWorkerPrefix = "sandbox-"

// SandboxWorkerName returns the name of a sandbox session's worker. Session IDs are lowercase hex, so they
// are valid in object names. Each session has its own name, so that starting one never conflicts with the
// worker of the last, which may still be draining.
func SandboxWorkerName(sessionID string) string {
	return sandboxWorkerPrefix + sessionID
}

func isSandboxWorkerName(name string) bool {
	return strings.HasPrefix(name, sandboxWorkerPrefix)
}

// sandboxPod returns a sandbox's worker as a bare Pod. Unlike a Deployment, nothing restarts or replaces it
// when it exits: the session fails, and the user can start another.
func (d *Deployer) sandboxPod(worker Worker) object {
	metadata := podMetadata(worker)
	metadata["name"], metadata["namespace"] = worker.Name, d.Config.Namespace
	spec := d.podSpec(worker)
	spec["restartPolicy"] = "Never"
	return object{"apiVersion": "v1", "kind": "Pod", "metadata": metadata, "spec": spec}
}

// WorkerStatus is what the cluster knows about a sandbox's worker. Whether the worker is ready is only known
// from its own reports.
type WorkerStatus struct {
	// Stopped says why the worker doesn't run anymore, for the user. It is empty while the worker exists and
	// has not exited.
	Stopped string
	// Waiting is the cluster's reason why the worker isn't running yet, e.g. ImagePullBackOff.
	Waiting string
}

// pod is the part of a Kubernetes Pod that SandboxStatus reads.
type pod struct {
	Status struct {
		Phase      string `json:"phase"`
		Reason     string `json:"reason"`
		Conditions []struct {
			Type   string `json:"type"`
			Status string `json:"status"`
			Reason string `json:"reason"`
		} `json:"conditions"`
		ContainerStatuses []struct {
			State struct {
				Waiting *struct {
					Reason string `json:"reason"`
				} `json:"waiting"`
				Terminated *struct {
					Reason   string `json:"reason"`
					ExitCode int    `json:"exitCode"`
				} `json:"terminated"`
			} `json:"state"`
		} `json:"containerStatuses"`
	} `json:"status"`
}

// SandboxStatus reads the status of a sandbox's worker.
func (d *Deployer) SandboxStatus(ctx context.Context, name string) (WorkerStatus, error) {
	var worker pod
	exists, err := d.Kube.Get(ctx, workerPath(d.Config.Namespace, name), &worker)
	if err != nil {
		return WorkerStatus{}, fmt.Errorf("get sandbox worker: %w", err)
	}
	if !exists {
		return WorkerStatus{Stopped: "the sandbox's worker was removed unexpectedly"}, nil
	}
	var status WorkerStatus
	for _, container := range worker.Status.ContainerStatuses {
		if terminated := container.State.Terminated; terminated != nil {
			if terminated.Reason == "OOMKilled" {
				return WorkerStatus{Stopped: "the sandbox's worker ran out of memory"}, nil
			}
			status.Stopped = fmt.Sprintf("the sandbox's worker exited unexpectedly (exit code %d)", terminated.ExitCode)
		}
		if waiting := container.State.Waiting; waiting != nil {
			status.Waiting = waiting.Reason
		}
	}
	if phase := worker.Status.Phase; phase == "Failed" || phase == "Succeeded" {
		if reason := worker.Status.Reason; reason != "" {
			status.Stopped = fmt.Sprintf("the cluster stopped the sandbox's worker (%s)", reason)
		} else if status.Stopped == "" {
			status.Stopped = "the sandbox's worker exited unexpectedly"
		}
	}
	for _, condition := range worker.Status.Conditions {
		if condition.Type == "PodScheduled" && condition.Status == "False" {
			status.Waiting = condition.Reason
		}
	}
	return status, nil
}

func isSandbox(worker Worker) bool {
	return worker.Environment == routing.EnvironmentSandbox
}

// usesSpaceToken reports whether the worker reads secrets with its own token instead of the shared login.
func (d *Deployer) usesSpaceToken(worker Worker) bool {
	return isSandbox(worker) && d.Config.Vault.Address != "" && d.Config.Sandbox.Tokens != nil
}

// restrictSandbox applies a sandbox worker's restrictions. It runs before the worker is applied, so that a
// sandbox never runs without them.
func (d *Deployer) restrictSandbox(ctx context.Context, worker Worker) error {
	if !isSandbox(worker) {
		return nil
	}
	namespace := d.Config.Namespace
	if network := d.Config.Sandbox.Network; network != nil {
		path := fmt.Sprintf("/apis/networking.k8s.io/v1/namespaces/%s/networkpolicies/%s", namespace, SandboxNetworkPolicyName)
		if err := d.Kube.Apply(ctx, path, network.policy(namespace)); err != nil {
			return fmt.Errorf("apply sandbox network policy: %w", err)
		}
	}
	if d.usesSpaceToken(worker) {
		token, err := d.Config.Sandbox.Tokens.SpaceToken(ctx, worker.SpaceID)
		if err != nil {
			return fmt.Errorf("issue sandbox vault token: %w", err)
		}
		if err := d.Kube.Apply(ctx, vaultTokenSecretPath(namespace, worker.Name), vaultTokenSecret(namespace, worker, token)); err != nil {
			return fmt.Errorf("apply sandbox vault token secret: %w", err)
		}
	}
	return nil
}

// removeVaultToken deletes the worker's own token, if it has one.
func (d *Deployer) removeVaultToken(ctx context.Context, workerName string) error {
	if err := d.Kube.Delete(ctx, vaultTokenSecretPath(d.Config.Namespace, workerName)); err != nil {
		return fmt.Errorf("delete vault token secret: %w", err)
	}
	return nil
}

func vaultTokenSecretPath(namespace, workerName string) string {
	return fmt.Sprintf("/api/v1/namespaces/%s/secrets/%s", namespace, VaultTokenSecretName(workerName))
}

func vaultTokenSecret(namespace string, worker Worker, token string) object {
	return object{
		"apiVersion": "v1",
		"kind":       "Secret",
		"metadata": object{
			"name":      VaultTokenSecretName(worker.Name),
			"namespace": namespace,
			"labels": object{
				LabelManagedBy:   FieldManager,
				LabelDeployment:  worker.DeploymentID,
				LabelEnvironment: worker.Environment,
				LabelSpace:       worker.SpaceID,
			},
		},
		"type":       "Opaque",
		"stringData": object{workers.EnvVaultToken: token},
	}
}

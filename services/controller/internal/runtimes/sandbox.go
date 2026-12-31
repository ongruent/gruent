package runtimes

import (
	"context"
	"fmt"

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

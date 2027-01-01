// Package runtimes deploys runtime workers to Kubernetes.
//
// Every production deployment gets a dedicated worker: a Kubernetes
// Deployment named deployment-<deployment ID> in the runtime namespace, with one replica. Every sandbox
// session gets a Pod of its own instead, named sandbox-<session ID>, which is never restarted. The worker's environment names the plan's storage key and version (see
// libs/engine/workers); everything else it needs comes from the plan. Publishing a new version changes the
// pod template, and the Recreate strategy stops the old worker before the new one starts, which is the
// plan's "replace" publish strategy: the old worker drains its in-flight executions within the
// termination grace period. Unpublishing deletes the Deployment.
//
// Credentials for artifact storage are kept in one Secret (runtime-artifact-storage) that the controller
// applies to the runtime namespace, and Vault credentials, with which workers resolve the secrets of their
// plan's connections, in another (runtime-vault). Sandbox workers can be restricted further (see Sandbox).
package runtimes

import (
	"context"
	"fmt"
	"strconv"

	"github.com/ongruent/gruent/libs/engine/workers"
)

// Labels of runtime worker objects.
//
// The gruent.io/ keys must stay stable. LabelDeployment is part of each Deployment's spec.selector, which
// Kubernetes treats as immutable: changing the key would make every apply to an existing worker Deployment
// fail.
const (
	LabelComponent   = "app.kubernetes.io/component"
	LabelManagedBy   = "app.kubernetes.io/managed-by"
	LabelDeployment  = "gruent.io/deployment-id"
	LabelSession     = "gruent.io/session-id"
	LabelEnvironment = "gruent.io/environment"
	LabelChannel     = "gruent.io/channel-id"
	LabelSpace       = "gruent.io/space-id"
	// AnnotationPlanVersion records the plan version a worker runs.
	AnnotationPlanVersion = "gruent.io/plan-version"
	ComponentName         = "runtime-worker"
)

// StorageSecretName is the Secret with the artifact storage credentials of runtime workers.
const StorageSecretName = "runtime-artifact-storage"

// VaultSecretName is the Secret with the Vault credentials of runtime workers.
const VaultSecretName = "runtime-vault"

// Vault is how runtime workers reach Vault to resolve connection secrets. Without an address, workers can
// only hydrate connections without secrets.
type Vault struct {
	Address  string
	Username string
	Password string
}

// Storage is how runtime workers reach artifact storage.
type Storage struct {
	Endpoint        string
	Bucket          string
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	UseSSL          bool
}

// Config configures runtime workers.
type Config struct {
	Namespace string
	Image     string
	// ImagePullPolicy is e.g. IfNotPresent for images loaded into a local kind cluster.
	ImagePullPolicy string
	Storage         Storage
	Vault           Vault
	Sandbox         Sandbox
	// SigningKeyring lists the trusted artifact signing keys: "<key ID>=<base64 public key>,…".
	SigningKeyring string
	NATSURL        string
	OtelEndpoint   string
	Environment    string
	// OverheadMiB is added to the plan's memory budget for the JVM and the runtime itself.
	OverheadMiB int
	// TerminationGraceSeconds bounds how long a replaced or unpublished worker drains executions.
	TerminationGraceSeconds int
}

// Worker is what the controller deploys for a deployment.
type Worker struct {
	// Name is the name of the worker's Kubernetes object (see WorkerName and SandboxWorkerName).
	Name         string
	DeploymentID string
	// SessionID is the session that a sandbox's worker belongs to.
	SessionID   string
	Environment string
	ChannelID   string
	SpaceID     string
	PlanVersion string
	PlanKey     string
	MemoryMiB   int
	// CPUMillis is the worker's CPU limit in thousandths of a core. Zero means no limit.
	CPUMillis int
}

// Deployer applies and deletes runtime workers.
type Deployer struct {
	Kube   *KubeClient
	Config Config
}

// WorkerName returns the name of a deployment's own worker. Deployment IDs are lowercase hex, so they are
// valid in object names.
func WorkerName(deploymentID string) string {
	return "deployment-" + deploymentID
}

// Deploy applies the deployment's worker for the plan version.
func (d *Deployer) Deploy(ctx context.Context, worker Worker) error {
	namespace := d.Config.Namespace
	if err := d.Kube.Apply(ctx, fmt.Sprintf("/api/v1/namespaces/%s/secrets/%s", namespace, StorageSecretName), d.storageSecret()); err != nil {
		return fmt.Errorf("apply artifact storage secret: %w", err)
	}
	if err := d.restrictSandbox(ctx, worker); err != nil {
		return err
	}
	if d.Config.Vault.Address != "" && !d.usesSpaceToken(worker) {
		if err := d.Kube.Apply(ctx, fmt.Sprintf("/api/v1/namespaces/%s/secrets/%s", namespace, VaultSecretName), d.vaultSecret()); err != nil {
			return fmt.Errorf("apply vault secret: %w", err)
		}
	}
	object := d.deployment(worker)
	if isSandbox(worker) {
		object = d.sandboxPod(worker)
	}
	if err := d.Kube.Apply(ctx, workerPath(namespace, worker.Name), object); err != nil {
		return fmt.Errorf("apply runtime worker: %w", err)
	}
	return nil
}

// Remove deletes a worker by name. A missing worker is not an error.
func (d *Deployer) Remove(ctx context.Context, name string) error {
	if err := d.Kube.Delete(ctx, workerPath(d.Config.Namespace, name)); err != nil {
		return fmt.Errorf("delete runtime worker: %w", err)
	}
	return d.removeVaultToken(ctx, name)
}

func workerPath(namespace, name string) string {
	if isSandboxWorkerName(name) {
		return fmt.Sprintf("/api/v1/namespaces/%s/pods/%s", namespace, name)
	}
	return fmt.Sprintf("/apis/apps/v1/namespaces/%s/deployments/%s", namespace, name)
}

type object = map[string]any

func (d *Deployer) storageSecret() object {
	return object{
		"apiVersion": "v1",
		"kind":       "Secret",
		"metadata": object{
			"name":      StorageSecretName,
			"namespace": d.Config.Namespace,
			"labels":    object{LabelManagedBy: FieldManager},
		},
		"type": "Opaque",
		"stringData": object{
			workers.EnvStorageAccessKeyID:     d.Config.Storage.AccessKeyID,
			workers.EnvStorageSecretAccessKey: d.Config.Storage.SecretAccessKey,
		},
	}
}

func (d *Deployer) vaultSecret() object {
	return object{
		"apiVersion": "v1",
		"kind":       "Secret",
		"metadata": object{
			"name":      VaultSecretName,
			"namespace": d.Config.Namespace,
			"labels":    object{LabelManagedBy: FieldManager},
		},
		"type": "Opaque",
		"stringData": object{
			workers.EnvVaultUsername: d.Config.Vault.Username,
			workers.EnvVaultPassword: d.Config.Vault.Password,
		},
	}
}

// podMetadata returns the labels and annotations of a worker's pod.
func podMetadata(worker Worker) object {
	labels := object{
		LabelComponent:   ComponentName,
		LabelManagedBy:   FieldManager,
		LabelDeployment:  worker.DeploymentID,
		LabelEnvironment: worker.Environment,
		LabelChannel:     worker.ChannelID,
		LabelSpace:       worker.SpaceID,
	}
	if worker.SessionID != "" {
		labels[LabelSession] = worker.SessionID
	}
	return object{
		"labels":      labels,
		"annotations": object{AnnotationPlanVersion: worker.PlanVersion},
	}
}

func (d *Deployer) podSpec(worker Worker) object {
	value := func(name, value string) object { return object{"name": name, "value": value} }
	fromSecret := func(name string) object {
		return object{"name": name, "valueFrom": object{"secretKeyRef": object{"name": StorageSecretName, "key": name}}}
	}
	fromVaultSecret := func(name string) object {
		return object{"name": name, "valueFrom": object{"secretKeyRef": object{"name": VaultSecretName, "key": name}}}
	}
	env := []object{
		value(workers.EnvDeploymentID, worker.DeploymentID),
		value(workers.EnvDeploymentEnvironment, worker.Environment),
		value(workers.EnvChannelID, worker.ChannelID),
		value(workers.EnvPlanKey, worker.PlanKey),
		value(workers.EnvPlanVersion, worker.PlanVersion),
		value(workers.EnvSigningKeyring, d.Config.SigningKeyring),
		value(workers.EnvStorageEndpoint, d.Config.Storage.Endpoint),
		value(workers.EnvStorageBucket, d.Config.Storage.Bucket),
		value(workers.EnvStorageRegion, d.Config.Storage.Region),
		value(workers.EnvStorageUseSSL, strconv.FormatBool(d.Config.Storage.UseSSL)),
		fromSecret(workers.EnvStorageAccessKeyID),
		fromSecret(workers.EnvStorageSecretAccessKey),
		value(workers.EnvNATSURL, d.Config.NATSURL),
		value(workers.EnvOtelEndpoint, d.Config.OtelEndpoint),
		value(workers.EnvEnvironment, d.Config.Environment),
	}
	if worker.SessionID != "" {
		env = append(env, value(workers.EnvSessionID, worker.SessionID))
	}
	if d.usesSpaceToken(worker) {
		env = append(env,
			value(workers.EnvVaultAddress, d.Config.Vault.Address),
			object{"name": workers.EnvVaultToken, "valueFrom": object{"secretKeyRef": object{"name": VaultTokenSecretName(worker.Name), "key": workers.EnvVaultToken}}},
		)
	} else if d.Config.Vault.Address != "" {
		env = append(env,
			value(workers.EnvVaultAddress, d.Config.Vault.Address),
			fromVaultSecret(workers.EnvVaultUsername),
			fromVaultSecret(workers.EnvVaultPassword),
		)
	}
	resources := object{"memory": fmt.Sprintf("%dMi", worker.MemoryMiB+d.Config.OverheadMiB)}
	if worker.CPUMillis > 0 {
		resources["cpu"] = fmt.Sprintf("%dm", worker.CPUMillis)
	}
	pullPolicy := d.Config.ImagePullPolicy
	if pullPolicy == "" {
		pullPolicy = "IfNotPresent"
	}
	return object{
		"terminationGracePeriodSeconds": d.Config.TerminationGraceSeconds,
		"automountServiceAccountToken":  false,
		"containers": []object{{
			"name":            "runtime",
			"image":           d.Config.Image,
			"imagePullPolicy": pullPolicy,
			"env":             env,
			"resources": object{
				"requests": resources,
				"limits":   resources,
			},
		}},
	}
}

func (d *Deployer) deployment(worker Worker) object {
	metadata := podMetadata(worker)
	return object{
		"apiVersion": "apps/v1",
		"kind":       "Deployment",
		"metadata": object{
			"name":        worker.Name,
			"namespace":   d.Config.Namespace,
			"labels":      metadata["labels"],
			"annotations": metadata["annotations"],
		},
		"spec": object{
			"replicas": 1,
			"selector": object{"matchLabels": object{LabelDeployment: worker.DeploymentID, LabelComponent: ComponentName}},
			// Versions never run side by side (publish strategy "replace").
			"strategy": object{"type": "Recreate"},
			"template": object{
				"metadata": metadata,
				"spec":     d.podSpec(worker),
			},
		},
	}
}

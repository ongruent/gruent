// Package workers is the contract between the controller and runtime workers (services/runtime).
//
// The controller deploys one runtime worker per deployment (a channel's production or sandbox) and configures it with environment
// variables (the names below). The worker downloads and verifies the plan from artifact storage, serves
// the channel's invocations, and reports what it serves with Observation messages, which the controller
// records as the deployment's observed state.
package workers

import (
	"fmt"
	"time"
)

// Environment variables of a runtime worker. They mirror com.gruent.runtime.RuntimeConfig.
const (
	EnvDeploymentID = "GRUENT_DEPLOYMENT_ID"
	// EnvDeploymentEnvironment is the deployment's environment (production or sandbox), as opposed to
	// EnvEnvironment, which is the platform's.
	EnvDeploymentEnvironment = "GRUENT_DEPLOYMENT_ENVIRONMENT"
	// EnvSessionID is the session that a sandbox's worker belongs to. Production workers don't have one.
	EnvSessionID      = "GRUENT_SANDBOX_SESSION_ID"
	EnvChannelID      = "GRUENT_CHANNEL_ID"
	EnvPlanKey        = "GRUENT_PLAN_KEY"
	EnvPlanVersion    = "GRUENT_PLAN_VERSION"
	EnvSigningKeyring = "ARTIFACT_SIGNING_KEYRING"
	EnvNATSURL        = "NATS_URL"
	EnvOtelEndpoint   = "OTEL_COLLECTOR_ENDPOINT"
	EnvEnvironment    = "ENVIRONMENT"

	EnvStorageEndpoint        = "ARTIFACT_STORAGE_ENDPOINT"
	EnvStorageBucket          = "ARTIFACT_STORAGE_BUCKET"
	EnvStorageRegion          = "ARTIFACT_STORAGE_REGION"
	EnvStorageAccessKeyID     = "ARTIFACT_STORAGE_ACCESS_KEY_ID"
	EnvStorageSecretAccessKey = "ARTIFACT_STORAGE_SECRET_ACCESS_KEY"
	EnvStorageUseSSL          = "ARTIFACT_STORAGE_USE_SSL"

	// Vault, from which workers resolve the secrets of their plan's connections. The worker logs in with
	// userpass credentials, or uses a token if it has one, and only needs to read key-value secrets of spaces.
	EnvVaultAddress  = "VAULT_ADDRESS"
	EnvVaultToken    = "VAULT_TOKEN"
	EnvVaultUsername = "VAULT_USERNAME"
	EnvVaultPassword = "VAULT_PASSWORD"
)

// KindObservation is the kind of Observation messages.
const KindObservation = "RuntimeObservation"

// Observation statuses. They match the controller's observed statuses.
const (
	StatusApplied = "applied"
	StatusFailed  = "failed"
	StatusStopped = "stopped"
)

// ObservationSubjects matches every worker's observation subject.
const ObservationSubjects = "gruent.v1.runtime.observations.*"

// ObservationSubject returns the NATS subject that a deployment's runtime worker reports to.
func ObservationSubject(deploymentID string) string {
	return fmt.Sprintf("gruent.v1.runtime.observations.%s", deploymentID)
}

// Observation is a runtime worker's report about the plan version it serves. A sandbox's worker repeats
// StatusApplied while it runs, because its session depends on the report and messages can be lost.
type Observation struct {
	APIVersion   string    `json:"apiVersion"`
	Kind         string    `json:"kind"`
	DeploymentID string    `json:"deploymentId"`
	SessionID    string    `json:"sessionId,omitempty"`
	ChannelID    string    `json:"channelId"`
	PlanVersion  string    `json:"planVersion"`
	Status       string    `json:"status"`
	Message      string    `json:"message,omitempty"`
	ObservedAt   time.Time `json:"observedAt"`
}

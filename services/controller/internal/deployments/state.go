// Package deployments prepares channel artifacts and records the desired deployment state.
//
// Publishing a channel compiles it, uploads its artifacts, records the resulting version as desired,
// updates the channel's routing table entry (see libs/engine/routing), and deploys the version to a
// runtime worker (see package runtimes). The observed state of a channel stays unknown until the worker
// acknowledges the version (HandleObservation, RecordObserved).
package deployments

import (
	"time"

	"github.com/ongruent/gruent/libs/engine/routing"
)

// Environments. A channel has at most one deployment in each, and they never affect each other.
const (
	EnvironmentProduction = routing.EnvironmentProduction
	EnvironmentSandbox    = routing.EnvironmentSandbox
)

// Desired states.
const (
	DesiredPublished   = "published"
	DesiredUnpublished = "unpublished"
)

// Preparation statuses.
const (
	PreparationReady  = "ready"
	PreparationFailed = "failed"
)

// Stages of artifact preparation, used to report where a preparation failed.
const (
	StageLoad    = "load"
	StageCompile = "compile"
	StageUpload  = "upload"
)

// Observed statuses, reported by runtimes.
const (
	// ObservedUnknown means that no runtime has acknowledged the channel. Uploading artifacts does not
	// change this.
	ObservedUnknown = "unknown"
	// ObservedApplied means that a runtime has applied ObservedVersion and is running it.
	ObservedApplied = "applied"
	// ObservedFailed means that a runtime failed to apply ObservedVersion.
	ObservedFailed = "failed"
	// ObservedStopped means that a runtime has stopped running the channel.
	ObservedStopped = "stopped"
)

// ArtifactRef locates an uploaded artifact.
type ArtifactRef struct {
	Version    string
	StorageKey string
}

// State is the state of one deployment: a channel in an environment.
type State struct {
	ID          string
	Environment string
	ChannelID   string
	SpaceID     string

	// Worker is the name of the runtime worker that runs the deployment, or "" if it was never deployed.
	// It is kept after unpublishing.
	Worker string

	DesiredState string
	// The artifacts of the desired version. They are nil until a version has been prepared
	// successfully. Plan is the desired version; it pins the dependency bundle.
	Plan             *ArtifactRef
	DependencyBundle *ArtifactRef
	Routing          *ArtifactRef

	// The static resource and concurrency contract of the desired version, copied from the plan.
	MemoryMiB               int
	MemoryReservationMiB    int
	CPUMillis               int // 0 means no limit
	MaxConcurrentExecutions int
	MaxQueuedExecutions     int

	PreparationStatus     string
	PreparationErrorStage string
	PreparationError      string
	PreparedAt            *time.Time

	ObservedStatus  string
	ObservedVersion string
	ObservedMessage string
	ObservedAt      *time.Time

	UpdatedAt time.Time
}

// Target returns the deployment as the target of its triggers.
func (s State) Target() routing.Target {
	return routing.Target{ChannelID: s.ChannelID, DeploymentID: s.ID, Environment: s.Environment}
}

// DesiredVersion returns the desired execution plan version, or "" if none has been prepared.
func (s State) DesiredVersion() string {
	if s.Plan == nil {
		return ""
	}
	return s.Plan.Version
}

// Converged reports whether a runtime has acknowledged applying the desired version.
func (s State) Converged() bool {
	return s.DesiredState == DesiredPublished &&
		s.Plan != nil &&
		s.ObservedStatus == ObservedApplied &&
		s.ObservedVersion == s.Plan.Version
}

// Package plan defines the artifacts that the controller compiles from a channel configuration:
//
//   - Plan: the channel graph, publish strategy, policies, payload models, and metadata. Runtimes execute it.
//   - DependencyBundle: the models, connections, secrets and certificates the plan references, so runtimes
//     can hydrate them.
//   - RoutingArtifact: the source bindings and expected input models, for source services (see
//     libs/engine/routing, which also defines the route table entries that point to it).
//
// Every artifact is versioned by the SHA-256 digest of its canonical encoding (see Encode), stored at a
// content-addressed key, and signed (see package signing). Published artifacts are therefore immutable:
// any change to the graph, dependencies or policies (including resource and concurrency values) produces
// a new version, and an unchanged channel always compiles to the same versions. Artifacts contain no
// timestamps or other per-compilation values.
//
// A Plan pins the version of its DependencyBundle, and the RoutingArtifact pins the Plan's version, so
// verifying a plan (see package signing) fixes the whole set.
package plan

import (
	"github.com/ongruent/gruent/libs/engine/routing"
	"github.com/ongruent/gruent/services/controller/internal/types"
)

// APIVersion identifies the artifact schema. Breaking changes to the schema need a new version.
const APIVersion = routing.APIVersion

// Document kinds, stored in each artifact's "kind" field.
const (
	KindPlan             = "Plan"
	KindDependencyBundle = "DependencyBundle"
	KindSourceRouting    = routing.KindSourceRouting
)

// Artifact kinds, used in artifact identities, storage keys and signatures.
const (
	ArtifactPlan             = "plan"
	ArtifactDependencyBundle = "dependency_bundle"
	ArtifactRouting          = routing.ArtifactRouting
	ArtifactRouteEntry       = routing.ArtifactRouteEntry
)

// The routing artifact and the types it shares with the plan are the contract with source services, so
// they are defined in libs/engine/routing.
type (
	ArtifactRef         = routing.ArtifactRef
	Metadata            = routing.Metadata
	RoutingArtifact     = routing.Artifact
	Bindings            = routing.Bindings
	HTTPBinding         = routing.HTTPBinding
	TimerBinding        = routing.TimerBinding
	MessageQueueBinding = routing.MessageQueueBinding
	Overflow            = routing.Overflow
	ModelReference      = routing.ModelReference
	Concurrency         = routing.Concurrency
)

// Overflow actions (see routing.Overflow).
const (
	OverflowReject = routing.OverflowReject
	OverflowSkip   = routing.OverflowSkip
	OverflowPause  = routing.OverflowPause
)

// Plan is everything a runtime needs to execute a channel, apart from hydrated dependencies.
type Plan struct {
	APIVersion      string          `json:"apiVersion"`
	Kind            string          `json:"kind"`
	Metadata        Metadata        `json:"metadata"`
	PublishStrategy PublishStrategy `json:"publishStrategy"`
	Channel         Channel         `json:"channel"`
	Bindings        Bindings        `json:"bindings"`
	Payloads        Payloads        `json:"payloads"`
	// Dependencies is the DependencyBundle of this plan revision.
	Dependencies ArtifactRef `json:"dependencies"`
	Policies     Policies    `json:"policies"`
}

// PublishStrategyReplace is the only publish strategy: a runtime that applies a new plan version stops
// admitting work to the previous version, lets its in-flight executions finish (bounded by
// policies.runtime.timeouts), and then serves the new version. Versions never run side by side.
const PublishStrategyReplace = "replace"

// PublishStrategy defines how a runtime moves from one plan version of a channel to the next.
type PublishStrategy struct {
	Mode string `json:"mode"`
}

// Channel is the channel's graph. Layout-only data, such as editor coordinates, is excluded so that it
// does not change the plan version.
type Channel struct {
	Name  string `json:"name"`
	Graph Graph  `json:"graph"`
}

// Graph is the channel DAG. Steps and edges are sorted so that their order in the editor does not
// change the plan version.
type Graph struct {
	Steps []Step `json:"steps"`
	Edges []Edge `json:"edges"`
}

// Step is a single step of the channel graph.
type Step struct {
	ID string `json:"id"`
	// Type is "<category>.<label>", e.g. "source.http-source" or "processing.transform". Steps from the
	// step library use their plugin type as the label.
	Type    string `json:"type"`
	Version string `json:"version"`
	Name    string `json:"name"`
	// Definition is the exact step library definition of the step. Steps created before the step library
	// have none.
	Definition *StepDefinition `json:"definition,omitempty"`
	// Config is the step configuration as canonical JSON.
	Config     RawJSON  `json:"config"`
	BindingRef string   `json:"bindingRef,omitempty"`
	ModelRefs  []string `json:"modelRefs"`
	// ConnectionRefs are the IDs of the connections the step uses, hydrated from the DependencyBundle.
	ConnectionRefs []string `json:"connectionRefs"`
	// Redaction lists the input values the step must redact before they leave the runtime, e.g. in logs.
	Redaction *Redaction `json:"redaction,omitempty"`
	// Compiled is step-specific data that the compiler derived from the step's configuration and
	// dependencies, as canonical JSON, e.g. the field paths an existence step checks. Its shape belongs to
	// the step's plugin version (see the compiler's per-plugin files); it is absent for other steps.
	Compiled RawJSON `json:"compiled,omitempty"`
}

// Redaction lists the sensitive fields of a step's input, resolved from a model whose every field is
// sensitive. Paths are relative to the input and use variable syntax: "password", "card.number",
// "readings[].token". The value at a path, whatever its type, is replaced with Replacement; for a path
// through an array, the field is redacted in every item.
//
// Redaction fails closed: a runtime that cannot parse the input as a JSON value records the input without
// its payload rather than unredacted.
type Redaction struct {
	ModelRef    string   `json:"modelRef"`
	Paths       []string `json:"paths"`
	Replacement string   `json:"replacement"`
}

// StepDefinition pins a step library definition: the runtime resolves exactly this plugin version and
// checks its digest.
type StepDefinition struct {
	PluginType    string `json:"pluginType"`
	PluginVersion int    `json:"pluginVersion"`
	Digest        string `json:"digest"`
}

// Output ports of conditional steps. Every edge out of a step library conditional step leaves from one of
// them, and the runtime delivers each message only along the edges of the branch it was routed to.
const (
	PortSuccess = "success"
	PortFailure = "failure"
)

// Edge connects the output of one step to the input of another.
type Edge struct {
	From     string `json:"from"`
	FromPort string `json:"fromPort"`
	To       string `json:"to"`
	ToPort   string `json:"toPort"`
}

// Payloads describes the payload of every step input and output. Runtimes validate each step's input
// against its model.
type Payloads struct {
	Steps []StepPayload `json:"steps"`
}

// StepPayload is the resolved input and output payload of a step: the model the step declares, or the one
// calculated from the source's model and the steps in between.
type StepPayload struct {
	StepID string `json:"stepId"`
	// Input is absent for source steps, whose trigger payload must match Output.
	Input  *Payload `json:"input,omitempty"`
	Output *Payload `json:"output,omitempty"`
}

// Payload is a payload type: the type's resolved shape and the model it was declared by, if any.
type Payload struct {
	TypeID   string     `json:"typeId"`
	ModelRef string     `json:"modelRef,omitempty"`
	Type     types.Type `json:"type"`
}

// Policies are the runtime and deployment policies of the channel.
type Policies struct {
	Runtime    RuntimePolicy    `json:"runtime"`
	Deployment DeploymentPolicy `json:"deployment"`
}

// ExecutionClassStandard is the only execution class for now.
const ExecutionClassStandard = "standard"

// RuntimePolicy contains the limits that runtimes enforce while executing the channel.
type RuntimePolicy struct {
	ExecutionClass string      `json:"executionClass"`
	Concurrency    Concurrency `json:"concurrency"`
	Timeouts       Timeouts    `json:"timeouts"`
	// RateLimit bounds how often triggers start executions. Without it, only Concurrency does. Only sandbox
	// plans have one (see SandboxLimits).
	RateLimit *RateLimit `json:"rateLimit,omitempty"`
}

// RateLimit bounds the executions that triggers can start in any 60 seconds, whatever their type. The
// runtime refuses further triggers and tells the source when to retry (see routing.Reply).
type RateLimit struct {
	MaxTriggersPerMinute int `json:"maxTriggersPerMinute"`
}

// Timeouts bound the duration of executions. Zero means no channel-specific limit.
type Timeouts struct {
	MaxInvocationMs int64 `json:"maxInvocationMs,omitempty"`
}

// DeploymentPolicy contains the resource contract used to place the channel on a worker.
type DeploymentPolicy struct {
	Resources Resources `json:"resources"`
}

// AllocationModeStatic is the only allocation mode: resources are fixed by the user's configuration.
const AllocationModeStatic = "static"

// Resources is the static resource contract of a channel. Its memory contract is the same for shared and
// dedicated runtimes:
//
//   - In a dedicated runtime, MemoryMiB can be used as the container memory limit.
//   - In a shared runtime (one JVM running many channels), MemoryReservationMiB is a scheduling
//     reservation against the worker's capacity (see the capacity package). It is not an independently
//     enforced per-channel memory ceiling, and channels sharing a worker are not memory-isolated from
//     each other. Only the worker's container limit is enforced.
//
// MemoryReservationMiB always equals MemoryMiB: the full budget is reserved, with no discount for
// overlapping plugins or low observed usage.
//
// CPUMillis is the CPU limit of a dedicated runtime's container, in thousandths of a core. Zero means no
// limit. Only sandbox plans have one (see SandboxLimits).
type Resources struct {
	AllocationMode       string `json:"allocationMode"`
	MemoryMiB            int    `json:"memoryMiB"`
	MemoryReservationMiB int    `json:"memoryReservationMiB"`
	CPUMillis            int    `json:"cpuMillis,omitempty"`
}

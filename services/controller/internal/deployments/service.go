package deployments

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/ongruent/gruent/libs/engine/routing"
	"github.com/ongruent/gruent/libs/engine/signing"
	"github.com/ongruent/gruent/services/controller/internal/artifacts"
	"github.com/ongruent/gruent/services/controller/internal/compiler"
	"github.com/ongruent/gruent/services/controller/internal/plan"
	"github.com/ongruent/gruent/services/controller/internal/runtimes"
	"github.com/ongruent/gruent/services/controller/internal/types"
)

// Runtimes deploys runtime workers (see package runtimes).
type Runtimes interface {
	Deploy(ctx context.Context, worker runtimes.Worker) error
	// Remove deletes a worker by name. A missing worker is not an error.
	Remove(ctx context.Context, name string) error
	// SandboxStatus returns what the cluster knows about a sandbox's worker.
	SandboxStatus(ctx context.Context, name string) (runtimes.WorkerStatus, error)
}

// ErrNotFound is returned when a channel or its deployment state does not exist.
var ErrNotFound = errors.New("not found")

// ChannelSource loads the channel to compile.
type ChannelSource interface {
	// Channel returns the compiler input for a channel, or ErrNotFound.
	Channel(ctx context.Context, channelID string) (compiler.Input, error)
	// Draft returns the compiler input for a channel with its version, or ErrNotFound.
	Draft(ctx context.Context, channelID string) (Draft, error)
}

// Draft is a channel's saved configuration.
type Draft struct {
	Input compiler.Input
	// Version is the number of the channel version that holds the configuration, or 0 if none was recorded.
	Version int
}

// Prepared is a successfully prepared version of a channel.
type Prepared struct {
	ChannelID   string
	Environment string
	SpaceID     string
	// Artifacts holds the plan, dependency bundle, payload schema and routing artifact.
	Artifacts []artifacts.Reference
	Policies  plan.Policies
}

func (p Prepared) artifact(kind string) artifacts.Reference {
	index := slices.IndexFunc(p.Artifacts, func(r artifacts.Reference) bool { return r.Kind == kind })
	if index < 0 {
		return artifacts.Reference{}
	}
	return p.Artifacts[index]
}

// Failure is a failed preparation of a channel.
type Failure struct {
	ChannelID   string
	Environment string
	SpaceID     string
	Stage       string
	Message     string
}

// Observation is a runtime's report about a deployment.
type Observation struct {
	DeploymentID string
	Status       string
	Version      string
	Message      string
}

// Store persists deployment state.
type Store interface {
	// Reserve returns the state of a channel's deployment in an environment, creating it as unpublished if
	// it does not exist. It gives a deployment its ID before a version is compiled for it.
	Reserve(ctx context.Context, channelID, environment, spaceID string) (State, error)
	// RecordPrepared records the artifacts and makes the plan the desired version.
	RecordPrepared(ctx context.Context, prepared Prepared) (State, error)
	// RecordFailure records a failed preparation, keeping the last prepared version as desired.
	RecordFailure(ctx context.Context, failure Failure) (State, error)
	// SetUnpublished sets the desired state to unpublished, or returns ErrNotFound.
	SetUnpublished(ctx context.Context, channelID, environment string) (State, error)
	// Get returns the state of a channel's deployment in an environment, or ErrNotFound.
	Get(ctx context.Context, channelID, environment string) (State, error)
	// GetByID returns the state of a deployment, or ErrNotFound.
	GetByID(ctx context.Context, deploymentID string) (State, error)
	// List returns the channel's deployments in every environment.
	List(ctx context.Context, channelID string) ([]State, error)
	// AssignWorker records the worker that runs a deployment. It returns ErrNotFound if the deployment
	// does not exist, and fails if the worker belongs to another environment.
	AssignWorker(ctx context.Context, deploymentID, worker string) (State, error)
	// DeleteAll forgets the channel's deployments, and their workers if no other deployment uses them.
	DeleteAll(ctx context.Context, channelID string) error
	// ArtifactExists reports whether a version of an artifact was prepared for the channel.
	ArtifactExists(ctx context.Context, channelID, kind, version string) (bool, error)
	// RecordObserved records a runtime's report, or returns ErrNotFound.
	RecordObserved(ctx context.Context, observation Observation) (State, error)
}

// PreparationError is returned when a channel could not be prepared. The failure is recorded in the
// deployment state.
type PreparationError struct {
	Stage string
	Err   error
}

func (e *PreparationError) Error() string {
	return fmt.Sprintf("%s failed: %v", e.Stage, e.Err)
}

func (e *PreparationError) Unwrap() error {
	return e.Err
}

// InvalidObservationError is returned when a runtime report is invalid.
type InvalidObservationError struct {
	Reason string
}

func (e *InvalidObservationError) Error() string {
	return "invalid observation: " + e.Reason
}

// Service prepares channel artifacts and records deployment state.
type Service struct {
	Channels  ChannelSource
	Resolver  compiler.Resolver
	Artifacts artifacts.Store
	Signer    *signing.Signer
	Store     Store
	Sessions  SessionStore
	// Runtimes deploys the desired version to a runtime worker. Without it, publishing only prepares
	// artifacts.
	Runtimes Runtimes
	// Requester sends invocations to runtime workers and returns their replies. Without it, timers can't be
	// triggered manually.
	Requester routing.Requester
	// SandboxLimits are the operator's limits for sandboxes. They never affect production.
	SandboxLimits plan.SandboxLimits
	// SessionPolicy is the operator's time limits for sandboxes.
	SessionPolicy SessionPolicy
}

// Publish compiles the channel, signs and uploads its artifacts, records the plan as the desired
// version of the channel's production deployment, points the deployment's routing table entry to
// the new routing artifact, and deploys it. If any stage fails, the failure is recorded and a
// *PreparationError is returned; a channel that does not compile wraps a *compiler.Error with its
// diagnostics. Publishing does not change the observed state. Sandboxes are started with StartSandbox.
func (s *Service) Publish(ctx context.Context, channelID, environment string) (State, error) {
	if environment == EnvironmentSandbox {
		return State{}, ErrSandboxSession
	}
	input, err := s.Channels.Channel(ctx, channelID)
	if err != nil {
		// Without the channel, there is no space to record a failure against.
		if errors.Is(err, ErrNotFound) {
			return State{}, err
		}
		return State{}, &PreparationError{Stage: StageLoad, Err: err}
	}

	fail := func(err *PreparationError) (State, error) {
		state, recordErr := s.Store.RecordFailure(ctx, Failure{
			ChannelID:   input.ChannelID,
			Environment: environment,
			SpaceID:     input.SpaceID,
			Stage:       err.Stage,
			Message:     err.Err.Error(),
		})
		if recordErr != nil {
			return State{}, errors.Join(err, fmt.Errorf("record failure: %w", recordErr))
		}
		return state, err
	}

	input.Environment = environment
	prepared, compiled, err := s.prepare(ctx, input, s.Resolver)
	var preparationErr *PreparationError
	if errors.As(err, &preparationErr) {
		return fail(preparationErr)
	}
	if err != nil {
		return State{}, err
	}
	state, err := s.Store.RecordPrepared(ctx, prepared)
	if err != nil {
		return State{}, err
	}

	// The routing table entry is written last, once the version is desired, so source services never
	// route to a version that is not recorded. If it fails, publishing again rewrites it.
	if err := s.putRoute(ctx, state, compiled); err != nil {
		return fail(&PreparationError{Stage: StageUpload, Err: err})
	}

	// The version is desired and routed; deploy it. The observed state changes once the worker reports
	// that it applied the plan. If deploying fails, publishing again retries it.
	if s.Runtimes != nil && state.Plan != nil {
		return s.deploy(ctx, state, runtimes.WorkerName(state.ID), "")
	}
	return state, nil
}

// prepare compiles a channel for the input's environment, and signs and uploads the artifacts. It records
// nothing. Failures are returned as a *PreparationError.
func (s *Service) prepare(ctx context.Context, input compiler.Input, resolver compiler.Resolver) (Prepared, *compiler.Artifacts, error) {
	result, err := compiler.Compile(ctx, input, resolver)
	if err != nil {
		return Prepared{}, nil, &PreparationError{Stage: StageCompile, Err: err}
	}
	if result.HasErrors() {
		return Prepared{}, nil, &PreparationError{Stage: StageCompile, Err: &compiler.Error{Diagnostics: result.Diagnostics}}
	}

	// Artifacts are uploaded after the artifacts they reference, so a reference never points to a
	// missing artifact.
	var references []artifacts.Reference
	for _, artifact := range result.Artifacts.Refs() {
		reference, err := artifacts.Upload(ctx, s.Artifacts, s.Signer, artifact.Ref, artifact.Data)
		if err != nil {
			return Prepared{}, nil, &PreparationError{Stage: StageUpload, Err: err}
		}
		references = append(references, reference)
	}
	return Prepared{
		ChannelID:   input.ChannelID,
		Environment: input.Environment,
		SpaceID:     input.SpaceID,
		Artifacts:   references,
		Policies:    result.Artifacts.Plan.Policies,
	}, result.Artifacts, nil
}

// putRoute points the deployment's routing table entry to the compiled routing artifact.
func (s *Service) putRoute(ctx context.Context, state State, compiled *compiler.Artifacts) error {
	metadata := compiled.Plan.Metadata
	return artifacts.PutRouteEntry(ctx, s.Artifacts, s.Signer, metadata, state.Target(), artifacts.Ref(metadata, plan.ArtifactRouting, compiled.EncodedRouting))
}

// deploy runs the desired version on the named worker. A sandbox's worker belongs to a session.
func (s *Service) deploy(ctx context.Context, state State, name, sessionID string) (State, error) {
	if state.Worker != name {
		// Recorded before the worker is applied, so that a worker that may exist is always known.
		assigned, err := s.Store.AssignWorker(ctx, state.ID, name)
		if err != nil {
			return state, &DeployError{Err: fmt.Errorf("record worker: %w", err)}
		}
		state = assigned
	}
	err := s.Runtimes.Deploy(ctx, runtimes.Worker{
		Name:         name,
		DeploymentID: state.ID,
		SessionID:    sessionID,
		Environment:  state.Environment,
		ChannelID:    state.ChannelID,
		SpaceID:      state.SpaceID,
		PlanVersion:  state.Plan.Version,
		PlanKey:      state.Plan.StorageKey,
		MemoryMiB:    state.MemoryMiB,
		CPUMillis:    state.CPUMillis,
	})
	if err != nil {
		return state, &DeployError{Err: err}
	}
	return state, nil
}

// DeployError is returned when a prepared version could not be deployed to a runtime worker. The version
// stays desired; publishing again retries the deployment.
type DeployError struct {
	Err error
}

func (e *DeployError) Error() string {
	return fmt.Sprintf("deploy failed: %v", e.Err)
}

func (e *DeployError) Unwrap() error {
	return e.Err
}

// DraftRequest is a soft compilation request for a whole channel.
type DraftRequest struct {
	SpaceID   string
	ChannelID string
	// Config is a draft configuration to compile instead of the saved one, or nil.
	Config []byte
}

// CompileDraft soft-compiles a channel: it runs the same validation and type resolution as Publish
// and compiles the plan and dependency bundle, but uploads nothing, records nothing, and needs no
// runtime. The versions in the result are what Publish would produce for the same configuration and
// dependencies.
func (s *Service) CompileDraft(ctx context.Context, request DraftRequest) (*compiler.Result, error) {
	input, err := s.Channels.Channel(ctx, request.ChannelID)
	if err != nil {
		return nil, err
	}
	if input.SpaceID != request.SpaceID {
		return nil, ErrNotFound
	}
	if request.Config != nil {
		input.Config = request.Config
	}
	return compiler.Compile(ctx, input, s.Resolver)
}

// InputTarget resolves the channel's published HTTP input contract without exposing its configuration.
func (s *Service) InputTarget(ctx context.Context, channelID string) (*compiler.InputTarget, error) {
	input, err := s.Channels.Channel(ctx, channelID)
	if err != nil {
		return nil, err
	}
	return compiler.ResolveInputTarget(ctx, input, s.Resolver)
}

// CompileStep soft-compiles a single step with the given upstream type context.
func (s *Service) CompileStep(ctx context.Context, spaceID string, step []byte, upstream *types.Type) (*compiler.StepResult, error) {
	return compiler.CompileStep(ctx, compiler.StepInput{SpaceID: spaceID, Step: step, UpstreamType: upstream}, s.Resolver)
}

// Unpublish sets the desired state of the channel's production deployment to unpublished and
// removes its worker and its entry in the routing table.
// Artifacts are kept, so that the observed version can still be resolved. Sandboxes are stopped with
// StopSandbox.
func (s *Service) Unpublish(ctx context.Context, channelID, environment string) (State, error) {
	if environment == EnvironmentSandbox {
		return State{}, ErrSandboxSession
	}
	state, err := s.Store.SetUnpublished(ctx, channelID, environment)
	if err != nil {
		return State{}, err
	}
	// Source services stop routing to the deployment once they reconcile. If deleting the entry fails,
	// unpublishing again retries it.
	if err := artifacts.DeleteRouteEntry(ctx, s.Artifacts, state.Target()); err != nil {
		return State{}, err
	}
	if err := s.removeWorker(ctx, state); err != nil {
		return State{}, err
	}
	return state, nil
}

func (s *Service) removeWorker(ctx context.Context, state State) error {
	if s.Runtimes == nil || state.Worker == "" {
		return nil
	}
	if err := s.Runtimes.Remove(ctx, state.Worker); err != nil {
		return &DeployError{Err: err}
	}
	return nil
}

// DeleteDeployments removes the workers, routes and state of every deployment of a channel, before the
// channel is deleted. An active sandbox session is ended first. The state is deleted last, so a failed call
// can be retried.
func (s *Service) DeleteDeployments(ctx context.Context, channelID string) error {
	if err := s.removeSandbox(ctx, channelID); err != nil {
		return err
	}
	states, err := s.Store.List(ctx, channelID)
	if err != nil {
		return err
	}
	if len(states) == 0 {
		return nil
	}
	for _, state := range states {
		if err := artifacts.DeleteRouteEntry(ctx, s.Artifacts, state.Target()); err != nil {
			return err
		}
		if err := s.removeWorker(ctx, state); err != nil {
			return err
		}
	}
	return s.Store.DeleteAll(ctx, channelID)
}

// Status returns the state of the channel's deployment in the environment, or ErrNotFound if it was never
// published there.
func (s *Service) Status(ctx context.Context, channelID, environment string) (State, error) {
	return s.Store.Get(ctx, channelID, environment)
}

// RecordObserved records a runtime's acknowledgement of a deployment. This is the boundary through which
// future runtime integration reports observed versions and status; it is the only way the observed
// state leaves "unknown". Applied and failed reports must name a plan version that was prepared for the
// channel.
func (s *Service) RecordObserved(ctx context.Context, observation Observation) (State, error) {
	statuses := []string{ObservedUnknown, ObservedApplied, ObservedFailed, ObservedStopped}
	if !slices.Contains(statuses, observation.Status) {
		return State{}, &InvalidObservationError{Reason: fmt.Sprintf("unknown status %q", observation.Status)}
	}
	if observation.Status == ObservedApplied || observation.Status == ObservedFailed {
		if observation.Version == "" {
			return State{}, &InvalidObservationError{Reason: fmt.Sprintf("status %q requires a version", observation.Status)}
		}
	}
	if observation.Version != "" {
		state, err := s.Store.GetByID(ctx, observation.DeploymentID)
		if err != nil {
			return State{}, err
		}
		exists, err := s.Store.ArtifactExists(ctx, state.ChannelID, plan.ArtifactPlan, observation.Version)
		if err != nil {
			return State{}, err
		}
		if !exists {
			return State{}, &InvalidObservationError{Reason: fmt.Sprintf("version %s was not prepared for channel %s", observation.Version, state.ChannelID)}
		}
	}
	return s.Store.RecordObserved(ctx, observation)
}

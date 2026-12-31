package deployments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ongruent/gruent/libs/engine/routing"
	"github.com/ongruent/gruent/libs/engine/signing"
)

var (
	// ErrSandboxNotRunning is returned when a manual trigger has no running sandbox to go to.
	ErrSandboxNotRunning = errors.New("the channel's sandbox is not running")
	// ErrNoTimer is returned when the channel's source is not a timer.
	ErrNoTimer = errors.New("the channel's sandbox has no timer")
)

// TriggerTimer fires the timer of a channel's sandbox once and returns the invocation ID. Sandbox workers
// don't follow their timers' schedules, so this is the only way their timers fire. The invocation is
// published like any other tick: it is skipped if the sandbox is at capacity.
func (s *Service) TriggerTimer(ctx context.Context, channelID string) (string, error) {
	if s.PublishInvocation == nil {
		return "", errors.New("NATS is not configured")
	}
	state, err := s.Store.Get(ctx, channelID, EnvironmentSandbox)
	if errors.Is(err, ErrNotFound) {
		return "", ErrSandboxNotRunning
	}
	if err != nil {
		return "", err
	}
	if !state.Converged() || state.Routing == nil {
		return "", ErrSandboxNotRunning
	}

	// The binding comes from the version that the sandbox runs, not from the current draft.
	data, err := s.Artifacts.Get(ctx, state.Routing.StorageKey)
	if err != nil {
		return "", fmt.Errorf("read routing artifact: %w", err)
	}
	if signing.Digest(data) != state.Routing.Version {
		return "", fmt.Errorf("routing artifact %s does not match version %s", state.Routing.StorageKey, state.Routing.Version)
	}
	var artifact routing.Artifact
	if err := json.Unmarshal(data, &artifact); err != nil {
		return "", fmt.Errorf("decode routing artifact: %w", err)
	}
	// A channel has exactly one source.
	if len(artifact.Bindings.Timer) == 0 {
		return "", ErrNoTimer
	}
	route := routing.TimerRoute{
		Metadata:     artifact.Metadata,
		DeploymentID: state.ID,
		Environment:  state.Environment,
		PlanVersion:  artifact.PlanVersion,
		Concurrency:  artifact.Concurrency,
		Binding:      artifact.Bindings.Timer[0],
	}
	invocation := routing.TimerInvocation(route, routing.NewInvocationID(), time.Now())
	message, err := json.Marshal(invocation)
	if err != nil {
		return "", err
	}
	if err := s.PublishInvocation(ctx, route.Binding.Subject, message); err != nil {
		return "", fmt.Errorf("publish timer invocation: %w", err)
	}
	return invocation.ID, nil
}

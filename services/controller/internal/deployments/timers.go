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
	// ErrNoAnswer is returned when the sandbox didn't say in time whether it admitted a manual trigger.
	ErrNoAnswer = errors.New("the channel's sandbox did not answer in time")
)

// admissionTimeout bounds how long a manual trigger waits for the sandbox to admit it.
const admissionTimeout = 5 * time.Second

// LimitError is returned when a sandbox refuses a manual trigger because it reached one of its limits.
type LimitError struct {
	Reason string
}

func (e *LimitError) Error() string {
	return e.Reason
}

// TriggerTimer fires the timer of a channel's sandbox once and returns the invocation ID. Sandbox workers
// don't follow their timers' schedules, so this is the only way their timers fire. Unlike a
// scheduled tick, which is skipped silently, it waits until the sandbox admits the invocation, and returns a
// *LimitError if the sandbox is at capacity or reached its trigger rate limit.
func (s *Service) TriggerTimer(ctx context.Context, channelID string) (string, error) {
	if s.Requester == nil {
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
	// The worker answers once it admitted or refused the invocation, without waiting for the execution.
	invocation.Reply = &routing.ReplyPolicy{Mode: routing.ResponseModeAsync, TimeoutMs: admissionTimeout.Milliseconds()}
	message, err := json.Marshal(invocation)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, admissionTimeout)
	defer cancel()
	data, err = s.Requester.Request(ctx, route.Binding.Subject, message)
	switch {
	case errors.Is(err, routing.ErrNoResponders):
		return "", ErrSandboxNotRunning
	case errors.Is(err, context.DeadlineExceeded):
		return "", ErrNoAnswer
	case err != nil:
		return "", fmt.Errorf("request timer invocation: %w", err)
	}
	var reply routing.Reply
	if err := json.Unmarshal(data, &reply); err != nil {
		return "", fmt.Errorf("decode reply to timer invocation: %w", err)
	}
	if reply.Overflow {
		return "", limitError(reply, artifact.Concurrency)
	}
	return invocation.ID, nil
}

func limitError(reply routing.Reply, concurrency routing.Concurrency) *LimitError {
	if seconds := reply.RetryAfterSeconds(); seconds > 0 {
		return &LimitError{Reason: fmt.Sprintf("the channel's sandbox reached its trigger rate limit, retry in %d seconds", seconds)}
	}
	return &LimitError{Reason: fmt.Sprintf("the channel's sandbox is at capacity (at most %d running and %d queued executions), retry when one finishes",
		concurrency.MaxConcurrentExecutions, concurrency.MaxQueuedExecutions)}
}

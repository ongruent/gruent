// Package readiness verifies that a channel's runtime applied the selected plan.
package readiness

import (
	"context"
	"errors"
	"fmt"
	"time"

	controller "github.com/ongruent/gruent/libs/protocols/controller"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const defaultPollInterval = 250 * time.Millisecond

const (
	ErrorCodeInvalidRequest    = "INVALID_REQUEST"
	ErrorCodePublicationFailed = "PUBLICATION_FAILED"
	ErrorCodeRevisionMismatch  = "CHANNEL_REVISION_MISMATCH"
	ErrorCodeReadinessFailed   = "READINESS_FAILED"
	ErrorCodeReadinessTimeout  = "READINESS_TIMEOUT"
	ErrorCodeReadinessCanceled = "READINESS_CANCELED"
)

// Controller is the portion of the controller API needed before input generation starts.
type Controller interface {
	Status(context.Context, *controller.StatusRequest, ...grpc.CallOption) (*controller.StatusResponse, error)
}

// Result is the immutable configuration and final readiness observation for a run.
type Result struct {
	Configuration *testrunner.RunConfiguration
	Readiness     *testrunner.Readiness
	deployment    *controller.Deployment
}

// Error is a publication or readiness failure suitable for a Run's error field.
type Error struct {
	Code    string
	Message string
	cause   error
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.cause }

// RunError converts the failure to its public test-run representation.
func (e *Error) RunError() *testrunner.RunError {
	if e == nil {
		return nil
	}
	return &testrunner.RunError{Code: e.Code, Message: e.Message}
}

// Checker verifies that a channel is ready for a run without changing its publication state.
type Checker struct {
	controller   Controller
	pollInterval time.Duration
	now          func() time.Time
}

func New(controllerClient Controller) *Checker {
	return &Checker{controller: controllerClient, pollInterval: defaultPollInterval, now: time.Now}
}

// Prepare resolves the request and waits for readiness in one call.
func (c *Checker) Prepare(ctx context.Context, request *testrunner.StartRunRequest, maxTotalInputs uint64) (*Result, error) {
	result, err := c.Resolve(ctx, request, maxTotalInputs)
	if err != nil {
		return result, err
	}
	return c.Wait(ctx, result)
}

// Resolve validates the request, selects the published plan, and captures its initial readiness.
// Unlike Prepare, it does not wait for the runtime. This lets lifecycle admission return a fully
// resolved queued run without retaining the short-lived StartRun RPC context.
func (c *Checker) Resolve(ctx context.Context, request *testrunner.StartRunRequest, maxTotalInputs uint64) (*Result, error) {
	if err := request.Validate(maxTotalInputs); err != nil {
		return nil, newError(ErrorCodeInvalidRequest, err.Error(), err)
	}
	if c == nil || c.controller == nil {
		return nil, newError(ErrorCodeReadinessFailed, "channel readiness checks are unavailable", nil)
	}

	channelID := request.GetChannelId()
	current, err := c.controller.Status(ctx, &controller.StatusRequest{ChannelId: channelID})
	if err != nil {
		return nil, newError(ErrorCodeReadinessFailed,
			fmt.Sprintf("check readiness for channel %s: %s", channelID, status.Convert(err).Message()), err)
	}

	result := &Result{Readiness: c.observation(current), deployment: current.GetDeployment()}
	selected, failure := selectedPlan(channelID, request.GetPlanFingerprint(), result.Readiness, current.GetDeployment())
	if failure != nil {
		return result, failure
	}
	configuration, err := testrunner.ResolveConfiguration(request, selected, maxTotalInputs)
	if err != nil {
		return result, newError(ErrorCodeInvalidRequest, err.Error(), err)
	}
	result.Configuration = configuration
	return result, nil
}

// Wait polls the existing deployment until the runtime acknowledges the exact selected plan. It
// never changes publication state. The caller must not send inputs unless it succeeds. A non-nil
// Result can accompany an error and contains the latest readiness details for the run.
func (c *Checker) Wait(ctx context.Context, result *Result) (*Result, error) {
	if result == nil || result.Configuration == nil {
		return result, newError(ErrorCodeInvalidRequest, "a resolved run configuration is required", nil)
	}
	channelID := result.Configuration.GetChannelId()
	selected := result.Configuration.GetPlanFingerprint()
	current, err := c.controller.Status(ctx, &controller.StatusRequest{ChannelId: channelID})
	if err != nil {
		if ctx.Err() != nil {
			return result, readinessContextError(channelID, selected, ctx.Err())
		}
		return result, newError(ErrorCodeReadinessFailed,
			fmt.Sprintf("check readiness for channel %s: %s", channelID, status.Convert(err).Message()), err)
	}
	result.Readiness = c.observation(current)
	result.deployment = current.GetDeployment()
	for {
		if ctx.Err() != nil {
			return result, readinessContextError(channelID, selected, ctx.Err())
		}
		if failure := observationFailure(channelID, selected, result.Readiness, result.deployment); failure != nil {
			return result, failure
		}
		if ready(result.Readiness, selected) {
			return result, nil
		}

		timer := time.NewTimer(c.pollInterval)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return result, readinessContextError(channelID, selected, ctx.Err())
		case <-timer.C:
		}

		current, err := c.controller.Status(ctx, &controller.StatusRequest{ChannelId: channelID})
		if err != nil {
			if ctx.Err() != nil {
				continue
			}
			return result, newError(ErrorCodeReadinessFailed,
				fmt.Sprintf("check readiness for channel %s: %s", channelID, status.Convert(err).Message()), err)
		}
		result.Readiness = c.observation(current)
		result.deployment = current.GetDeployment()
	}
}

func readinessContextError(channelID, selected string, err error) *Error {
	code := ErrorCodeReadinessCanceled
	if errors.Is(err, context.DeadlineExceeded) {
		code = ErrorCodeReadinessTimeout
	}
	return newError(code,
		fmt.Sprintf("channel %s did not become ready with plan %s: %s", channelID, selected, err), err)
}

func selectedPlan(channelID, requested string, observation *testrunner.Readiness, deployment *controller.Deployment) (string, error) {
	if deployment.GetDesiredState() != "published" {
		return "", newError(ErrorCodePublicationFailed, fmt.Sprintf("channel %s is not published", channelID), nil)
	}
	if deployment.GetPreparationStatus() == "failed" {
		return "", newError(ErrorCodePublicationFailed, preparationMessage(channelID, deployment), nil)
	}
	selected := observation.GetDesiredPlanFingerprint()
	if selected == "" {
		return "", newError(ErrorCodePublicationFailed, "publication did not produce a channel plan", nil)
	}
	if requested != "" && requested != selected {
		return "", newError(ErrorCodeRevisionMismatch,
			fmt.Sprintf("published plan %s does not match requested plan %s", selected, requested), nil)
	}
	return selected, nil
}

func ready(observation *testrunner.Readiness, selected string) bool {
	return observation.GetStatus() == testrunner.ChannelReadiness_CHANNEL_READINESS_PUBLISHED &&
		observation.GetDesiredPlanFingerprint() == selected && observation.GetObservedPlanFingerprint() == selected
}

func observationFailure(channelID, selected string, observation *testrunner.Readiness, deployment *controller.Deployment) error {
	if observation.GetStatus() == testrunner.ChannelReadiness_CHANNEL_READINESS_UNPUBLISHED {
		return newError(ErrorCodeReadinessFailed, fmt.Sprintf("channel %s became unpublished during readiness checks", channelID), nil)
	}
	if deployment.GetPreparationStatus() == "failed" {
		return newError(ErrorCodePublicationFailed, preparationMessage(channelID, deployment), nil)
	}
	if observation.GetStatus() == testrunner.ChannelReadiness_CHANNEL_READINESS_ERROR ||
		(deployment.GetObservedStatus() == "failed" && deployment.GetObservedVersion() == selected) {
		message := deployment.GetObservedMessage()
		if message == "" {
			message = preparationMessage(channelID, deployment)
		}
		return newError(ErrorCodeReadinessFailed, message, nil)
	}
	if observation.GetDesiredPlanFingerprint() != selected {
		return newError(ErrorCodeRevisionMismatch,
			fmt.Sprintf("channel %s desired plan changed from %s to %s during readiness checks",
				channelID, selected, observation.GetDesiredPlanFingerprint()), nil)
	}
	if deployment.GetDesiredState() != "published" {
		return newError(ErrorCodePublicationFailed, fmt.Sprintf("channel %s is not published", channelID), nil)
	}
	return nil
}

func preparationMessage(channelID string, deployment *controller.Deployment) string {
	stage := deployment.GetPreparationErrorStage()
	detail := deployment.GetPreparationError()
	if stage == "" {
		stage = "runtime"
	}
	if detail == "" {
		detail = "readiness failed"
	}
	return fmt.Sprintf("channel %s %s: %s", channelID, stage, detail)
}

func (c *Checker) observation(response *controller.StatusResponse) *testrunner.Readiness {
	observation := c.deploymentObservation(response.GetDeployment())
	switch response.GetStatus() {
	case controller.ChannelStatus_PUBLISHED:
		observation.Status = testrunner.ChannelReadiness_CHANNEL_READINESS_PUBLISHED
	case controller.ChannelStatus_UNPUBLISHED:
		observation.Status = testrunner.ChannelReadiness_CHANNEL_READINESS_UNPUBLISHED
	case controller.ChannelStatus_ERROR:
		observation.Status = testrunner.ChannelReadiness_CHANNEL_READINESS_ERROR
	default:
		observation.Status = testrunner.ChannelReadiness_CHANNEL_READINESS_UNKNOWN
	}
	return observation
}

func (c *Checker) deploymentObservation(deployment *controller.Deployment) *testrunner.Readiness {
	observation := &testrunner.Readiness{
		Status:                  testrunner.ChannelReadiness_CHANNEL_READINESS_UNKNOWN,
		ObservedPlanFingerprint: deployment.GetObservedVersion(),
		CheckedAt:               timestamppb.New(c.now().UTC()),
	}
	if deployment.GetPlan() != nil {
		observation.DesiredPlanFingerprint = deployment.GetPlan().GetVersion()
	}
	return observation
}

func newError(code, message string, cause error) *Error {
	return &Error{Code: code, Message: message, cause: cause}
}

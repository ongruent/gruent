package readiness

import (
	"context"
	"errors"
	"testing"
	"time"

	controller "github.com/ongruent/gruent/libs/protocols/controller"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
)

const (
	planOne = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	planTwo = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
)

type fakeController struct {
	statuses       []*controller.StatusResponse
	statusErrs     []error
	publishCalls   int
	statusCalls    int
	unpublishCalls int
}

// Publish and Unpublish are deliberately not part of Checker's Controller interface. These methods
// let tests prove that Prepare never changes publication state through a full controller client.
func (f *fakeController) Publish(context.Context, *controller.PublishRequest, ...grpc.CallOption) (*controller.PublishResponse, error) {
	f.publishCalls++
	return &controller.PublishResponse{}, nil
}

func (f *fakeController) Unpublish(context.Context, *controller.UnpublishRequest, ...grpc.CallOption) (*controller.UnpublishResponse, error) {
	f.unpublishCalls++
	return &controller.UnpublishResponse{}, nil
}

func (f *fakeController) Status(context.Context, *controller.StatusRequest, ...grpc.CallOption) (*controller.StatusResponse, error) {
	call := f.statusCalls
	f.statusCalls++
	if len(f.statusErrs) > 0 {
		index := call
		if index >= len(f.statusErrs) {
			index = len(f.statusErrs) - 1
		}
		if f.statusErrs[index] != nil {
			return nil, f.statusErrs[index]
		}
	}
	if len(f.statuses) == 0 {
		return &controller.StatusResponse{}, nil
	}
	if call >= len(f.statuses) {
		call = len(f.statuses) - 1
	}
	return f.statuses[call], nil
}

func validRequest() *testrunner.StartRunRequest {
	return &testrunner.StartRunRequest{
		RunId: "run-1", OrgId: "org-1", SpaceId: "space-1", ChannelId: "channel-1",
		PlanFingerprint: planOne,
		Payloads:        []*testrunner.InputPayload{{Id: "one", ContentType: "application/json", Body: []byte(`{"ok":true}`)}},
		Duration:        durationpb.New(time.Second), MaxRequestsPerSecond: 1,
		LifecycleCurve: testrunner.LifecycleCurve_LIFECYCLE_CURVE_SQUARE,
	}
}

func deployment(plan string) *controller.Deployment {
	return &controller.Deployment{
		ChannelId: "channel-1", DesiredState: "published", PreparationStatus: "ready",
		Plan: &controller.ArtifactRef{Version: plan}, ObservedStatus: "unknown",
	}
}

func readyResponse(plan string) *controller.StatusResponse {
	state := deployment(plan)
	state.ObservedStatus = "applied"
	state.ObservedVersion = plan
	return &controller.StatusResponse{Status: controller.ChannelStatus_PUBLISHED, Deployment: state}
}

func newTestChecker(client *fakeController) *Checker {
	checker := New(client)
	checker.pollInterval = time.Millisecond
	checker.now = func() time.Time { return time.Unix(100, 0) }
	return checker
}

func requireErrorCode(t *testing.T, err error, code string) *Error {
	t.Helper()
	var readinessErr *Error
	if !errors.As(err, &readinessErr) {
		t.Fatalf("error = %T %v; want *Error", err, err)
	}
	if readinessErr.Code != code || readinessErr.RunError().GetCode() != code {
		t.Fatalf("error code = %q; want %q", readinessErr.Code, code)
	}
	return readinessErr
}

func TestPrepareWaitsForRequestedPlanWithoutChangingPublication(t *testing.T) {
	t.Parallel()
	client := &fakeController{statuses: []*controller.StatusResponse{
		{Status: controller.ChannelStatus_UNKNOWN, Deployment: deployment(planOne)},
		readyResponse(planOne),
	}}
	result, err := newTestChecker(client).Prepare(context.Background(), validRequest(), 100)
	if err != nil {
		t.Fatal(err)
	}
	if client.publishCalls != 0 || client.statusCalls != 2 || client.unpublishCalls != 0 {
		t.Fatalf("calls: publish=%d status=%d unpublish=%d", client.publishCalls, client.statusCalls, client.unpublishCalls)
	}
	if result.Configuration.GetPlanFingerprint() != planOne || result.Configuration.PlannedInputs != 1 {
		t.Fatalf("unexpected configuration: %+v", result.Configuration)
	}
	if !ready(result.Readiness, planOne) || !result.Readiness.CheckedAt.AsTime().Equal(time.Unix(100, 0)) {
		t.Fatalf("unexpected readiness: %+v", result.Readiness)
	}
}

func TestPrepareSelectsPublishedPlanWhenRequestOmitsIt(t *testing.T) {
	t.Parallel()
	request := validRequest()
	request.PlanFingerprint = ""
	client := &fakeController{statuses: []*controller.StatusResponse{readyResponse(planOne)}}
	result, err := newTestChecker(client).Prepare(context.Background(), request, 100)
	if err != nil {
		t.Fatal(err)
	}
	if result.Configuration.GetPlanFingerprint() != planOne {
		t.Fatalf("selected plan = %q; want %q", result.Configuration.GetPlanFingerprint(), planOne)
	}
}

func TestPrepareRejectsInvalidRequestBeforeStatus(t *testing.T) {
	t.Parallel()
	client := &fakeController{}
	request := validRequest()
	request.Payloads = nil
	result, err := newTestChecker(client).Prepare(context.Background(), request, 100)
	if result != nil || client.statusCalls != 0 || client.publishCalls != 0 {
		t.Fatalf("invalid request caused controller calls: result=%+v status=%d publish=%d", result, client.statusCalls, client.publishCalls)
	}
	requireErrorCode(t, err, ErrorCodeInvalidRequest)
}

func TestPrepareRequiresExistingPublication(t *testing.T) {
	t.Parallel()
	client := &fakeController{statuses: []*controller.StatusResponse{{
		Status: controller.ChannelStatus_UNPUBLISHED,
	}}}
	result, err := newTestChecker(client).Prepare(context.Background(), validRequest(), 100)
	requireErrorCode(t, err, ErrorCodePublicationFailed)
	if result.Readiness.GetStatus() != testrunner.ChannelReadiness_CHANNEL_READINESS_UNPUBLISHED {
		t.Fatalf("unexpected readiness: %+v", result.Readiness)
	}
	if client.publishCalls != 0 || client.unpublishCalls != 0 {
		t.Fatal("Prepare changed publication state")
	}
}

func TestPrepareSurfacesExistingPublicationFailure(t *testing.T) {
	t.Parallel()
	failed := deployment(planOne)
	failed.PreparationStatus = "failed"
	failed.PreparationErrorStage = "compile"
	failed.PreparationError = "invalid source"
	client := &fakeController{statuses: []*controller.StatusResponse{{
		Status: controller.ChannelStatus_ERROR, Deployment: failed,
	}}}
	result, err := newTestChecker(client).Prepare(context.Background(), validRequest(), 100)
	requireErrorCode(t, err, ErrorCodePublicationFailed)
	if result.Readiness.GetStatus() != testrunner.ChannelReadiness_CHANNEL_READINESS_ERROR ||
		result.Readiness.GetDesiredPlanFingerprint() != planOne {
		t.Fatalf("publication failure lost readiness details: %+v", result.Readiness)
	}
	if client.publishCalls != 0 {
		t.Fatal("Prepare retried publication")
	}
}

func TestPrepareRejectsRequestedRevisionMismatch(t *testing.T) {
	t.Parallel()
	client := &fakeController{statuses: []*controller.StatusResponse{readyResponse(planTwo)}}
	result, err := newTestChecker(client).Prepare(context.Background(), validRequest(), 100)
	requireErrorCode(t, err, ErrorCodeRevisionMismatch)
	if result.Configuration != nil || client.statusCalls != 1 || client.publishCalls != 0 {
		t.Fatalf("unexpected mismatch side effects: result=%+v status=%d publish=%d", result, client.statusCalls, client.publishCalls)
	}
}

func TestPrepareRejectsRevisionDriftWhileWaiting(t *testing.T) {
	t.Parallel()
	client := &fakeController{statuses: []*controller.StatusResponse{
		{Status: controller.ChannelStatus_UNKNOWN, Deployment: deployment(planOne)},
		{Status: controller.ChannelStatus_UNKNOWN, Deployment: deployment(planTwo)},
	}}
	result, err := newTestChecker(client).Prepare(context.Background(), validRequest(), 100)
	requireErrorCode(t, err, ErrorCodeRevisionMismatch)
	if result.Readiness.GetDesiredPlanFingerprint() != planTwo {
		t.Fatalf("readiness did not retain the changed plan: %+v", result.Readiness)
	}
}

func TestPrepareSurfacesRuntimeFailure(t *testing.T) {
	t.Parallel()
	failed := deployment(planOne)
	failed.ObservedStatus = "failed"
	failed.ObservedVersion = planOne
	failed.ObservedMessage = "worker could not load plan"
	client := &fakeController{statuses: []*controller.StatusResponse{{
		Status: controller.ChannelStatus_ERROR, Deployment: failed,
	}}}
	_, err := newTestChecker(client).Prepare(context.Background(), validRequest(), 100)
	readinessErr := requireErrorCode(t, err, ErrorCodeReadinessFailed)
	if readinessErr.Message != "worker could not load plan" {
		t.Fatalf("error message = %q", readinessErr.Message)
	}
}

func TestPrepareSurfacesStatusFailure(t *testing.T) {
	t.Parallel()
	client := &fakeController{statusErrs: []error{status.Error(codes.Unavailable, "controller unavailable")}}
	_, err := newTestChecker(client).Prepare(context.Background(), validRequest(), 100)
	requireErrorCode(t, err, ErrorCodeReadinessFailed)
	if client.publishCalls != 0 {
		t.Fatal("status failure triggered publication")
	}
}

func TestPrepareTimesOutWithoutAcceptingAnotherObservedPlan(t *testing.T) {
	t.Parallel()
	stale := readyResponse(planTwo)
	stale.Deployment.Plan.Version = planOne
	client := &fakeController{statuses: []*controller.StatusResponse{stale}}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Millisecond)
	defer cancel()
	result, err := newTestChecker(client).Prepare(ctx, validRequest(), 100)
	requireErrorCode(t, err, ErrorCodeReadinessTimeout)
	if result.Readiness.GetObservedPlanFingerprint() != planTwo || client.statusCalls < 2 {
		t.Fatalf("unexpected timeout observation: readiness=%+v status calls=%d", result.Readiness, client.statusCalls)
	}
	if client.publishCalls != 0 || client.unpublishCalls != 0 {
		t.Fatal("readiness timeout changed publication state")
	}
}

func TestPrepareRejectsFailedPreparationWithoutAPlan(t *testing.T) {
	t.Parallel()
	failed := deployment(planOne)
	failed.PreparationStatus = "failed"
	failed.PreparationErrorStage = "upload"
	failed.PreparationError = "artifact store unavailable"
	failed.Plan = nil
	client := &fakeController{statuses: []*controller.StatusResponse{{
		Status: controller.ChannelStatus_ERROR, Deployment: failed,
	}}}
	_, err := newTestChecker(client).Prepare(context.Background(), validRequest(), 100)
	readinessErr := requireErrorCode(t, err, ErrorCodePublicationFailed)
	if readinessErr.Message != "channel channel-1 upload: artifact store unavailable" {
		t.Fatalf("error message = %q", readinessErr.Message)
	}
	if client.statusCalls != 1 || client.publishCalls != 0 {
		t.Fatalf("unexpected calls: status=%d publish=%d", client.statusCalls, client.publishCalls)
	}
}

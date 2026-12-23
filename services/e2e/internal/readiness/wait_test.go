package readiness

import (
	"context"
	"testing"

	controller "github.com/ongruent/gruent/libs/protocols/controller"
)

func TestWaitRefreshesReadyObservationFromResolve(t *testing.T) {
	client := &fakeController{statuses: []*controller.StatusResponse{readyResponse(planOne)}}
	checker := newTestChecker(client)
	result, err := checker.Resolve(context.Background(), validRequest(), 100)
	if err != nil {
		t.Fatal(err)
	}
	client.statuses = []*controller.StatusResponse{{
		Status: controller.ChannelStatus_UNPUBLISHED, Deployment: deployment(planOne),
	}}
	result, err = checker.Wait(context.Background(), result)
	requireErrorCode(t, err, ErrorCodeReadinessFailed)
	if client.statusCalls != 2 || result.Readiness.GetStatus().String() != "CHANNEL_READINESS_UNPUBLISHED" {
		t.Fatalf("Wait used stale readiness: calls=%d result=%+v", client.statusCalls, result.Readiness)
	}
}

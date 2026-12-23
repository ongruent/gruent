package api

import (
	"context"
	"net"
	"testing"
	"time"

	controller "github.com/ongruent/gruent/libs/protocols/controller"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/e2e/internal/lifecycle"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/types/known/durationpb"
)

const apiTestPlan = "sha256:1111111111111111111111111111111111111111111111111111111111111111"

type controllerClientStub struct {
	controller.ControllerServiceClient
	response *controller.StatusResponse
}

func (s *controllerClientStub) Status(context.Context, *controller.StatusRequest, ...grpc.CallOption) (*controller.StatusResponse, error) {
	return s.response, nil
}

type executorFunc func(context.Context, *testrunner.StartRunRequest, *testrunner.RunConfiguration, lifecycle.ProgressFunc) (*lifecycle.ExecutionResult, error)

func (f executorFunc) Execute(ctx context.Context, request *testrunner.StartRunRequest, configuration *testrunner.RunConfiguration, progress lifecycle.ProgressFunc) (*lifecycle.ExecutionResult, error) {
	return f(ctx, request, configuration, progress)
}

type reporterFunc func(context.Context, *testrunner.Report) (*testrunner.ReportRef, error)

func (f reporterFunc) Persist(ctx context.Context, report *testrunner.Report) (*testrunner.ReportRef, error) {
	return f(ctx, report)
}

func readyController() *controllerClientStub {
	return &controllerClientStub{response: &controller.StatusResponse{
		Status: controller.ChannelStatus_PUBLISHED,
		Deployment: &controller.Deployment{
			ChannelId: "channel-1", DesiredState: "published", PreparationStatus: "ready",
			Plan: &controller.ArtifactRef{Version: apiTestPlan}, ObservedStatus: "applied", ObservedVersion: apiTestPlan,
		},
	}}
}

func apiTestRequest(runID string) *testrunner.StartRunRequest {
	return &testrunner.StartRunRequest{
		RunId: runID, OrgId: "org-1", SpaceId: "space-1", ChannelId: "channel-1", PlanFingerprint: apiTestPlan,
		Payloads: []*testrunner.InputPayload{{Id: "payload-1", ContentType: "application/json", Body: []byte("true")}},
		Duration: durationpb.New(time.Second), MaxRequestsPerSecond: 1,
		LifecycleCurve: testrunner.LifecycleCurve_LIFECYCLE_CURVE_SQUARE,
	}
}

func bufconnClient(t *testing.T, server *Server) testrunner.TestRunnerServiceClient {
	t.Helper()
	listener := bufconn.Listen(1024 * 1024)
	serveErrors := make(chan error, 1)
	go func() { serveErrors <- server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		<-serveErrors
	})
	connection, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	return testrunner.NewTestRunnerServiceClient(connection)
}

func TestTestRunnerRPCsAreRegistered(t *testing.T) {
	server, err := New(nil, 1000, 1, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := bufconnClient(t, server)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	calls := []struct {
		code codes.Code
		call func() error
	}{
		{codes.InvalidArgument, func() error { _, err := client.StartRun(ctx, &testrunner.StartRunRequest{}); return err }},
		{codes.InvalidArgument, func() error { _, err := client.GetRun(ctx, &testrunner.GetRunRequest{}); return err }},
		{codes.InvalidArgument, func() error { _, err := client.CancelRun(ctx, &testrunner.CancelRunRequest{}); return err }},
		{codes.NotFound, func() error { _, err := client.GetRun(ctx, &testrunner.GetRunRequest{RunId: "missing"}); return err }},
		{codes.NotFound, func() error {
			_, err := client.CancelRun(ctx, &testrunner.CancelRunRequest{RunId: "missing"})
			return err
		}},
	}
	for index, call := range calls {
		if code := status.Code(call.call()); code != call.code {
			t.Errorf("RPC %d returned %s; want %s", index, code, call.code)
		}
	}
}

func TestRunLifecycleOverGRPC(t *testing.T) {
	release := make(chan struct{})
	executor := executorFunc(func(ctx context.Context, _ *testrunner.StartRunRequest, _ *testrunner.RunConfiguration, _ lifecycle.ProgressFunc) (*lifecycle.ExecutionResult, error) {
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return &lifecycle.ExecutionResult{
			Summary: &testrunner.ReportSummary{
				PlannedInputs: 1, ScheduledInputs: 1, AttemptedInputs: 1, AcceptedInputs: 1,
				Elapsed: durationpb.New(time.Second), AchievedRequestsPerSecond: 1, AcceptedRequestsPerSecond: 1,
				HttpStatusCounts: map[uint32]uint64{200: 1},
			},
			LatencyMs: &testrunner.LatencyMetrics{Count: 1},
		}, nil
	})
	reporter := reporterFunc(func(_ context.Context, report *testrunner.Report) (*testrunner.ReportRef, error) {
		return &testrunner.ReportRef{StorageKey: "reports/" + report.GetRun().GetRunId(), ReportVersion: testrunner.ReportAPIVersion}, nil
	})
	server, err := New(readyController(), 100, 1, executor, reporter)
	if err != nil {
		t.Fatal(err)
	}
	client := bufconnClient(t, server)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	started, err := client.StartRun(ctx, apiTestRequest("run-1"))
	if err != nil {
		t.Fatal(err)
	}
	if started.GetRun().GetStatus() != testrunner.RunStatus_RUN_STATUS_QUEUED || started.GetRun().GetConfiguration() == nil {
		t.Fatalf("unexpected StartRun response: %+v", started.GetRun())
	}
	immediate, err := client.GetRun(ctx, &testrunner.GetRunRequest{RunId: "run-1"})
	if err != nil {
		t.Fatal(err)
	}
	if immediate.GetRun().GetConfiguration().GetPlanFingerprint() != apiTestPlan {
		t.Fatalf("immediate poll lost resolved configuration: %+v", immediate.GetRun())
	}
	close(release)
	var completed *testrunner.Run
	for {
		response, err := client.GetRun(ctx, &testrunner.GetRunRequest{RunId: "run-1"})
		if err != nil {
			t.Fatal(err)
		}
		completed = response.GetRun()
		if completed.GetStatus() == testrunner.RunStatus_RUN_STATUS_COMPLETED {
			break
		}
		if completed.GetStatus().IsTerminal() {
			t.Fatalf("run failed before completion: %+v", completed)
		}
		time.Sleep(time.Millisecond)
	}
	if completed.GetSummary().GetAcceptedInputs() != 1 || completed.GetReport().GetStorageKey() != "reports/run-1" {
		t.Fatalf("unexpected completed run: %+v", completed)
	}
	cancelled, err := client.CancelRun(ctx, &testrunner.CancelRunRequest{RunId: "run-1"})
	if err != nil {
		t.Fatal(err)
	}
	if cancelled.GetRun().GetStatus() != testrunner.RunStatus_RUN_STATUS_COMPLETED {
		t.Fatalf("terminal run changed after cancellation: %+v", cancelled.GetRun())
	}
}

func TestGracefulStopWaitsForWorkerCleanup(t *testing.T) {
	started := make(chan struct{})
	cleanupStarted := make(chan struct{})
	allowCleanup := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-allowCleanup:
		default:
			close(allowCleanup)
		}
	})
	executor := executorFunc(func(ctx context.Context, _ *testrunner.StartRunRequest, _ *testrunner.RunConfiguration, _ lifecycle.ProgressFunc) (*lifecycle.ExecutionResult, error) {
		close(started)
		<-ctx.Done()
		close(cleanupStarted)
		<-allowCleanup
		return nil, ctx.Err()
	})
	server, err := New(readyController(), 100, 1, executor, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Stop)
	if _, err := server.runs.Start(context.Background(), apiTestRequest("run-1")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("execution did not start")
	}
	returned := make(chan struct{})
	go func() {
		server.GracefulStop()
		close(returned)
	}()
	select {
	case <-cleanupStarted:
	case <-time.After(time.Second):
		t.Fatal("worker cleanup did not start")
	}
	select {
	case <-returned:
		t.Fatal("GracefulStop returned before worker cleanup")
	case <-time.After(20 * time.Millisecond):
	}
	close(allowCleanup)
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("GracefulStop did not return after worker cleanup")
	}
}

func TestNewRejectsUnboundedConcurrency(t *testing.T) {
	if _, err := New(nil, 1000, 0, nil, nil); err == nil {
		t.Fatal("New accepted a zero concurrency limit")
	}
}

package lifecycle

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/e2e/internal/readiness"
	"google.golang.org/protobuf/types/known/durationpb"
)

const testPlan = "sha256:1111111111111111111111111111111111111111111111111111111111111111"

type readinessStub struct {
	resolve func(context.Context, *testrunner.StartRunRequest, uint64) (*readiness.Result, error)
	wait    func(context.Context, *readiness.Result) (*readiness.Result, error)
}

func (s *readinessStub) Resolve(ctx context.Context, request *testrunner.StartRunRequest, ceiling uint64) (*readiness.Result, error) {
	return s.resolve(ctx, request, ceiling)
}

func (s *readinessStub) Wait(ctx context.Context, result *readiness.Result) (*readiness.Result, error) {
	return s.wait(ctx, result)
}

type executorFunc func(context.Context, *testrunner.StartRunRequest, *testrunner.RunConfiguration, ProgressFunc) (*ExecutionResult, error)

func (f executorFunc) Execute(ctx context.Context, request *testrunner.StartRunRequest, configuration *testrunner.RunConfiguration, progress ProgressFunc) (*ExecutionResult, error) {
	return f(ctx, request, configuration, progress)
}

type reporterFunc func(context.Context, *testrunner.Report) (*testrunner.ReportRef, error)

func (f reporterFunc) Persist(ctx context.Context, report *testrunner.Report) (*testrunner.ReportRef, error) {
	return f(ctx, report)
}

func testRequest(runID string) *testrunner.StartRunRequest {
	return &testrunner.StartRunRequest{
		RunId: runID, OrgId: "org-1", SpaceId: "space-1", ChannelId: "channel-1", PlanFingerprint: testPlan,
		Payloads: []*testrunner.InputPayload{{Id: "payload-1", ContentType: "application/json", Body: []byte("true")}},
		Duration: durationpb.New(time.Second), MaxRequestsPerSecond: 1,
		LifecycleCurve: testrunner.LifecycleCurve_LIFECYCLE_CURVE_SQUARE,
	}
}

func readyResult(request *testrunner.StartRunRequest) *readiness.Result {
	configuration, err := testrunner.ResolveConfiguration(request, testPlan, 100)
	if err != nil {
		panic(err)
	}
	return &readiness.Result{Configuration: configuration, Readiness: &testrunner.Readiness{
		Status:                 testrunner.ChannelReadiness_CHANNEL_READINESS_PUBLISHED,
		DesiredPlanFingerprint: testPlan, ObservedPlanFingerprint: testPlan,
	}}
}

func readyReadiness() *readinessStub {
	return &readinessStub{
		resolve: func(_ context.Context, request *testrunner.StartRunRequest, _ uint64) (*readiness.Result, error) {
			return readyResult(request), nil
		},
		wait: func(_ context.Context, result *readiness.Result) (*readiness.Result, error) { return result, nil },
	}
}

func testSummary(scheduled, attempted, accepted, rejected, submissionErrors uint64) *testrunner.ReportSummary {
	summary := &testrunner.ReportSummary{
		PlannedInputs: 1, ScheduledInputs: scheduled, AttemptedInputs: attempted,
		AcceptedInputs: accepted, RejectedInputs: rejected, SubmissionErrors: submissionErrors,
		Elapsed: durationpb.New(time.Second), AchievedRequestsPerSecond: 1, AcceptedRequestsPerSecond: 1,
		HttpStatusCounts: make(map[uint32]uint64),
	}
	if accepted > 0 {
		summary.HttpStatusCounts[200] = accepted
	}
	if rejected > 0 {
		summary.HttpStatusCounts[500] = rejected
	}
	return summary
}

func completeResult() *ExecutionResult {
	return &ExecutionResult{Summary: testSummary(1, 1, 1, 0, 0), LatencyMs: &testrunner.LatencyMetrics{Count: 1}}
}

func successfulReporter(report **testrunner.Report) Reporter {
	return reporterFunc(func(_ context.Context, value *testrunner.Report) (*testrunner.ReportRef, error) {
		if report != nil {
			*report = value
		}
		return &testrunner.ReportRef{StorageKey: "reports/" + value.GetRun().GetRunId(), ReportVersion: testrunner.ReportAPIVersion}, nil
	})
}

func newTestManager(t *testing.T, checker Readiness, executor Executor, reporter Reporter, limit int) *Manager {
	t.Helper()
	manager, err := New(checker, executor, reporter, 100, limit)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		manager.Close()
		manager.Wait()
	})
	return manager
}

func waitForStatus(t *testing.T, manager *Manager, runID string, wanted testrunner.RunStatus) *testrunner.Run {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	var run *testrunner.Run
	for time.Now().Before(deadline) {
		var err error
		run, err = manager.Get(runID)
		if err != nil {
			t.Fatal(err)
		}
		if run.GetStatus() == wanted {
			return run
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("run %s status = %s; want %s (run: %+v)", runID, run.GetStatus(), wanted, run)
	return nil
}

func TestRunCompletesWithProgressAndPersistedReport(t *testing.T) {
	var executions atomic.Int32
	var persisted *testrunner.Report
	executor := executorFunc(func(_ context.Context, _ *testrunner.StartRunRequest, configuration *testrunner.RunConfiguration, progress ProgressFunc) (*ExecutionResult, error) {
		executions.Add(1)
		if configuration.GetPlanFingerprint() != testPlan {
			t.Errorf("unexpected configuration: %+v", configuration)
		}
		if err := progress(testSummary(1, 0, 0, 0, 0)); err != nil {
			t.Error(err)
		}
		return completeResult(), nil
	})
	manager := newTestManager(t, readyReadiness(), executor, successfulReporter(&persisted), 1)
	ctx, cancelStart := context.WithCancel(context.Background())
	started, err := manager.Start(ctx, testRequest("run-1"))
	if err != nil {
		t.Fatal(err)
	}
	cancelStart()
	if started.GetStatus() != testrunner.RunStatus_RUN_STATUS_QUEUED || started.GetConfiguration().GetPlanFingerprint() != testPlan {
		t.Fatalf("unexpected admission snapshot: %+v", started)
	}
	started.Status = testrunner.RunStatus_RUN_STATUS_FAILED

	completed := waitForStatus(t, manager, "run-1", testrunner.RunStatus_RUN_STATUS_COMPLETED)
	if completed.GetStartedAt() == nil || completed.GetFinishedAt() == nil || completed.GetReport().GetStorageKey() != "reports/run-1" {
		t.Fatalf("incomplete terminal run: %+v", completed)
	}
	if completed.GetSummary().GetAttemptedInputs() != 1 || completed.GetSummary().GetAcceptedInputs() != 1 {
		t.Fatalf("missing final progress: %+v", completed.GetSummary())
	}
	if persisted.GetRun().GetStatus() != testrunner.RunStatus_RUN_STATUS_COMPLETED || persisted.GetRun().GetFinishedAt() == nil {
		t.Fatalf("persisted report has wrong lifecycle state: %+v", persisted.GetRun())
	}

	again, err := manager.Start(context.Background(), testRequest("run-1"))
	if err != nil {
		t.Fatal(err)
	}
	cancelled, err := manager.Cancel("run-1")
	if err != nil {
		t.Fatal(err)
	}
	if again.GetStatus() != testrunner.RunStatus_RUN_STATUS_COMPLETED || cancelled.GetStatus() != testrunner.RunStatus_RUN_STATUS_COMPLETED ||
		!cancelled.GetFinishedAt().AsTime().Equal(completed.GetFinishedAt().AsTime()) || executions.Load() != 1 {
		t.Fatalf("terminal run changed or executed twice: again=%+v cancelled=%+v executions=%d", again, cancelled, executions.Load())
	}
}

func TestConcurrencyIsBoundedAndQueuedRunCanCancel(t *testing.T) {
	var active atomic.Int32
	var maximum atomic.Int32
	var executions atomic.Int32
	started := make(chan string, 2)
	release := make(chan struct{})
	executor := executorFunc(func(ctx context.Context, request *testrunner.StartRunRequest, _ *testrunner.RunConfiguration, _ ProgressFunc) (*ExecutionResult, error) {
		executions.Add(1)
		current := active.Add(1)
		defer active.Add(-1)
		for {
			previous := maximum.Load()
			if current <= previous || maximum.CompareAndSwap(previous, current) {
				break
			}
		}
		started <- request.GetRunId()
		select {
		case <-release:
			return completeResult(), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	manager := newTestManager(t, readyReadiness(), executor, successfulReporter(nil), 1)
	if _, err := manager.Start(context.Background(), testRequest("run-1")); err != nil {
		t.Fatal(err)
	}
	if runID := <-started; runID != "run-1" {
		t.Fatalf("first execution = %q", runID)
	}
	if _, err := manager.Start(context.Background(), testRequest("run-2")); err != nil {
		t.Fatal(err)
	}
	queued, err := manager.Get("run-2")
	if err != nil {
		t.Fatal(err)
	}
	if queued.GetStatus() != testrunner.RunStatus_RUN_STATUS_QUEUED || queued.GetConfiguration() == nil {
		t.Fatalf("second run was not visibly queued: %+v", queued)
	}
	if _, err := manager.Cancel("run-2"); err != nil {
		t.Fatal(err)
	}
	cancelled := waitForStatus(t, manager, "run-2", testrunner.RunStatus_RUN_STATUS_CANCELLED)
	if cancelled.GetStartedAt() != nil {
		t.Fatalf("queued cancellation started execution: %+v", cancelled)
	}
	close(release)
	waitForStatus(t, manager, "run-1", testrunner.RunStatus_RUN_STATUS_COMPLETED)
	if maximum.Load() != 1 || executions.Load() != 1 {
		t.Fatalf("maximum active = %d, executions = %d; want 1 and 1", maximum.Load(), executions.Load())
	}
}

func TestActiveCancellationWaitsForWorkerAndIgnoresLateProgress(t *testing.T) {
	started := make(chan struct{})
	var progress ProgressFunc
	executor := executorFunc(func(ctx context.Context, _ *testrunner.StartRunRequest, _ *testrunner.RunConfiguration, update ProgressFunc) (*ExecutionResult, error) {
		progress = update
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	manager := newTestManager(t, readyReadiness(), executor, successfulReporter(nil), 1)
	if _, err := manager.Start(context.Background(), testRequest("run-1")); err != nil {
		t.Fatal(err)
	}
	<-started
	if _, err := manager.Cancel("run-1"); err != nil {
		t.Fatal(err)
	}
	cancelled := waitForStatus(t, manager, "run-1", testrunner.RunStatus_RUN_STATUS_CANCELLED)
	if cancelled.GetStartedAt() == nil || cancelled.GetFinishedAt() == nil || cancelled.GetError() != nil {
		t.Fatalf("unexpected cancellation result: %+v", cancelled)
	}
	if err := progress(testSummary(1, 1, 1, 0, 0)); err != nil {
		t.Fatal(err)
	}
	afterLateProgress, err := manager.Get("run-1")
	if err != nil {
		t.Fatal(err)
	}
	if afterLateProgress.GetSummary().GetAttemptedInputs() != 0 || !afterLateProgress.GetFinishedAt().AsTime().Equal(cancelled.GetFinishedAt().AsTime()) {
		t.Fatalf("late progress changed terminal run: %+v", afterLateProgress)
	}
}

func TestReadinessFailureIsTerminalWithoutStartingExecution(t *testing.T) {
	checker := readyReadiness()
	checker.wait = func(_ context.Context, result *readiness.Result) (*readiness.Result, error) {
		result.Readiness.Status = testrunner.ChannelReadiness_CHANNEL_READINESS_ERROR
		return result, &readiness.Error{Code: readiness.ErrorCodeReadinessFailed, Message: "worker failed"}
	}
	var executions atomic.Int32
	executor := executorFunc(func(context.Context, *testrunner.StartRunRequest, *testrunner.RunConfiguration, ProgressFunc) (*ExecutionResult, error) {
		executions.Add(1)
		return completeResult(), nil
	})
	manager := newTestManager(t, checker, executor, successfulReporter(nil), 1)
	if _, err := manager.Start(context.Background(), testRequest("run-1")); err != nil {
		t.Fatal(err)
	}
	failed := waitForStatus(t, manager, "run-1", testrunner.RunStatus_RUN_STATUS_FAILED)
	if failed.GetError().GetCode() != readiness.ErrorCodeReadinessFailed || failed.GetReadiness().GetStatus() != testrunner.ChannelReadiness_CHANNEL_READINESS_ERROR ||
		failed.GetStartedAt() != nil || failed.GetFinishedAt() == nil || executions.Load() != 0 {
		t.Fatalf("unexpected readiness failure: %+v, executions=%d", failed, executions.Load())
	}
}

func TestExecutionAndReportFailures(t *testing.T) {
	tests := []struct {
		name     string
		executor Executor
		reporter Reporter
		code     string
	}{
		{name: "execution", executor: executorFunc(func(context.Context, *testrunner.StartRunRequest, *testrunner.RunConfiguration, ProgressFunc) (*ExecutionResult, error) {
			return nil, errors.New("submission worker failed")
		}), reporter: successfulReporter(nil), code: ErrorCodeExecutionFailed},
		{name: "report", executor: executorFunc(func(context.Context, *testrunner.StartRunRequest, *testrunner.RunConfiguration, ProgressFunc) (*ExecutionResult, error) {
			return completeResult(), nil
		}), reporter: reporterFunc(func(context.Context, *testrunner.Report) (*testrunner.ReportRef, error) {
			return nil, errors.New("storage unavailable")
		}), code: ErrorCodeReportFailed},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager := newTestManager(t, readyReadiness(), test.executor, test.reporter, 1)
			if _, err := manager.Start(context.Background(), testRequest("run-1")); err != nil {
				t.Fatal(err)
			}
			failed := waitForStatus(t, manager, "run-1", testrunner.RunStatus_RUN_STATUS_FAILED)
			if failed.GetError().GetCode() != test.code || failed.GetFinishedAt() == nil || failed.GetReport() != nil {
				t.Fatalf("unexpected failure: %+v", failed)
			}
		})
	}
}

func TestSuccessfulReportCompletesAfterCancellationRequest(t *testing.T) {
	persisting := make(chan struct{})
	release := make(chan struct{})
	var persisted *testrunner.Report
	reporter := reporterFunc(func(reportContext context.Context, report *testrunner.Report) (*testrunner.ReportRef, error) {
		persisted = report
		close(persisting)
		<-release
		if err := reportContext.Err(); err != nil {
			return nil, err
		}
		return &testrunner.ReportRef{StorageKey: "reports/run-1", ReportVersion: testrunner.ReportAPIVersion}, nil
	})
	executor := executorFunc(func(context.Context, *testrunner.StartRunRequest, *testrunner.RunConfiguration, ProgressFunc) (*ExecutionResult, error) {
		return completeResult(), nil
	})
	manager := newTestManager(t, readyReadiness(), executor, reporter, 1)
	if _, err := manager.Start(context.Background(), testRequest("run-1")); err != nil {
		t.Fatal(err)
	}
	<-persisting
	cancelling, err := manager.Cancel("run-1")
	if err != nil {
		t.Fatal(err)
	}
	if cancelling.GetStatus() != testrunner.RunStatus_RUN_STATUS_CANCELLING {
		t.Fatalf("cancellation response = %s", cancelling.GetStatus())
	}
	close(release)
	completed := waitForStatus(t, manager, "run-1", testrunner.RunStatus_RUN_STATUS_COMPLETED)
	if completed.GetReport().GetStorageKey() != "reports/run-1" || persisted.GetRun().GetStatus() != testrunner.RunStatus_RUN_STATUS_COMPLETED {
		t.Fatalf("registry and artifact disagree: run=%+v artifact=%+v", completed, persisted.GetRun())
	}
}

func TestSuccessfulReportCompletesAfterShutdownRequest(t *testing.T) {
	persisting := make(chan struct{})
	release := make(chan struct{})
	reporter := reporterFunc(func(reportContext context.Context, _ *testrunner.Report) (*testrunner.ReportRef, error) {
		close(persisting)
		<-release
		if err := reportContext.Err(); err != nil {
			return nil, err
		}
		return &testrunner.ReportRef{StorageKey: "reports/run-1", ReportVersion: testrunner.ReportAPIVersion}, nil
	})
	executor := executorFunc(func(context.Context, *testrunner.StartRunRequest, *testrunner.RunConfiguration, ProgressFunc) (*ExecutionResult, error) {
		return completeResult(), nil
	})
	manager := newTestManager(t, readyReadiness(), executor, reporter, 1)
	if _, err := manager.Start(context.Background(), testRequest("run-1")); err != nil {
		t.Fatal(err)
	}
	<-persisting
	manager.Close()
	close(release)
	manager.Wait()
	completed, err := manager.Get("run-1")
	if err != nil {
		t.Fatal(err)
	}
	if completed.GetStatus() != testrunner.RunStatus_RUN_STATUS_COMPLETED || completed.GetReport().GetStorageKey() != "reports/run-1" {
		t.Fatalf("successful report did not commit during shutdown: %+v", completed)
	}
}

func TestCloseInterruptsUnfinishedRun(t *testing.T) {
	started := make(chan struct{})
	executor := executorFunc(func(ctx context.Context, _ *testrunner.StartRunRequest, _ *testrunner.RunConfiguration, _ ProgressFunc) (*ExecutionResult, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	manager := newTestManager(t, readyReadiness(), executor, successfulReporter(nil), 1)
	if _, err := manager.Start(context.Background(), testRequest("run-1")); err != nil {
		t.Fatal(err)
	}
	<-started
	manager.Close()
	manager.Wait()
	interrupted, err := manager.Get("run-1")
	if err != nil {
		t.Fatal(err)
	}
	if interrupted.GetStatus() != testrunner.RunStatus_RUN_STATUS_INTERRUPTED || interrupted.GetError().GetCode() != ErrorCodeRunInterrupted || interrupted.GetFinishedAt() == nil {
		t.Fatalf("unexpected interrupted run: %+v", interrupted)
	}
	afterCancel, err := manager.Cancel("run-1")
	if err != nil {
		t.Fatal(err)
	}
	if afterCancel.GetStatus() != testrunner.RunStatus_RUN_STATUS_INTERRUPTED {
		t.Fatalf("cancel overwrote interruption: %+v", afterCancel)
	}
	if _, err := manager.Start(context.Background(), testRequest("run-2")); !errors.Is(err, ErrClosed) {
		t.Fatalf("Start after Close error = %v; want ErrClosed", err)
	}
}

func TestUnknownRunAndInvalidProgress(t *testing.T) {
	executor := executorFunc(func(_ context.Context, _ *testrunner.StartRunRequest, _ *testrunner.RunConfiguration, progress ProgressFunc) (*ExecutionResult, error) {
		if err := progress(testSummary(1, 1, 0, 1, 0)); err == nil {
			return nil, errors.New("invalid progress was accepted")
		}
		return nil, errors.New("progress rejected")
	})
	manager := newTestManager(t, readyReadiness(), executor, successfulReporter(nil), 1)
	if _, err := manager.Get("missing"); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("Get error = %v", err)
	}
	if _, err := manager.Cancel("missing"); !errors.Is(err, ErrRunNotFound) {
		t.Fatalf("Cancel error = %v", err)
	}
	if _, err := manager.Start(context.Background(), testRequest("run-1")); err != nil {
		t.Fatal(err)
	}
	failed := waitForStatus(t, manager, "run-1", testrunner.RunStatus_RUN_STATUS_FAILED)
	if failed.GetError().GetCode() != ErrorCodeExecutionFailed {
		t.Fatalf("unexpected invalid-progress failure: %+v", failed)
	}
}

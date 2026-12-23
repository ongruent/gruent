package execution

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	controller "github.com/ongruent/gruent/libs/protocols/controller"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/e2e/internal/lifecycle"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/durationpb"
)

const executionPlan = "sha256:1111111111111111111111111111111111111111111111111111111111111111"

type targetStub struct {
	response *controller.InputTargetResponse
	err      error
}

func (s targetStub) InputTarget(context.Context, *controller.InputTargetRequest, ...grpc.CallOption) (*controller.InputTargetResponse, error) {
	return s.response, s.err
}

func executionRequest(duration time.Duration, maximum float64, curve testrunner.LifecycleCurve) (*testrunner.StartRunRequest, *testrunner.RunConfiguration) {
	request := &testrunner.StartRunRequest{
		RunId: "run-1", OrgId: "org-1", SpaceId: "space-1", ChannelId: "channel-1",
		Payloads: []*testrunner.InputPayload{
			{Id: "one", ContentType: "application/json", Body: []byte(`{"number":1}`)},
			{Id: "two", ContentType: "application/json", Body: []byte(`{"number":2}`)},
		},
		Duration: durationpb.New(duration), MaxRequestsPerSecond: maximum, LifecycleCurve: curve,
	}
	configuration, err := testrunner.ResolveConfiguration(request, executionPlan, 10000)
	if err != nil {
		panic(err)
	}
	return request, configuration
}

func target(channelID string, concurrent int32) *controller.InputTargetResponse {
	return &controller.InputTargetResponse{
		ChannelId: channelID, PlanFingerprint: executionPlan, Method: http.MethodPut,
		ResponseMode: "sync", TimeoutMs: 1000, MaxConcurrentExecutions: concurrent, MaxQueuedExecutions: 2,
	}
}

func execute(t *testing.T, executor *Executor, request *testrunner.StartRunRequest, configuration *testrunner.RunConfiguration) (*ExecutionResult, []*testrunner.ReportSummary, error) {
	t.Helper()
	var mu sync.Mutex
	var snapshots []*testrunner.ReportSummary
	result, err := executor.Execute(context.Background(), request, configuration, func(summary *testrunner.ReportSummary) error {
		mu.Lock()
		defer mu.Unlock()
		snapshots = append(snapshots, summary)
		return nil
	})
	return result, snapshots, err
}

func TestExecutorSubmitsCurveAndTracksOutcomes(t *testing.T) {
	var requests atomic.Uint64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := requests.Add(1)
		if r.Method != http.MethodPut || r.URL.Path != "/base/v1/trigger/http/channel-1" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected request: %s %s %s", r.Method, r.URL.Path, r.Header.Get("Content-Type"))
		}
		body, _ := io.ReadAll(r.Body)
		if current == 1 && string(body) != `{"number":1}` || current == 2 && string(body) != `{"number":2}` {
			t.Errorf("request %d body = %s", current, body)
		}
		switch current {
		case 1:
			w.WriteHeader(http.StatusNoContent)
		case 2:
			w.WriteHeader(http.StatusTooManyRequests)
		default:
			connection, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			_ = connection.Close()
		}
	}))
	defer server.Close()
	executor, err := New(targetStub{response: target("channel-1", 3)}, server.URL+"/base/", 1)
	if err != nil {
		t.Fatal(err)
	}
	request, configuration := executionRequest(120*time.Millisecond, 25, testrunner.LifecycleCurve_LIFECYCLE_CURVE_SQUARE)
	result, snapshots, err := execute(t, executor, request, configuration)
	if err != nil {
		t.Fatal(err)
	}
	summary := result.Summary
	if summary.GetScheduledInputs() != 3 || summary.GetAttemptedInputs() != 3 || summary.GetAcceptedInputs() != 1 || summary.GetRejectedInputs() != 1 || summary.GetSubmissionErrors() != 1 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	if summary.GetHttpStatusCounts()[204] != 1 || summary.GetHttpStatusCounts()[429] != 1 || summary.GetAchievedRequestsPerSecond() <= 0 || summary.GetAcceptedRequestsPerSecond() <= 0 {
		t.Fatalf("unexpected rates/statuses: %+v", summary)
	}
	if result.LatencyMs.GetCount() != 3 || len(result.Errors) != 1 || result.Errors[0].GetCode() != "SUBMISSION_ERROR" {
		t.Fatalf("unexpected measurements: %+v errors=%+v", result.LatencyMs, result.Errors)
	}
	report := testrunner.NewReport(&testrunner.Run{Configuration: configuration, Summary: summary})
	report.LatencyMs = result.LatencyMs
	report.Buckets = result.Buckets
	report.Errors = result.Errors
	if err := report.Validate(); err != nil {
		t.Fatalf("invalid execution report: %v", err)
	}
	if len(snapshots) < 2 || snapshots[0].GetAttemptedInputs() != 0 || snapshots[len(snapshots)-1].GetAttemptedInputs() != 3 {
		t.Fatalf("missing live progress: %+v", snapshots)
	}
}

func TestExecutorBoundsInFlightRequests(t *testing.T) {
	var active atomic.Int32
	var maximum atomic.Int32
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		current := active.Add(1)
		defer active.Add(-1)
		requests.Add(1)
		for {
			previous := maximum.Load()
			if current <= previous || maximum.CompareAndSwap(previous, current) {
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	executor, err := New(targetStub{response: target("channel-1", 2)}, server.URL, 1)
	if err != nil {
		t.Fatal(err)
	}
	request, configuration := executionRequest(100*time.Millisecond, 50, testrunner.LifecycleCurve_LIFECYCLE_CURVE_SQUARE)
	result, _, err := execute(t, executor, request, configuration)
	if err != nil {
		t.Fatal(err)
	}
	if maximum.Load() > 2 || requests.Load() != 5 || result.Summary.GetAcceptedInputs() != 5 {
		t.Fatalf("maximum active = %d requests = %d summary = %+v", maximum.Load(), requests.Load(), result.Summary)
	}
}

func TestExecutorCancellationStopsSchedulingAndSettlesAttempt(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		close(started)
		<-release
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	executor, err := New(targetStub{response: target("channel-1", 1)}, server.URL, 1)
	if err != nil {
		t.Fatal(err)
	}
	request, configuration := executionRequest(time.Second, 10, testrunner.LifecycleCurve_LIFECYCLE_CURVE_SQUARE)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var result *ExecutionResult
	var executeErr error
	go func() {
		defer close(done)
		result, executeErr = executor.Execute(ctx, request, configuration, func(*testrunner.ReportSummary) error { return nil })
	}()
	<-started
	cancel()
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("executor did not settle after cancellation")
	}
	if executeErr != nil {
		t.Fatal(executeErr)
	}
	if requests.Load() != 1 || result.Summary.GetScheduledInputs() != 1 || result.Summary.GetAttemptedInputs() != 1 || result.Summary.GetAcceptedInputs()+result.Summary.GetSubmissionErrors() != 1 {
		t.Fatalf("unexpected cancellation result: requests=%d summary=%+v", requests.Load(), result.Summary)
	}
}

func TestExecutorRejectsChangedPlan(t *testing.T) {
	executor, err := New(targetStub{response: target("channel-1", 1)}, "http://localhost:9001", 1)
	if err != nil {
		t.Fatal(err)
	}
	executor.controller = targetStub{response: &controller.InputTargetResponse{ChannelId: "channel-1", PlanFingerprint: "sha256:changed"}}
	request, configuration := executionRequest(time.Second, 1, testrunner.LifecycleCurve_LIFECYCLE_CURVE_SQUARE)
	_, _, err = execute(t, executor, request, configuration)
	if err == nil {
		t.Fatal("executor accepted a changed plan")
	}
}

func TestNewValidatesOrigin(t *testing.T) {
	for _, origin := range []string{"", "localhost:9001", "ftp://localhost", "https://user:pass@localhost"} {
		t.Run(fmt.Sprintf("origin_%q", origin), func(t *testing.T) {
			if _, err := New(targetStub{}, origin, 1); err == nil {
				t.Fatal("invalid origin was accepted")
			}
		})
	}
}

var _ lifecycle.Executor = (*Executor)(nil)

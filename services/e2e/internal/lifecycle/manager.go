// Package lifecycle owns test-run admission, progress, cancellation, and terminal state.
package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/e2e/internal/readiness"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const defaultReadinessTimeout = 30 * time.Second

const (
	ErrorCodeExecutionUnavailable = "EXECUTION_UNAVAILABLE"
	ErrorCodeExecutionFailed      = "EXECUTION_FAILED"
	ErrorCodeInvalidResult        = "EXECUTION_RESULT_INVALID"
	ErrorCodeReportUnavailable    = "REPORT_UNAVAILABLE"
	ErrorCodeReportFailed         = "REPORT_FAILED"
	ErrorCodeRunFailed            = "RUN_FAILED"
	ErrorCodeRunInterrupted       = "RUN_INTERRUPTED"
)

var (
	ErrRunNotFound = errors.New("test run not found")
	ErrClosed      = errors.New("test-run lifecycle is shutting down")
)

// Readiness resolves an immutable run configuration before admission and then waits for its plan.
type Readiness interface {
	Resolve(context.Context, *testrunner.StartRunRequest, uint64) (*readiness.Result, error)
	Wait(context.Context, *readiness.Result) (*readiness.Result, error)
}

// ProgressFunc publishes an immutable progress snapshot to polling clients.
type ProgressFunc func(*testrunner.ReportSummary) error

// Executor schedules inputs and waits for all in-flight submissions to settle. The request and
// configuration are private copies; raw payloads are never retained in the run registry.
type Executor interface {
	Execute(context.Context, *testrunner.StartRunRequest, *testrunner.RunConfiguration, ProgressFunc) (*ExecutionResult, error)
}

// Reporter persists a complete report and returns its storage reference.
type Reporter interface {
	Persist(context.Context, *testrunner.Report) (*testrunner.ReportRef, error)
}

// ExecutionResult contains measurements that are not part of the polling summary.
type ExecutionResult struct {
	Summary   *testrunner.ReportSummary
	LatencyMs *testrunner.LatencyMetrics
	Buckets   []*testrunner.TimeBucket
	Errors    []*testrunner.AggregatedError
}

type managedRun struct {
	run       *testrunner.Run
	ctx       context.Context
	cancel    context.CancelFunc
	reporting bool
}

// Manager serializes each run's state changes and bounds active readiness/execution work. Runs are
// kept in memory; Close interrupts unfinished work instead of allowing late execution results to
// change it. Durable reconstruction after a process crash requires a persistent registry.
type Manager struct {
	readiness        Readiness
	executor         Executor
	reporter         Reporter
	maxTotalInputs   uint64
	admission        chan struct{}
	slots            chan struct{}
	readinessTimeout time.Duration
	now              func() time.Time

	mu      sync.Mutex
	runs    map[string]*managedRun
	closed  bool
	workers sync.WaitGroup
}

// New constructs a lifecycle manager. maxConcurrentRuns includes readiness checks, execution, and
// report persistence; additional accepted runs remain queued.
func New(readinessChecker Readiness, executor Executor, reporter Reporter, maxTotalInputs uint64, maxConcurrentRuns int) (*Manager, error) {
	if maxConcurrentRuns <= 0 {
		return nil, errors.New("maximum concurrent runs must be positive")
	}
	return &Manager{
		readiness: readinessChecker, executor: executor, reporter: reporter,
		maxTotalInputs: maxTotalInputs, admission: make(chan struct{}, maxConcurrentRuns),
		slots:            make(chan struct{}, maxConcurrentRuns),
		readinessTimeout: defaultReadinessTimeout, now: time.Now, runs: make(map[string]*managedRun),
	}, nil
}

// Start validates and resolves a request before making it visible as a queued run. Retrying an
// admitted run ID returns its current snapshot without starting duplicate work.
func (m *Manager) Start(ctx context.Context, request *testrunner.StartRunRequest) (*testrunner.Run, error) {
	if err := request.Validate(m.maxTotalInputs); err != nil {
		return nil, err
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, ErrClosed
	}
	if existing := m.runs[request.GetRunId()]; existing != nil {
		run := cloneRun(existing.run)
		m.mu.Unlock()
		return run, nil
	}
	m.mu.Unlock()

	select {
	case m.admission <- struct{}{}:
		defer func() { <-m.admission }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, ErrClosed
	}
	if existing := m.runs[request.GetRunId()]; existing != nil {
		run := cloneRun(existing.run)
		m.mu.Unlock()
		return run, nil
	}
	m.mu.Unlock()

	if m.readiness == nil {
		return nil, errors.New("channel readiness checks are unavailable")
	}
	prepared, err := m.readiness.Resolve(ctx, request, m.maxTotalInputs)
	if err != nil {
		return nil, err
	}
	if prepared == nil || prepared.Configuration == nil {
		return nil, errors.New("channel readiness did not resolve a run configuration")
	}

	requestCopy := proto.Clone(request).(*testrunner.StartRunRequest)
	configuration := proto.Clone(prepared.Configuration).(*testrunner.RunConfiguration)
	runContext, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		cancel()
		return nil, ErrClosed
	}
	if existing := m.runs[request.GetRunId()]; existing != nil {
		run := cloneRun(existing.run)
		m.mu.Unlock()
		cancel()
		return run, nil
	}
	entry := &managedRun{
		run: &testrunner.Run{
			RunId: request.GetRunId(), Configuration: configuration,
			Status:    testrunner.RunStatus_RUN_STATUS_QUEUED,
			CreatedAt: timestamppb.New(m.now().UTC()), Readiness: cloneReadiness(prepared.Readiness),
			Summary: &testrunner.ReportSummary{PlannedInputs: configuration.GetPlannedInputs()},
		},
		ctx: runContext, cancel: cancel,
	}
	m.runs[request.GetRunId()] = entry
	m.workers.Add(1)
	run := cloneRun(entry.run)
	m.mu.Unlock()

	go m.execute(entry, requestCopy, prepared)
	return run, nil
}

// Get returns a private snapshot safe for the caller to mutate.
func (m *Manager) Get(runID string) (*testrunner.Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := m.runs[runID]
	if entry == nil {
		return nil, ErrRunNotFound
	}
	return cloneRun(entry.run), nil
}

// Cancel requests cancellation and leaves the run nonterminal until its worker settles. Cancellation
// of an already terminal run is idempotent and does not change its outcome.
func (m *Manager) Cancel(runID string) (*testrunner.Run, error) {
	m.mu.Lock()
	entry := m.runs[runID]
	if entry == nil {
		m.mu.Unlock()
		return nil, ErrRunNotFound
	}
	if !entry.run.GetStatus().IsTerminal() {
		entry.run.Status = testrunner.RunStatus_RUN_STATUS_CANCELLING
		if !entry.reporting {
			entry.cancel()
		}
	}
	run := cloneRun(entry.run)
	m.mu.Unlock()
	return run, nil
}

// Close rejects new runs, cancels workers, and interrupts unfinished execution. A report already
// being persisted can still commit a completed run; failed persistence becomes interrupted. It is
// safe to call Close more than once. Use Wait when the caller must wait for cleanup before exiting.
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	for _, entry := range m.runs {
		if !entry.run.GetStatus().IsTerminal() {
			if entry.reporting {
				entry.run.Status = testrunner.RunStatus_RUN_STATUS_CANCELLING
				continue
			}
			entry.run.Status = testrunner.RunStatus_RUN_STATUS_INTERRUPTED
			entry.run.Error = &testrunner.RunError{Code: ErrorCodeRunInterrupted, Message: "test service stopped before the run finished"}
			entry.run.FinishedAt = timestamppb.New(m.now().UTC())
			entry.cancel()
		}
	}
	m.mu.Unlock()
}

// Wait blocks until all admitted workers have returned.
func (m *Manager) Wait() { m.workers.Wait() }

func (m *Manager) execute(entry *managedRun, request *testrunner.StartRunRequest, prepared *readiness.Result) {
	defer m.workers.Done()
	acquired := false
	defer func() {
		if recovered := recover(); recovered != nil {
			m.fail(entry, ErrorCodeRunFailed, fmt.Errorf("test run failed unexpectedly"))
		}
		if acquired {
			<-m.slots
		}
	}()

	select {
	case m.slots <- struct{}{}:
		acquired = true
	case <-entry.ctx.Done():
		m.finishStop(entry)
		return
	}
	if !m.advance(entry, testrunner.RunStatus_RUN_STATUS_CHECKING_READINESS) {
		m.finishStop(entry)
		return
	}

	readinessContext := entry.ctx
	cancelReadiness := func() {}
	if m.readinessTimeout > 0 {
		readinessContext, cancelReadiness = context.WithTimeout(entry.ctx, m.readinessTimeout)
	}
	prepared, err := m.readiness.Wait(readinessContext, prepared)
	cancelReadiness()
	if prepared != nil {
		m.updateReadiness(entry, prepared.Readiness)
	}
	if err != nil {
		var readinessError *readiness.Error
		if errors.As(err, &readinessError) {
			m.fail(entry, readinessError.Code, err)
		} else {
			m.fail(entry, readiness.ErrorCodeReadinessFailed, err)
		}
		return
	}
	if prepared == nil {
		m.fail(entry, readiness.ErrorCodeReadinessFailed, errors.New("readiness returned no result"))
		return
	}
	if !m.advance(entry, testrunner.RunStatus_RUN_STATUS_RUNNING) {
		m.finishStop(entry)
		return
	}
	if m.executor == nil {
		m.fail(entry, ErrorCodeExecutionUnavailable, errors.New("input execution is not configured"))
		return
	}

	result, err := m.executor.Execute(entry.ctx, request, cloneConfiguration(entry.run.Configuration), func(summary *testrunner.ReportSummary) error {
		return m.updateSummary(entry, summary)
	})
	if result != nil && result.Summary != nil {
		if summaryErr := m.updateSummary(entry, result.Summary); summaryErr != nil && err == nil {
			err = summaryErr
		}
	}
	if err != nil {
		m.fail(entry, ErrorCodeExecutionFailed, err)
		return
	}
	if result == nil {
		m.fail(entry, ErrorCodeInvalidResult, errors.New("execution returned no result"))
		return
	}
	if m.reporter == nil {
		m.fail(entry, ErrorCodeReportUnavailable, errors.New("report persistence is not configured"))
		return
	}

	m.mu.Lock()
	reportRun := cloneRun(entry.run)
	m.mu.Unlock()
	finishedAt := timestamppb.New(m.now().UTC())
	if reportRun.GetSummary().GetScheduledInputs() != reportRun.GetConfiguration().GetPlannedInputs() {
		m.fail(entry, ErrorCodeInvalidResult, errors.New("completed execution did not schedule every planned input"))
		return
	}
	reportRun.Status = testrunner.RunStatus_RUN_STATUS_COMPLETED
	reportRun.FinishedAt = finishedAt
	reportRun.Error = nil
	report := testrunner.NewReport(reportRun)
	report.LatencyMs = result.LatencyMs
	report.Buckets = result.Buckets
	report.Errors = result.Errors
	if err := report.Validate(); err != nil {
		m.fail(entry, ErrorCodeInvalidResult, err)
		return
	}
	if !m.beginReport(entry) {
		return
	}
	reference, err := m.reporter.Persist(entry.ctx, report)
	if err != nil {
		m.fail(entry, ErrorCodeReportFailed, err)
		return
	}
	if reference == nil || reference.GetStorageKey() == "" || reference.GetReportVersion() == "" {
		m.fail(entry, ErrorCodeReportFailed, errors.New("report persistence returned an invalid reference"))
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if entry.run.GetStatus().IsTerminal() {
		return
	}
	// Successful persistence is the completion commit point. Cancellation or shutdown requested
	// while writing cannot leave a completed artifact behind a canceled or interrupted run.
	entry.reporting = false
	entry.run.Status = testrunner.RunStatus_RUN_STATUS_COMPLETED
	entry.run.Report = proto.Clone(reference).(*testrunner.ReportRef)
	entry.run.FinishedAt = finishedAt
}

func (m *Manager) beginReport(entry *managedRun) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if entry.run.GetStatus().IsTerminal() {
		return false
	}
	entry.reporting = true
	return true
}

func (m *Manager) advance(entry *managedRun, next testrunner.RunStatus) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	current := entry.run.GetStatus()
	if current.IsTerminal() || current == testrunner.RunStatus_RUN_STATUS_CANCELLING {
		return false
	}
	if next == testrunner.RunStatus_RUN_STATUS_CHECKING_READINESS && current != testrunner.RunStatus_RUN_STATUS_QUEUED {
		return false
	}
	if next == testrunner.RunStatus_RUN_STATUS_RUNNING && current != testrunner.RunStatus_RUN_STATUS_CHECKING_READINESS {
		return false
	}
	entry.run.Status = next
	if next == testrunner.RunStatus_RUN_STATUS_RUNNING && entry.run.StartedAt == nil {
		entry.run.StartedAt = timestamppb.New(m.now().UTC())
	}
	return true
}

func (m *Manager) updateReadiness(entry *managedRun, observation *testrunner.Readiness) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !entry.run.GetStatus().IsTerminal() {
		entry.run.Readiness = cloneReadiness(observation)
	}
}

func (m *Manager) updateSummary(entry *managedRun, summary *testrunner.ReportSummary) error {
	if err := validateSummary(entry.run.Configuration, summary); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	status := entry.run.GetStatus()
	if status == testrunner.RunStatus_RUN_STATUS_RUNNING || status == testrunner.RunStatus_RUN_STATUS_CANCELLING {
		entry.run.Summary = proto.Clone(summary).(*testrunner.ReportSummary)
	}
	return nil
}

func validateSummary(configuration *testrunner.RunConfiguration, summary *testrunner.ReportSummary) error {
	if summary == nil {
		return errors.New("progress summary is required")
	}
	planned := configuration.GetPlannedInputs()
	if summary.GetPlannedInputs() != planned {
		return errors.New("progress and configuration planned inputs differ")
	}
	if summary.GetScheduledInputs() > planned || summary.GetAttemptedInputs() > summary.GetScheduledInputs() {
		return errors.New("attempted inputs cannot exceed scheduled or planned inputs")
	}
	attempted := summary.GetAttemptedInputs()
	accepted := summary.GetAcceptedInputs()
	rejected := summary.GetRejectedInputs()
	submissionErrors := summary.GetSubmissionErrors()
	if accepted > attempted || rejected > attempted-accepted || submissionErrors > attempted-accepted-rejected ||
		attempted != accepted+rejected+submissionErrors {
		return errors.New("attempted inputs must equal accepted, rejected, and submission errors")
	}
	if summary.Elapsed != nil && (!summary.Elapsed.IsValid() || summary.Elapsed.AsDuration() < 0) {
		return errors.New("progress elapsed time must be valid and nonnegative")
	}
	for _, rate := range []float64{summary.GetAchievedRequestsPerSecond(), summary.GetAcceptedRequestsPerSecond()} {
		if math.IsNaN(rate) || math.IsInf(rate, 0) || rate < 0 {
			return errors.New("progress rates must be finite and nonnegative")
		}
	}
	return nil
}

func (m *Manager) fail(entry *managedRun, code string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if entry.run.GetStatus().IsTerminal() {
		return
	}
	if m.closed {
		m.interruptLocked(entry)
		return
	}
	if entry.run.GetStatus() == testrunner.RunStatus_RUN_STATUS_CANCELLING {
		m.cancelLocked(entry)
		return
	}
	entry.reporting = false
	entry.run.Status = testrunner.RunStatus_RUN_STATUS_FAILED
	entry.run.Error = &testrunner.RunError{Code: code, Message: err.Error()}
	entry.run.FinishedAt = timestamppb.New(m.now().UTC())
}

func (m *Manager) finishStop(entry *managedRun) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if entry.run.GetStatus().IsTerminal() {
		return
	}
	if m.closed {
		m.interruptLocked(entry)
	} else {
		m.cancelLocked(entry)
	}
}

func (m *Manager) cancelLocked(entry *managedRun) {
	entry.reporting = false
	entry.run.Status = testrunner.RunStatus_RUN_STATUS_CANCELLED
	entry.run.Error = nil
	entry.run.FinishedAt = timestamppb.New(m.now().UTC())
}

func (m *Manager) interruptLocked(entry *managedRun) {
	entry.reporting = false
	entry.run.Status = testrunner.RunStatus_RUN_STATUS_INTERRUPTED
	entry.run.Error = &testrunner.RunError{Code: ErrorCodeRunInterrupted, Message: "test service stopped before the run finished"}
	entry.run.FinishedAt = timestamppb.New(m.now().UTC())
}

func cloneRun(run *testrunner.Run) *testrunner.Run {
	if run == nil {
		return nil
	}
	return proto.Clone(run).(*testrunner.Run)
}

func cloneConfiguration(configuration *testrunner.RunConfiguration) *testrunner.RunConfiguration {
	if configuration == nil {
		return nil
	}
	return proto.Clone(configuration).(*testrunner.RunConfiguration)
}

func cloneReadiness(observation *testrunner.Readiness) *testrunner.Readiness {
	if observation == nil {
		return nil
	}
	return proto.Clone(observation).(*testrunner.Readiness)
}

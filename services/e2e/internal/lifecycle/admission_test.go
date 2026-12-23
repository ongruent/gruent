package lifecycle

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/e2e/internal/readiness"
)

func TestAdmissionResolutionIsBounded(t *testing.T) {
	checker := readyReadiness()
	var active atomic.Int32
	var maximum atomic.Int32
	var calls atomic.Int32
	firstResolve := make(chan struct{})
	releaseFirst := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-releaseFirst:
		default:
			close(releaseFirst)
		}
	})
	checker.resolve = func(_ context.Context, request *testrunner.StartRunRequest, _ uint64) (*readiness.Result, error) {
		call := calls.Add(1)
		current := active.Add(1)
		defer active.Add(-1)
		for {
			previous := maximum.Load()
			if current <= previous || maximum.CompareAndSwap(previous, current) {
				break
			}
		}
		if call == 1 {
			close(firstResolve)
			<-releaseFirst
		}
		return readyResult(request), nil
	}
	executor := executorFunc(func(context.Context, *testrunner.StartRunRequest, *testrunner.RunConfiguration, ProgressFunc) (*ExecutionResult, error) {
		return completeResult(), nil
	})
	manager := newTestManager(t, checker, executor, successfulReporter(nil), 1)
	startErrors := make(chan error, 2)
	go func() {
		_, err := manager.Start(context.Background(), testRequest("run-1"))
		startErrors <- err
	}()
	select {
	case <-firstResolve:
	case <-time.After(time.Second):
		t.Fatal("first resolution did not start")
	}
	go func() {
		_, err := manager.Start(context.Background(), testRequest("run-2"))
		startErrors <- err
	}()
	select {
	case err := <-startErrors:
		t.Fatalf("second Start returned while admission was saturated: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	close(releaseFirst)
	for index := 0; index < 2; index++ {
		select {
		case err := <-startErrors:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("admitted Start did not return")
		}
	}
	waitForStatus(t, manager, "run-1", testrunner.RunStatus_RUN_STATUS_COMPLETED)
	waitForStatus(t, manager, "run-2", testrunner.RunStatus_RUN_STATUS_COMPLETED)
	if maximum.Load() != 1 {
		t.Fatalf("maximum concurrent resolutions = %d; want 1", maximum.Load())
	}
}

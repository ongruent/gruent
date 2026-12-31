package deployments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/ongruent/gruent/libs/engine/routing"
	"github.com/ongruent/gruent/libs/engine/signing"
	"github.com/ongruent/gruent/services/controller/internal/plan"
	"github.com/ongruent/gruent/services/controller/internal/runtimes"
)

func TestEnvironmentsAreRoutedSeparately(t *testing.T) {
	ctx := context.Background()
	service, files, _, _ := newService(timerChannel(256))
	keyring, err := signing.NewKeyring(map[string]string{"test": testSigner().PublicKey()})
	if err != nil {
		t.Fatal(err)
	}
	reconciler := &routing.Reconciler{Reader: storageReader{files}, Keyring: keyring, Table: routing.NewTable()}

	production, err := service.Publish(ctx, "c1", EnvironmentProduction)
	if err != nil {
		t.Fatal(err)
	}
	sandbox, err := service.Publish(ctx, "c1", EnvironmentSandbox)
	if err != nil {
		t.Fatal(err)
	}
	if sandbox.DesiredVersion() == production.DesiredVersion() {
		t.Fatal("the sandbox runs production's plan, so it would receive production's triggers")
	}
	changes, err := reconciler.Reconcile(ctx)
	if err != nil || len(changes.Applied) != 2 || len(changes.Failed) > 0 {
		t.Fatalf("unexpected reconciliation %+v, %v", changes, err)
	}
	for _, state := range []State{production, sandbox} {
		if reconciler.Table.Version(state.Target().EntryKey()) != state.Routing.Version {
			t.Fatalf("%s is not routed", state.Environment)
		}
	}
	if timers := reconciler.Table.Timers(); len(timers) != 1 || timers[0].DeploymentID != production.ID {
		t.Fatalf("unexpected timers %+v", timers)
	}

	if _, err := service.Unpublish(ctx, "c1", EnvironmentSandbox); err != nil {
		t.Fatal(err)
	}
	changes, err = reconciler.Reconcile(ctx)
	if err != nil || len(changes.Removed) != 1 || changes.Removed[0] != sandbox.Target().EntryKey() {
		t.Fatalf("unexpected reconciliation %+v, %v", changes, err)
	}
}

type requesterFunc func(ctx context.Context, subject string, data []byte) ([]byte, error)

func (f requesterFunc) Request(ctx context.Context, subject string, data []byte) ([]byte, error) {
	return f(ctx, subject, data)
}

func TestTriggerTimerReportsWhyItWasRefused(t *testing.T) {
	ctx := context.Background()
	service, _, _, _ := newService(timerChannel(256))
	concurrent, queued := 2, 0
	service.SandboxLimits = plan.SandboxLimits{MaxConcurrentExecutions: &concurrent, MaxQueuedExecutions: &queued}
	sandbox, err := service.Publish(ctx, "c1", EnvironmentSandbox)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := observe(t, service, sandbox.ID, sandbox.DesiredVersion(), ObservedApplied); err != nil {
		t.Fatal(err)
	}

	cases := map[string]struct {
		reply routing.Reply
		err   error
		want  string
	}{
		"rate limit":  {reply: routing.Reply{Overflow: true, RetryAfterMs: 1500}, want: "the channel's sandbox reached its trigger rate limit, retry in 2 seconds"},
		"capacity":    {reply: routing.Reply{Overflow: true}, want: "the channel's sandbox is at capacity (at most 2 running and 0 queued executions), retry when one finishes"},
		"not running": {err: fmt.Errorf("nats: %w", routing.ErrNoResponders), want: ErrSandboxNotRunning.Error()},
		"no answer":   {err: fmt.Errorf("nats: %w", context.DeadlineExceeded), want: ErrNoAnswer.Error()},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			service.Requester = requesterFunc(func(context.Context, string, []byte) ([]byte, error) {
				data, _ := json.Marshal(tc.reply)
				return data, tc.err
			})
			_, err := service.TriggerTimer(ctx, "c1")
			if err == nil || err.Error() != tc.want {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
			var limitErr *LimitError
			if errors.As(err, &limitErr) != tc.reply.Overflow {
				t.Fatalf("unexpected error type %T", err)
			}
		})
	}
}

func TestSandboxLimitsReachTheSandboxWorkerOnly(t *testing.T) {
	ctx := context.Background()
	service, _, _, _ := newService(timerChannel(256))
	fake := &fakeRuntimes{workers: map[string]runtimes.Worker{}}
	service.Runtimes = fake
	memory, cpu := 128, 500
	service.SandboxLimits = plan.SandboxLimits{MemoryMiB: &memory, CPUMillis: &cpu}
	for _, environment := range []string{EnvironmentProduction, EnvironmentSandbox} {
		if _, err := service.Publish(ctx, "c1", environment); err != nil {
			t.Fatal(err)
		}
	}
	if worker := fake.workers[sandboxWorker]; worker.MemoryMiB != 128 || worker.CPUMillis != 500 {
		t.Fatalf("the sandbox worker is not limited: %+v", worker)
	}
	if worker := fake.workers[productionWorker]; worker.MemoryMiB != 256 || worker.CPUMillis != 0 {
		t.Fatalf("the production worker is limited: %+v", worker)
	}
}

func TestTriggerTimerPublishesToTheRunningSandbox(t *testing.T) {
	ctx := context.Background()
	service, _, _, source := newService(timerChannel(256))
	var subject string
	var invocation routing.Invocation
	published := 0
	service.Requester = requesterFunc(func(_ context.Context, to string, data []byte) ([]byte, error) {
		published++
		subject = to
		return []byte("{}"), json.Unmarshal(data, &invocation)
	})
	notRunning := func(step string) {
		t.Helper()
		if _, err := service.TriggerTimer(ctx, "c1"); !errors.Is(err, ErrSandboxNotRunning) || published != 0 {
			t.Fatalf("%s: expected ErrSandboxNotRunning, got %v", step, err)
		}
	}

	production, err := service.Publish(ctx, "c1", EnvironmentProduction)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := observe(t, service, production.ID, production.DesiredVersion(), ObservedApplied); err != nil {
		t.Fatal(err)
	}
	notRunning("only production runs")
	sandbox, err := service.Publish(ctx, "c1", EnvironmentSandbox)
	if err != nil {
		t.Fatal(err)
	}
	notRunning("the sandbox is starting")
	if _, err := observe(t, service, sandbox.ID, sandbox.DesiredVersion(), ObservedApplied); err != nil {
		t.Fatal(err)
	}

	source["c1"] = []byte("{}") // later changes to the draft don't matter
	id, err := service.TriggerTimer(ctx, "c1")
	if err != nil {
		t.Fatal(err)
	}
	if published != 1 || subject != sandbox.Target().InvocationSubject() || subject == production.Target().InvocationSubject() {
		t.Fatalf("published %d invocation(s) to %s", published, subject)
	}
	if invocation.ID != id || invocation.DeploymentID != sandbox.ID || invocation.PlanVersion != sandbox.DesiredVersion() ||
		invocation.Trigger != routing.TriggerTimer || invocation.StepID != "n1" || invocation.Reply == nil || invocation.Reply.Mode != routing.ResponseModeAsync {
		t.Fatalf("unexpected invocation %+v", invocation)
	}

	published = 0
	if _, err := service.Unpublish(ctx, "c1", EnvironmentSandbox); err != nil {
		t.Fatal(err)
	}
	notRunning("the sandbox was stopped")
}

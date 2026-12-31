package deployments

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/ongruent/gruent/libs/engine/routing"
	"github.com/ongruent/gruent/libs/engine/signing"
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

func TestTriggerTimerPublishesToTheRunningSandbox(t *testing.T) {
	ctx := context.Background()
	service, _, _, source := newService(timerChannel(256))
	var subject string
	var invocation routing.Invocation
	published := 0
	service.PublishInvocation = func(_ context.Context, to string, data []byte) error {
		published++
		subject = to
		return json.Unmarshal(data, &invocation)
	}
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
		invocation.Trigger != routing.TriggerTimer || invocation.StepID != "n1" {
		t.Fatalf("unexpected invocation %+v", invocation)
	}

	published = 0
	if _, err := service.Unpublish(ctx, "c1", EnvironmentSandbox); err != nil {
		t.Fatal(err)
	}
	notRunning("the sandbox was stopped")
}

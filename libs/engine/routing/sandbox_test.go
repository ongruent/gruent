package routing

import (
	"errors"
	"slices"
	"testing"
	"time"
)

var (
	production = Target{ChannelID: "c1", DeploymentID: "d1", Environment: EnvironmentProduction}
	sandbox    = Target{ChannelID: "c1", DeploymentID: "d2", Environment: EnvironmentSandbox}
)

// targetArtifact has an HTTP and a timer binding for the target.
func targetArtifact(target Target) Artifact {
	artifact := testArtifact(target.ChannelID, "POST")
	artifact.Bindings.HTTP[0].Path = target.HTTPPath()
	artifact.Bindings.HTTP[0].Subject = target.InvocationSubject()
	artifact.Bindings.Timer = []TimerBinding{{BindingID: "bind_t", StepID: "t", CronExpression: "* * * * *", Subject: target.InvocationSubject()}}
	return artifact
}

func TestProductionNamesDoNotDependOnTheDeployment(t *testing.T) {
	if production.HTTPPath() != "/v1/trigger/http/c1" || production.InvocationSubject() != "gruent.v1.invocations.c1" || production.EntryKey() != "routing/v1/channels/c1.json" {
		t.Fatalf("production names changed: %s %s %s", production.HTTPPath(), production.InvocationSubject(), production.EntryKey())
	}
}

func TestAChannelIsRoutedPerDeployment(t *testing.T) {
	signer, storage, reconciler := setup(t)
	storage.publishTo(t, signer, production, targetArtifact(production))
	storage.publishTo(t, signer, sandbox, targetArtifact(sandbox))
	changes := reconcile(t, reconciler)
	if !slices.Equal(changes.Applied, []string{production.EntryKey(), sandbox.EntryKey()}) || len(changes.Failed) > 0 {
		t.Fatalf("unexpected changes: %+v", changes)
	}

	for _, target := range []Target{production, sandbox} {
		route, _, err := reconciler.Table.MatchHTTP("POST", target.HTTPPath())
		if err != nil || route.Binding.Subject != target.InvocationSubject() || route.DeploymentID != target.DeploymentID || route.Environment != target.Environment {
			t.Fatalf("unexpected route for %+v: %+v, %v", target, route, err)
		}
	}

	// Only production's timer is scheduled.
	timers := reconciler.Table.Timers()
	if len(timers) != 1 || timers[0].DeploymentID != production.DeploymentID {
		t.Fatalf("unexpected timers: %+v", timers)
	}
	if tick := TimerInvocation(timers[0], "i1", time.Now()); tick.DeploymentID != production.DeploymentID {
		t.Fatalf("the invocation does not name its deployment: %+v", tick)
	}

	// Stopping the sandbox keeps production's route.
	delete(storage, sandbox.EntryKey())
	delete(storage, sandbox.EntryKey()+".sig")
	if changes := reconcile(t, reconciler); !slices.Equal(changes.Removed, []string{sandbox.EntryKey()}) {
		t.Fatalf("unexpected changes: %+v", changes)
	}
	if _, _, err := reconciler.Table.MatchHTTP("POST", sandbox.HTTPPath()); !errors.Is(err, ErrNoRoute) {
		t.Fatalf("the sandbox is still routed: %v", err)
	}
	if _, _, err := reconciler.Table.MatchHTTP("POST", production.HTTPPath()); err != nil {
		t.Fatalf("production is no longer routed: %v", err)
	}
}

func TestASandboxEntryCannotRouteToProduction(t *testing.T) {
	cases := map[string]func(*Artifact){
		"path":          func(a *Artifact) { a.Bindings.HTTP[0].Path = production.HTTPPath() },
		"HTTP subject":  func(a *Artifact) { a.Bindings.HTTP[0].Subject = production.InvocationSubject() },
		"timer subject": func(a *Artifact) { a.Bindings.Timer[0].Subject = production.InvocationSubject() },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			signer, storage, reconciler := setup(t)
			artifact := targetArtifact(sandbox)
			mutate(&artifact)
			storage.publishTo(t, signer, sandbox, artifact)
			if changes := reconcile(t, reconciler); changes.Failed[sandbox.EntryKey()] == nil || len(changes.Applied) > 0 {
				t.Fatalf("expected the entry to be rejected, got %+v", changes)
			}
		})
	}
}

// An entry that starts to name its deployment is applied even if its routing artifact didn't change.
func TestReconcileAppliesAnEntryThatNamesItsDeployment(t *testing.T) {
	signer, storage, reconciler := setup(t)
	storage.publish(t, signer, targetArtifact(production))
	reconcile(t, reconciler)
	storage.publishTo(t, signer, production, targetArtifact(production))
	reconcile(t, reconciler)
	if route, _, err := reconciler.Table.MatchHTTP("POST", production.HTTPPath()); err != nil || route.DeploymentID != production.DeploymentID {
		t.Fatalf("unexpected route %+v, %v", route, err)
	}
}

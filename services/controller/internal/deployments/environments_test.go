package deployments

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/ongruent/gruent/libs/engine/routing"
	"github.com/ongruent/gruent/libs/engine/workers"
	"github.com/ongruent/gruent/services/controller/internal/runtimes"
)

// fakeRuntimes records the workers that exist and the order of calls.
type fakeRuntimes struct {
	workers   map[string]runtimes.Worker
	calls     []string
	deployErr error
	removeErr error
}

func (f *fakeRuntimes) Deploy(_ context.Context, worker runtimes.Worker) error {
	f.calls = append(f.calls, "deploy "+worker.Name)
	if f.deployErr != nil {
		return f.deployErr
	}
	f.workers[worker.Name] = worker
	return nil
}

func (f *fakeRuntimes) Remove(_ context.Context, name string) error {
	f.calls = append(f.calls, "remove "+name)
	if f.removeErr != nil {
		return f.removeErr
	}
	delete(f.workers, name)
	return nil
}

const (
	productionWorker = "deployment-c1-production"
	sandboxWorker    = "deployment-c1-sandbox"
)

func observe(t *testing.T, service *Service, deploymentID, version, status string) (State, error) {
	t.Helper()
	data, err := json.Marshal(workers.Observation{
		Kind: workers.KindObservation, DeploymentID: deploymentID, ChannelID: "c1", PlanVersion: version, Status: status,
	})
	if err != nil {
		t.Fatal(err)
	}
	return service.HandleObservation(context.Background(), data)
}

func TestSandboxNeverChangesProduction(t *testing.T) {
	ctx := context.Background()
	service, files, _, source := newService(timerChannel(256))
	fake := &fakeRuntimes{workers: map[string]runtimes.Worker{}}
	service.Runtimes = fake

	published, err := service.Publish(ctx, "c1", EnvironmentProduction)
	if err != nil {
		t.Fatal(err)
	}
	production, err := observe(t, service, published.ID, published.DesiredVersion(), ObservedApplied)
	if err != nil || !production.Converged() {
		t.Fatalf("production is not running: %+v, %v", production, err)
	}
	productionEntry := string(files.Objects[routing.EntryKey("c1")])
	productionRuntime := fake.workers[productionWorker]
	unchanged := func(step string) {
		t.Helper()
		state, err := service.Status(ctx, "c1", EnvironmentProduction)
		if err != nil || !reflect.DeepEqual(state, production) {
			t.Fatalf("%s changed the production state: %+v, %v", step, state, err)
		}
		if string(files.Objects[routing.EntryKey("c1")]) != productionEntry {
			t.Fatalf("%s changed the production route", step)
		}
		if fake.workers[productionWorker] != productionRuntime {
			t.Fatalf("%s changed the production worker", step)
		}
	}

	source["c1"] = timerChannel(512)
	sandbox, err := service.Publish(ctx, "c1", EnvironmentSandbox)
	if err != nil {
		t.Fatal(err)
	}
	if sandbox.ID == production.ID || sandbox.Worker != sandboxWorker || fake.workers[sandboxWorker].Environment != EnvironmentSandbox {
		t.Fatalf("unexpected sandbox %+v", sandbox)
	}
	unchanged("starting a sandbox")

	for _, status := range []string{ObservedApplied, ObservedFailed} {
		if sandbox, err = observe(t, service, sandbox.ID, sandbox.DesiredVersion(), status); err != nil || sandbox.ObservedStatus != status {
			t.Fatalf("observation was not recorded: %+v, %v", sandbox, err)
		}
		unchanged("a sandbox that reported " + status)
	}

	source["c1"] = timerChannel(1)
	if _, err := service.Publish(ctx, "c1", EnvironmentSandbox); err == nil {
		t.Fatal("expected a compile failure")
	}
	unchanged("a sandbox that does not compile")

	source["c1"] = timerChannel(512)
	fake.deployErr = errors.New("no capacity")
	var deployErr *DeployError
	if _, err := service.Publish(ctx, "c1", EnvironmentSandbox); !errors.As(err, &deployErr) {
		t.Fatalf("expected a deploy failure, got %v", err)
	}
	fake.deployErr = nil
	unchanged("a sandbox that does not deploy")

	if _, err := service.Unpublish(ctx, "c1", EnvironmentSandbox); err != nil {
		t.Fatal(err)
	}
	if _, ok := fake.workers[sandboxWorker]; ok {
		t.Fatal("stopping the sandbox kept its worker")
	}
	if sandbox, err = observe(t, service, sandbox.ID, sandbox.DesiredVersion(), ObservedStopped); err != nil || sandbox.ObservedStatus != ObservedStopped {
		t.Fatalf("stop was not recorded: %+v, %v", sandbox, err)
	}
	unchanged("stopping a sandbox")
}

// legacyService returns a service whose channel was published before deployments had IDs, as migration
// 00006_deployment_environments records it.
func legacyService(t *testing.T) (*Service, *fakeRuntimes, State) {
	t.Helper()
	service, _, store, _ := newService(timerChannel(256))
	state, err := service.Publish(context.Background(), "c1", EnvironmentProduction)
	if err != nil {
		t.Fatal(err)
	}
	state, err = store.AssignWorker(context.Background(), state.ID, "channel-c1")
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeRuntimes{workers: map[string]runtimes.Worker{"channel-c1": {}}}
	service.Runtimes = fake
	return service, fake, state
}

func TestLegacyWorkerKeepsReportingUntilItIsReplaced(t *testing.T) {
	ctx := context.Background()
	service, fake, state := legacyService(t)
	version := state.DesiredVersion()

	state, err := observe(t, service, "", version, ObservedApplied)
	if err != nil || !state.Converged() {
		t.Fatalf("the legacy worker's report was not recorded: %+v, %v", state, err)
	}
	if _, err := service.Publish(ctx, "c1", EnvironmentSandbox); err != nil {
		t.Fatal(err)
	}
	if _, ok := fake.workers["channel-c1"]; !ok {
		t.Fatal("starting a sandbox removed the legacy production worker")
	}

	// Publishing the same version replaces the worker, removing the old one first.
	fake.calls = nil
	state, err = service.Publish(ctx, "c1", EnvironmentProduction)
	if err != nil || state.Worker != productionWorker {
		t.Fatalf("unexpected state %+v, %v", state, err)
	}
	if want := []string{"remove channel-c1", "deploy " + productionWorker}; !slices.Equal(fake.calls, want) {
		t.Fatalf("got calls %v, want %v", fake.calls, want)
	}
	if _, err := observe(t, service, state.ID, version, ObservedApplied); err != nil {
		t.Fatal(err)
	}
	// The old worker finishes draining after the new one started.
	state, err = observe(t, service, "", version, ObservedStopped)
	if err != nil || !state.Converged() {
		t.Fatalf("the replaced worker's report changed production: %+v, %v", state, err)
	}

	fake.calls = nil
	if _, err := service.Publish(ctx, "c1", EnvironmentProduction); err != nil {
		t.Fatal(err)
	}
	if want := []string{"deploy " + productionWorker}; !slices.Equal(fake.calls, want) {
		t.Fatalf("got calls %v, want %v", fake.calls, want)
	}
}

func TestFailedLegacyReplacementIsRetried(t *testing.T) {
	ctx := context.Background()
	service, fake, _ := legacyService(t)
	fake.removeErr = errors.New("unavailable")
	state, err := service.Publish(ctx, "c1", EnvironmentProduction)
	var deployErr *DeployError
	if !errors.As(err, &deployErr) || state.Worker != "channel-c1" {
		t.Fatalf("unexpected state %+v, %v", state, err)
	}
	fake.removeErr = nil
	if state, err = service.Publish(ctx, "c1", EnvironmentProduction); err != nil || state.Worker != productionWorker || len(fake.workers) != 1 {
		t.Fatalf("unexpected state %+v with workers %v, %v", state, fake.workers, err)
	}
}

func TestUnpublishRemovesLegacyWorker(t *testing.T) {
	service, fake, state := legacyService(t)
	if _, err := service.Unpublish(context.Background(), "c1", EnvironmentProduction); err != nil || len(fake.workers) != 0 {
		t.Fatalf("workers %v remain, %v", fake.workers, err)
	}
	state, err := observe(t, service, "", state.DesiredVersion(), ObservedStopped)
	if err != nil || state.ObservedStatus != ObservedStopped {
		t.Fatalf("stop was not recorded: %+v, %v", state, err)
	}
}

func TestObservationOfAnotherChannelsDeploymentIsRejected(t *testing.T) {
	service, _, _, source := newService(timerChannel(256))
	source["c2"] = timerChannel(256)
	other, err := service.Publish(context.Background(), "c2", EnvironmentProduction)
	if err != nil {
		t.Fatal(err)
	}
	var invalid *InvalidObservationError
	if _, err := observe(t, service, other.ID, other.DesiredVersion(), ObservedApplied); !errors.As(err, &invalid) {
		t.Fatalf("expected the report to be rejected, got %v", err)
	}
	if _, err := observe(t, service, "missing", other.DesiredVersion(), ObservedApplied); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestDeleteDeploymentsRemovesEveryEnvironment(t *testing.T) {
	ctx := context.Background()
	service, files, store, _ := newService(timerChannel(256))
	fake := &fakeRuntimes{workers: map[string]runtimes.Worker{}}
	service.Runtimes = fake
	for _, environment := range []string{EnvironmentProduction, EnvironmentSandbox} {
		if _, err := service.Publish(ctx, "c1", environment); err != nil {
			t.Fatal(err)
		}
	}

	fake.removeErr = errors.New("unavailable")
	if err := service.DeleteDeployments(ctx, "c1"); err == nil || len(store.states) != 2 {
		t.Fatalf("a failed removal must keep the state for a retry: %v, %v", err, store.states)
	}
	fake.removeErr = nil
	if err := service.DeleteDeployments(ctx, "c1"); err != nil {
		t.Fatal(err)
	}
	if _, routed := files.Objects[routing.EntryKey("c1")]; routed || len(fake.workers) != 0 || len(store.states) != 0 {
		t.Fatalf("deployments remain: routed %v, workers %v, states %v", routed, fake.workers, store.states)
	}
	if err := service.DeleteDeployments(ctx, "c1"); err != nil {
		t.Fatalf("deleting a channel without deployments failed: %v", err)
	}
}

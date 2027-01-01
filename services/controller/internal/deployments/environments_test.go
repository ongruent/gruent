package deployments

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ongruent/gruent/libs/engine/routing"
	"github.com/ongruent/gruent/libs/engine/workers"
	"github.com/ongruent/gruent/services/controller/internal/runtimes"
)

// fakeRuntimes records the workers that exist.
type fakeRuntimes struct {
	workers   map[string]runtimes.Worker
	deployErr error
	removeErr error
	// statuses by worker name. Without one, a deployed worker runs and any other is gone.
	statuses  map[string]runtimes.WorkerStatus
	statusErr error
	// onDeploy, if set, runs while a worker is being deployed.
	onDeploy func()
}

func (f *fakeRuntimes) Deploy(_ context.Context, worker runtimes.Worker) error {
	if f.deployErr != nil {
		return f.deployErr
	}
	if f.onDeploy != nil {
		f.onDeploy()
	}
	f.workers[worker.Name] = worker
	return nil
}

func (f *fakeRuntimes) Remove(_ context.Context, name string) error {
	if f.removeErr != nil {
		return f.removeErr
	}
	delete(f.workers, name)
	return nil
}

func (f *fakeRuntimes) SandboxStatus(_ context.Context, name string) (runtimes.WorkerStatus, error) {
	if f.statusErr != nil {
		return runtimes.WorkerStatus{}, f.statusErr
	}
	if status, ok := f.statuses[name]; ok {
		return status, nil
	}
	if _, ok := f.workers[name]; !ok {
		return runtimes.WorkerStatus{Stopped: "gone"}, nil
	}
	return runtimes.WorkerStatus{}, nil
}

const (
	productionWorker = "deployment-c1-production"
	sandboxWorker    = "sandbox-s1" // of the first session
)

// startSandbox starts a sandbox and returns the state of its deployment.
func startSandbox(t *testing.T, service *Service, channelID string) State {
	t.Helper()
	if service.Runtimes == nil {
		service.Runtimes = &fakeRuntimes{workers: map[string]runtimes.Worker{}}
	}
	session, err := service.StartSandbox(context.Background(), channelID)
	if err != nil || session.Status != SessionStarting {
		t.Fatalf("the sandbox did not start: %+v, %v", session, err)
	}
	state, err := service.Status(context.Background(), channelID, EnvironmentSandbox)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

// observe handles a report of the deployment's worker. For a sandbox, that is the latest session's worker.
func observe(t *testing.T, service *Service, deploymentID, version, status string) (State, error) {
	t.Helper()
	sessionID := ""
	if session, err := service.Sandbox(context.Background(), "c1"); err == nil && session.DeploymentID == deploymentID {
		sessionID = session.ID
	}
	return observeSession(t, service, deploymentID, sessionID, version, status, "")
}

func observeSession(t *testing.T, service *Service, deploymentID, sessionID, version, status, message string) (State, error) {
	t.Helper()
	data, err := json.Marshal(workers.Observation{
		Kind: workers.KindObservation, DeploymentID: deploymentID, SessionID: sessionID, ChannelID: "c1", PlanVersion: version, Status: status, Message: message,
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
	sandbox := startSandbox(t, service, "c1")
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
	if err := service.ReconcileSessions(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := fake.workers[sandboxWorker]; ok {
		t.Fatal("the failed sandbox kept its worker")
	}
	unchanged("removing a sandbox")

	source["c1"] = timerChannel(1)
	if _, err := service.StartSandbox(ctx, "c1"); err == nil {
		t.Fatal("expected a compile failure")
	}
	unchanged("a sandbox that does not compile")

	source["c1"] = timerChannel(512)
	fake.deployErr = errors.New("no capacity")
	if session, err := service.StartSandbox(ctx, "c1"); err != nil || session.Status != SessionFailed {
		t.Fatalf("expected a failed session, got %+v, %v", session, err)
	}
	fake.deployErr = nil
	unchanged("a sandbox that does not deploy")

	startSandbox(t, service, "c1")
	if _, err := service.StopSandbox(ctx, "c1"); err != nil {
		t.Fatal(err)
	}
	unchanged("stopping a sandbox")
	if len(fake.workers) != 1 {
		t.Fatalf("stopping the sandbox kept its worker: %v", fake.workers)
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
	if _, err := observe(t, service, "", other.DesiredVersion(), ObservedApplied); !errors.As(err, &invalid) {
		t.Fatalf("expected a report without a deployment to be rejected, got %v", err)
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
	if _, err := service.Publish(ctx, "c1", EnvironmentProduction); err != nil {
		t.Fatal(err)
	}
	startSandbox(t, service, "c1")

	fake.removeErr = errors.New("unavailable")
	if err := service.DeleteDeployments(ctx, "c1"); err == nil || len(store.states) != 2 {
		t.Fatalf("a failed removal must keep the state for a retry: %v, %v", err, store.states)
	}
	fake.removeErr = nil
	if err := service.DeleteDeployments(ctx, "c1"); err != nil {
		t.Fatal(err)
	}
	routed := false
	for key := range files.Objects {
		routed = routed || strings.HasPrefix(key, "routing/")
	}
	if routed || len(fake.workers) != 0 || len(store.states) != 0 {
		t.Fatalf("deployments remain: routed %v, workers %v, states %v", routed, fake.workers, store.states)
	}
	if err := service.DeleteDeployments(ctx, "c1"); err != nil {
		t.Fatalf("deleting a channel without deployments failed: %v", err)
	}
}

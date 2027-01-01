package deployments

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ongruent/gruent/services/controller/internal/artifacts"
	"github.com/ongruent/gruent/services/controller/internal/compiler"
	"github.com/ongruent/gruent/services/controller/internal/plan"
	"github.com/ongruent/gruent/services/controller/internal/runtimes"
)

type memorySession struct {
	Session
	policy        SessionPolicy
	startDeadline time.Time
	lockedUntil   time.Time
}

func (m *memoryStore) find(id string) *memorySession {
	index := slices.IndexFunc(m.sessions, func(s *memorySession) bool { return s.ID == id })
	if index < 0 {
		return &memorySession{} // matches no condition
	}
	return m.sessions[index]
}

func (m *memoryStore) CreateSession(ctx context.Context, n NewSession) (Session, error) {
	for _, session := range m.sessions {
		if session.ChannelID == n.Sandbox.ChannelID && !session.CleanedUp {
			return Session{}, ErrSandboxActive
		}
	}
	for _, reference := range n.Production.Artifacts {
		m.artifacts[n.Production.ChannelID+reference.Kind+reference.Version] = true
	}
	state, err := m.RecordPrepared(ctx, n.Sandbox)
	if err != nil {
		return Session{}, err
	}
	state.ObservedStatus, state.ObservedVersion, state.ObservedMessage = ObservedUnknown, "", ""
	m.states[state.ID] = state
	session := &memorySession{
		Session: Session{
			ID: fmt.Sprintf("s%d", len(m.sessions)+1), DeploymentID: n.DeploymentID, ChannelID: n.Sandbox.ChannelID, ChannelVersion: n.ChannelVersion,
			PlanVersion: n.Sandbox.artifact(plan.ArtifactPlan).Version, Production: productionArtifacts(n.Production),
			Status: SessionStarting, StartedAt: m.now,
		},
		policy: n.Policy, startDeadline: m.now.Add(n.Policy.StartTimeout), lockedUntil: m.now.Add(n.Lock),
	}
	m.sessions = append(m.sessions, session)
	return session.Session, nil
}

func (m *memoryStore) GetSession(_ context.Context, id string) (Session, error) {
	if session := m.find(id); session.ID != "" {
		return session.Session, nil
	}
	return Session{}, ErrNotFound
}

func (m *memoryStore) LatestSession(_ context.Context, channelID string) (Session, error) {
	for _, session := range slices.Backward(m.sessions) {
		if session.ChannelID == channelID {
			return session.Session, nil
		}
	}
	return Session{}, ErrNotFound
}

func (m *memoryStore) ListOpenSessions(context.Context) ([]OpenSession, error) {
	var open []OpenSession
	for _, session := range m.sessions {
		if !session.CleanedUp {
			open = append(open, OpenSession{
				Session:       session.Session,
				Expired:       session.ExpiresAt != nil && !session.ExpiresAt.After(m.now),
				StartTimedOut: !session.startDeadline.After(m.now),
				Locked:        session.lockedUntil.After(m.now),
			})
		}
	}
	return open, nil
}

func (m *memoryStore) SetSessionRunning(_ context.Context, id string) error {
	if session := m.find(id); session.Status == SessionStarting {
		now := m.now
		session.Status, session.ReadyAt = SessionRunning, &now
		if session.policy.Duration > 0 {
			expires := now.Add(session.policy.Duration)
			session.ExpiresAt = &expires
		}
	}
	return nil
}

func (m *memoryStore) FinishSession(ctx context.Context, id string, outcome Outcome, from ...string) (bool, error) {
	session := m.find(id)
	if !slices.Contains(from, session.Status) {
		return false, nil
	}
	now := m.now
	session.Status, session.EndReason, session.FailureReason, session.EndedAt = outcome.Status, outcome.EndReason, outcome.FailureReason, &now
	_, err := m.SetUnpublished(ctx, session.ChannelID, EnvironmentSandbox)
	return true, err
}

func (m *memoryStore) LockSession(_ context.Context, id string, lock time.Duration) (bool, error) {
	session := m.find(id)
	if session.EndedAt == nil || session.CleanedUp || session.lockedUntil.After(m.now) {
		return false, nil
	}
	session.lockedUntil = m.now.Add(lock)
	return true, nil
}

func (m *memoryStore) UnlockSession(_ context.Context, id string) error {
	m.find(id).lockedUntil = m.now
	return nil
}

func (m *memoryStore) SetSessionCleanedUp(_ context.Context, id string) error {
	session := m.find(id)
	session.CleanedUp, session.lockedUntil = true, m.now
	return nil
}

type sandboxTest struct {
	*testing.T
	service *Service
	files   *artifacts.MemoryStore
	store   *memoryStore
	source  channels
	cluster *fakeRuntimes
}

func newSandboxTest(t *testing.T) *sandboxTest {
	service, files, store, source := newService(timerChannel(256))
	cluster := &fakeRuntimes{workers: map[string]runtimes.Worker{}, statuses: map[string]runtimes.WorkerStatus{}}
	service.Runtimes = cluster
	return &sandboxTest{t, service, files, store, source, cluster}
}

func (t *sandboxTest) latest() Session {
	t.Helper()
	session, err := t.service.Sandbox(context.Background(), "c1")
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func (t *sandboxTest) reconcile() Session {
	t.Helper()
	if err := t.service.ReconcileSessions(context.Background()); err != nil {
		t.Fatal(err)
	}
	return t.latest()
}

// run starts a sandbox whose worker reports that it is ready.
func (t *sandboxTest) run() Session {
	t.Helper()
	state := startSandbox(t.T, t.service, "c1")
	if _, err := observe(t.T, t.service, state.ID, state.DesiredVersion(), ObservedApplied); err != nil {
		t.Fatal(err)
	}
	return t.latest()
}

func (t *sandboxTest) routed() bool {
	state, err := t.service.Status(context.Background(), "c1", EnvironmentSandbox)
	if err != nil {
		t.Fatal(err)
	}
	_, ok := t.files.Objects[state.Target().EntryKey()]
	return ok
}

// finished checks how the session finished, and that only its worker and route are gone.
func (t *sandboxTest) finished(session Session, status, reason string) {
	t.Helper()
	if session.Status != status || session.EndReason+session.FailureReason != reason || session.EndedAt == nil {
		t.Fatalf("got session %+v, want %s (%s)", session, status, reason)
	}
	if !session.CleanedUp || t.routed() || len(t.cluster.workers) != 0 {
		t.Fatalf("the sandbox was not removed: %+v, routed %v, workers %v", session, t.routed(), t.cluster.workers)
	}
	for kind, version := range map[string]string{
		plan.ArtifactPlan: session.Production.Plan, plan.ArtifactDependencyBundle: session.Production.DependencyBundle, plan.ArtifactRouting: session.Production.Routing,
	} {
		if exists, _ := t.store.ArtifactExists(context.Background(), "c1", kind, version); !exists {
			t.Fatalf("the production %s is not stored", kind)
		}
	}
	stored := 0
	for key := range t.files.Objects {
		if strings.Contains(key, strings.TrimPrefix(session.PlanVersion, "sha256:")) || strings.Contains(key, strings.TrimPrefix(session.Production.Plan, "sha256:")) {
			stored++
		}
	}
	if stored != 4 { // two plans and their signatures
		t.Fatalf("got %d stored plan objects, want 4", stored)
	}
}

func TestSessionExpiresAfterItsDuration(t0 *testing.T) {
	t := newSandboxTest(t0)
	state := startSandbox(t.T, t.service, "c1")
	session := t.latest()
	if session.ChannelVersion != 3 || session.PlanVersion != state.DesiredVersion() || session.ExpiresAt != nil || !t.routed() || t.cluster.workers[sandboxWorker].SessionID != "s1" {
		t.Fatalf("unexpected session %+v", session)
	}

	// The countdown starts when the worker is ready, not when the session starts.
	t.store.now = t.store.now.Add(4 * time.Minute)
	for range 2 { // workers repeat their report
		if _, err := observe(t.T, t.service, state.ID, state.DesiredVersion(), ObservedApplied); err != nil {
			t.Fatal(err)
		}
		session = t.latest()
		if session.Status != SessionRunning || session.ExpiresAt.Sub(session.StartedAt) != 14*time.Minute {
			t.Fatalf("unexpected session %+v", session)
		}
		t.store.now = t.store.now.Add(time.Minute)
	}
	t.store.now = session.ExpiresAt.Add(-time.Second)
	if session = t.reconcile(); session.Status != SessionRunning || len(t.cluster.workers) != 1 {
		t.Fatalf("the session ended early: %+v", session)
	}
	t.store.now = t.store.now.Add(time.Second)
	t.finished(t.reconcile(), SessionEnded, EndReasonExpired)
}

func TestSessionWithoutATimeLimitDoesNotExpire(t0 *testing.T) {
	t := newSandboxTest(t0)
	t.service.SessionPolicy.Duration = 0
	if session := t.run(); session.ExpiresAt != nil {
		t.Fatalf("unexpected session %+v", session)
	}
	t.store.now = t.store.now.Add(1000 * time.Hour)
	if session := t.reconcile(); session.Status != SessionRunning {
		t.Fatalf("unexpected session %+v", session)
	}
}

func TestStopSandboxEndsTheSessionEarly(t0 *testing.T) {
	t := newSandboxTest(t0)
	ctx := context.Background()
	if _, err := t.service.StopSandbox(ctx, "c1"); !errors.Is(err, ErrSandboxNotRunning) {
		t.Fatalf("expected ErrSandboxNotRunning, got %v", err)
	}
	t.run()
	if _, err := t.service.StopSandbox(ctx, "c1"); err != nil {
		t.Fatal(err)
	}
	stopped := t.latest()
	t.finished(stopped, SessionEnded, EndReasonStopped)
	t.store.now = t.store.now.Add(time.Hour)
	if again, err := t.service.StopSandbox(ctx, "c1"); err != nil || again != stopped {
		t.Fatalf("stopping again changed the session: %+v, %v", again, err)
	}
}

func TestSessionFailsWithTheReason(t0 *testing.T) {
	report := func(status, message string) func(*sandboxTest, State) {
		return func(t *sandboxTest, state State) {
			if _, err := observeSession(t.T, t.service, state.ID, "s1", state.DesiredVersion(), status, message); err != nil {
				t.Fatal(err)
			}
		}
	}
	cases := map[string]struct {
		event func(*sandboxTest, State)
		want  string
	}{
		"worker reports a failure": {report(ObservedFailed, "could not load the plan"), "could not load the plan"},
		"worker stops":             {report(ObservedStopped, ""), "the sandbox's worker stopped unexpectedly"},
		"worker exits": {func(t *sandboxTest, _ State) {
			t.cluster.statuses[sandboxWorker] = runtimes.WorkerStatus{Stopped: "ran out of memory"}
		}, "ran out of memory"},
		"worker does not get ready": {func(t *sandboxTest, _ State) {
			t.cluster.statuses[sandboxWorker] = runtimes.WorkerStatus{Waiting: "ImagePullBackOff"}
			t.store.now = t.store.now.Add(5 * time.Minute)
		}, "the sandbox's worker took too long to start (ImagePullBackOff)"},
	}
	for name, tc := range cases {
		t0.Run(name, func(t0 *testing.T) {
			t := newSandboxTest(t0)
			tc.event(t, startSandbox(t.T, t.service, "c1"))
			t.finished(t.reconcile(), SessionFailed, tc.want)
			// It is not retried, but the user can start another.
			if t.reconcile(); len(t.cluster.workers) != 0 {
				t.Fatal("the sandbox was restarted")
			}
			if session := t.run(); session.ID != "s2" || session.Status != SessionRunning {
				t.Fatalf("unexpected session %+v", session)
			}
		})
	}
}

func TestSandboxThatCannotBeDeployedFails(t0 *testing.T) {
	t := newSandboxTest(t0)
	t.cluster.deployErr = errors.New("secret detail of the cluster")
	session, err := t.service.StartSandbox(context.Background(), "c1")
	if err != nil || session.Status != SessionFailed {
		t.Fatalf("unexpected session %+v, %v", session, err)
	}
	t.finished(t.latest(), SessionFailed, "the sandbox's worker could not be deployed")
}

func TestSandboxThatDoesNotCompileHasNoSession(t0 *testing.T) {
	t := newSandboxTest(t0)
	t.source["c1"] = timerChannel(1)
	_, err := t.service.StartSandbox(context.Background(), "c1")
	var compileErr *compiler.Error
	if !errors.As(err, &compileErr) || len(t.store.sessions) != 0 {
		t.Fatalf("expected a compile error and no session, got %v, %v", err, t.store.sessions)
	}
	if _, err := t.service.Status(context.Background(), "c1", EnvironmentProduction); !errors.Is(err, ErrNotFound) {
		t.Fatalf("the failure was recorded for production: %v", err)
	}
}

func TestChannelHasOneSessionAtATime(t0 *testing.T) {
	t := newSandboxTest(t0)
	ctx := context.Background()
	first := t.run()
	before := t.store.states["c1-sandbox"]
	t.source["c1"] = timerChannel(512)
	if _, err := t.service.StartSandbox(ctx, "c1"); !errors.Is(err, ErrSandboxActive) {
		t.Fatalf("expected ErrSandboxActive, got %v", err)
	}
	if t.latest() != first || t.store.states["c1-sandbox"] != before {
		t.Fatal("the rejected start changed the running sandbox")
	}
}

// The new session's route has the same name as the old one's, so it can't exist before the old one is gone.
func TestFailedCleanupIsRetriedBeforeTheNextSession(t0 *testing.T) {
	t := newSandboxTest(t0)
	ctx := context.Background()
	t.run()
	t.cluster.removeErr = errors.New("unavailable")
	if session, err := t.service.StopSandbox(ctx, "c1"); err != nil || session.Status != SessionEnded {
		t.Fatalf("a failed cleanup changed the outcome: %+v, %v", session, err)
	}
	if err := t.service.ReconcileSessions(ctx); err == nil || t.latest().CleanedUp {
		t.Fatalf("the failed cleanup was not reported: %v", err)
	}
	if _, err := t.service.StartSandbox(ctx, "c1"); err == nil || len(t.store.sessions) != 1 {
		t.Fatalf("a session started before the last was removed: %v", err)
	}
	t.cluster.removeErr = nil
	t.finished(t.reconcile(), SessionEnded, EndReasonStopped)
	if session := t.run(); session.ID != "s2" || !t.routed() {
		t.Fatalf("unexpected session %+v", session)
	}
}

func TestReportsOfAnEarlierSessionAreIgnored(t0 *testing.T) {
	t := newSandboxTest(t0)
	first := t.run()
	if _, err := t.service.StopSandbox(context.Background(), "c1"); err != nil {
		t.Fatal(err)
	}
	second := t.run()
	if second.PlanVersion != first.PlanVersion {
		t.Fatal("the test needs two sessions of the same plan")
	}
	// The first worker reports this when it is done draining.
	if _, err := observeSession(t.T, t.service, first.DeploymentID, first.ID, first.PlanVersion, ObservedStopped, ""); err != nil {
		t.Fatal(err)
	}
	if session := t.reconcile(); session != second || !t.store.states["c1-sandbox"].Converged() {
		t.Fatalf("an earlier worker changed the session: %+v", session)
	}
}

func TestSandboxStoppedWhileItIsDeployedIsRemoved(t0 *testing.T) {
	t := newSandboxTest(t0)
	t.cluster.onDeploy = func() {
		if session, err := t.service.StopSandbox(context.Background(), "c1"); err != nil || session.Status != SessionEnded || session.CleanedUp {
			t.Fatalf("unexpected session %+v, %v", session, err)
		}
		// Another controller must not remove the worker before it is deployed.
		if session := t.reconcile(); session.CleanedUp {
			t.Fatal("the session was cleaned up while it was being deployed")
		}
	}
	if session, err := t.service.StartSandbox(context.Background(), "c1"); err != nil || session.Status != SessionEnded {
		t.Fatalf("unexpected session %+v, %v", session, err)
	}
	t.finished(t.latest(), SessionEnded, EndReasonStopped)
}

// A controller that stops halfway leaves the session locked.
func TestInterruptedStartFailsOnceItsLockPasses(t0 *testing.T) {
	t := newSandboxTest(t0)
	startSandbox(t.T, t.service, "c1")
	t.store.sessions[0].lockedUntil = t.store.now.Add(sessionLock)
	delete(t.cluster.workers, sandboxWorker)
	if session := t.reconcile(); session.Status != SessionStarting {
		t.Fatalf("a session that is being deployed failed: %+v", session)
	}
	t.store.now = t.store.now.Add(sessionLock)
	t.finished(t.reconcile(), SessionFailed, "gone")
}

func TestSessionsExpireWhileTheClusterIsUnavailable(t0 *testing.T) {
	t := newSandboxTest(t0)
	t.run()
	t.cluster.statusErr = errors.New("unavailable")
	if err := t.service.ReconcileSessions(context.Background()); err == nil || t.latest().Status != SessionRunning {
		t.Fatalf("an unavailable cluster must not fail the session: %+v, %v", t.latest(), err)
	}
	t.store.now = t.store.now.Add(10 * time.Minute)
	t.finished(t.reconcile(), SessionEnded, EndReasonExpired)
}

func TestSandboxesOnlyRunInSessions(t0 *testing.T) {
	t := newSandboxTest(t0)
	if _, err := t.service.Publish(context.Background(), "c1", EnvironmentSandbox); !errors.Is(err, ErrSandboxSession) {
		t.Fatalf("expected ErrSandboxSession, got %v", err)
	}
	if _, err := t.service.Unpublish(context.Background(), "c1", EnvironmentSandbox); !errors.Is(err, ErrSandboxSession) {
		t.Fatalf("expected ErrSandboxSession, got %v", err)
	}
}

func TestSessionPolicyBounds(t *testing.T) {
	for policy, valid := range map[SessionPolicy]bool{
		DefaultSessionPolicy():                                    true,
		{Duration: 0, StartTimeout: time.Minute}:                  true,
		{Duration: -time.Second, StartTimeout: time.Minute}:       false,
		{Duration: 8 * 24 * time.Hour, StartTimeout: time.Minute}: false,
		{Duration: time.Minute}:                                   false,
	} {
		if err := policy.Validate(); (err == nil) != valid {
			t.Errorf("%+v: got %v", policy, err)
		}
	}
}

type countingResolver struct {
	noDependencies
	calls int
}

func (r *countingResolver) Model(_ context.Context, _, id string) (compiler.ModelRecord, error) {
	r.calls++
	return compiler.ModelRecord{ID: id, Name: fmt.Sprint(r.calls)}, nil
}

func TestSnapshotResolverUsesOneRevision(t *testing.T) {
	source := &countingResolver{}
	resolver := &snapshotResolver{resolver: source}
	for range 2 {
		if model, err := resolver.Model(context.Background(), "s1", "m1"); err != nil || model.Name != "1" {
			t.Fatalf("got %+v, %v", model, err)
		}
	}
	if model, err := resolver.Model(context.Background(), "s2", "m1"); err != nil || model.Name != "2" {
		t.Fatalf("another space got %+v, %v", model, err)
	}
}

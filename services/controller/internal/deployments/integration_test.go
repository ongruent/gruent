package deployments

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	sqlcdb "github.com/ongruent/gruent/db/sqlc"
	"github.com/ongruent/gruent/libs/engine/workers"
	"github.com/ongruent/gruent/services/controller/internal/artifacts"
	"github.com/ongruent/gruent/services/controller/internal/runtimes"
)

// TestIntegration publishes a channel against a migrated Postgres database. It runs only when
// CONTROLLER_TEST_DATABASE_URL is set, e.g. to the local platform's postgres container. Artifacts are
// uploaded to an S3-compatible store if CONTROLLER_TEST_S3_ENDPOINT is set (e.g. the local minio
// container, with CONTROLLER_TEST_S3_ACCESS_KEY_ID and CONTROLLER_TEST_S3_SECRET_ACCESS_KEY), and kept
// in memory otherwise.
func TestIntegration(t *testing.T) {
	databaseURL := os.Getenv("CONTROLLER_TEST_DATABASE_URL")
	s3Endpoint := os.Getenv("CONTROLLER_TEST_S3_ENDPOINT")
	if databaseURL == "" {
		t.Skip("CONTROLLER_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	queries := sqlcdb.New(pool)

	suffix := randomSuffix()
	if _, err := queries.CreateOrganization(ctx, "o_"+suffix, "Org", "test", "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := queries.CreateSpace(ctx, "s_"+suffix, "o_"+suffix, "Space", "test", "test"); err != nil {
		t.Fatal(err)
	}
	channelID := "c_" + suffix
	if _, err := queries.CreateChannel(ctx, sqlcdb.CreateChannelParams{
		ID: channelID, Name: "Channel", SpaceID: "s_" + suffix, Config: timerChannel(256), CreatedBy: "test", UpdatedBy: "test",
	}); err != nil {
		t.Fatal(err)
	}

	var store artifacts.Store = artifacts.NewMemoryStore()
	if s3Endpoint != "" {
		store, err = artifacts.NewS3Store(ctx, artifacts.S3Config{
			Endpoint:        s3Endpoint,
			AccessKeyID:     os.Getenv("CONTROLLER_TEST_S3_ACCESS_KEY_ID"),
			SecretAccessKey: os.Getenv("CONTROLLER_TEST_S3_SECRET_ACCESS_KEY"),
			Bucket:          "controller-integration-test",
			Region:          "us-east-1",
		})
		if err != nil {
			t.Fatal(err)
		}
	}

	channels := &PostgresChannels{Queries: queries}
	database := &PostgresStore{Pool: pool}
	service := &Service{Channels: channels, Resolver: channels, Artifacts: store, Signer: testSigner(), Store: database, Sessions: database, SessionPolicy: DefaultSessionPolicy()}

	state, err := service.Publish(ctx, channelID, EnvironmentProduction)
	if err != nil {
		t.Fatal(err)
	}
	if state.Plan == nil || state.DependencyBundle == nil || state.MemoryReservationMiB != 256 || state.ObservedStatus != ObservedUnknown {
		t.Fatalf("unexpected state: %+v", state)
	}
	if exists, err := store.Exists(ctx, state.Plan.StorageKey); err != nil || !exists {
		t.Fatalf("plan was not uploaded: %v", err)
	}

	if _, err := queries.UpdateChannelConfig(ctx, channelID, timerChannel(1), "test"); err != nil {
		t.Fatal(err)
	}
	failed, err := service.Publish(ctx, channelID, EnvironmentProduction)
	if err == nil || failed.PreparationStatus != PreparationFailed || failed.DesiredVersion() != state.DesiredVersion() {
		t.Fatalf("expected a recorded compile failure that keeps the desired version, got %+v (%v)", failed, err)
	}

	observed, err := service.RecordObserved(ctx, Observation{DeploymentID: state.ID, Status: ObservedApplied, Version: state.DesiredVersion()})
	if err != nil {
		t.Fatal(err)
	}
	if observed.ObservedVersion != state.DesiredVersion() || observed.ObservedAt == nil {
		t.Fatalf("observation was not recorded: %+v", observed)
	}

	// A sandbox is a separate row with a separate worker.
	if _, err := queries.UpdateChannelConfig(ctx, channelID, timerChannel(512), "test"); err != nil {
		t.Fatal(err)
	}
	fake := &fakeRuntimes{workers: map[string]runtimes.Worker{}}
	service.Runtimes = fake
	cpuMillis := 500
	service.SandboxLimits.CPUMillis = &cpuMillis
	if _, err := service.StartSandbox(ctx, channelID); !errors.Is(err, ErrNoVersion) {
		t.Fatalf("expected ErrNoVersion, got %v", err)
	}
	if _, err := queries.CreateChannelVersion(ctx, sqlcdb.CreateChannelVersionParams{ChannelID: channelID, Digest: "d", StorageKey: "k", CreatedAt: time.Now(), CreatedBy: "test"}); err != nil {
		t.Fatal(err)
	}
	sandbox := startSandbox(t, service, channelID)
	if sandbox.ID == state.ID || sandbox.Environment != EnvironmentSandbox || !strings.HasPrefix(sandbox.Worker, "sandbox-") || sandbox.CPUMillis != 500 {
		t.Fatalf("unexpected sandbox: %+v", sandbox)
	}
	// The database keeps deployments off workers of another environment.
	var constraint *pgconn.PgError
	if _, err := service.Store.AssignWorker(ctx, state.ID, sandbox.Worker); !errors.As(err, &constraint) || constraint.Code != "23503" {
		t.Fatalf("expected a foreign key violation, got %v", err)
	}
	testSessions(t, service, channelID, fake)
	if sandbox, err = service.Status(ctx, channelID, EnvironmentSandbox); err != nil {
		t.Fatal(err)
	}
	if production, err := service.Status(ctx, channelID, EnvironmentProduction); err != nil || !reflect.DeepEqual(production, observed) {
		t.Fatalf("the sandbox changed production: %+v, want %+v (%v)", production, observed, err)
	}

	republished, err := service.Publish(ctx, channelID, EnvironmentProduction)
	if err != nil || republished.ID != state.ID || republished.Worker != runtimes.WorkerName(state.ID) {
		t.Fatalf("unexpected production deployment: %+v (%v)", republished, err)
	}
	workerCount := func() (count int) {
		names := []string{republished.Worker, sandbox.Worker}
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM app.runtime_workers WHERE name = ANY($1)", names).Scan(&count); err != nil {
			t.Fatal(err)
		}
		return count
	}
	if count := workerCount(); count != 2 {
		t.Fatalf("got %d recorded workers, want 2", count)
	}

	unpublished, err := service.Unpublish(ctx, channelID, EnvironmentProduction)
	if err != nil || unpublished.DesiredState != DesiredUnpublished {
		t.Fatalf("unexpected unpublish result: %+v (%v)", unpublished, err)
	}

	if err := service.DeleteDeployments(ctx, channelID); err != nil {
		t.Fatal(err)
	}
	if states, err := service.Store.List(ctx, channelID); err != nil || len(states) != 0 || workerCount() != 0 {
		t.Fatalf("deployments or workers remain: %+v (%v)", states, err)
	}
}

// testSessions runs the sessions of a channel whose first session is starting.
func testSessions(t *testing.T, service *Service, channelID string, cluster *fakeRuntimes) {
	ctx := context.Background()
	latest := func() Session {
		t.Helper()
		session, err := service.Sandbox(ctx, channelID)
		if err != nil {
			t.Fatal(err)
		}
		return session
	}
	reconcile := func() Session {
		t.Helper()
		if err := service.ReconcileSessions(ctx); err != nil {
			t.Fatal(err)
		}
		return latest()
	}
	report := func(session Session, status string) {
		t.Helper()
		data, _ := json.Marshal(workers.Observation{
			Kind: workers.KindObservation, DeploymentID: session.DeploymentID, SessionID: session.ID, ChannelID: channelID, PlanVersion: session.PlanVersion, Status: status,
		})
		if _, err := service.HandleObservation(ctx, data); err != nil {
			t.Fatal(err)
		}
	}

	first := latest()
	if first.ChannelVersion != 1 || first.Status != SessionStarting || first.ReadyAt != nil || first.Production.Plan == first.PlanVersion {
		t.Fatalf("unexpected session %+v", first)
	}
	if _, err := service.StartSandbox(ctx, channelID); !errors.Is(err, ErrSandboxActive) {
		t.Fatalf("expected ErrSandboxActive, got %v", err)
	}
	// The index stops a start that raced with another.
	if _, err := service.Sessions.CreateSession(ctx, NewSession{DeploymentID: first.DeploymentID, ChannelVersion: 1, Sandbox: Prepared{ChannelID: channelID}, Policy: DefaultSessionPolicy()}); !errors.Is(err, ErrSandboxActive) {
		t.Fatalf("expected ErrSandboxActive, got %v", err)
	}
	report(first, ObservedApplied)
	first = reconcile()
	if first.Status != SessionRunning || first.ReadyAt == nil || first.ExpiresAt.Sub(*first.ReadyAt) != 10*time.Minute {
		t.Fatalf("unexpected session %+v", first)
	}
	if first, err := service.StopSandbox(ctx, channelID); err != nil || first.EndReason != EndReasonStopped || !latest().CleanedUp {
		t.Fatalf("unexpected session %+v, %v", first, err)
	}

	service.SessionPolicy.Duration = time.Second
	startSandbox(t, service, channelID)
	second := latest()
	report(first, ObservedStopped)
	report(second, ObservedApplied)
	if second = reconcile(); second.Status != SessionRunning {
		t.Fatalf("unexpected session %+v", second)
	}
	time.Sleep(1100 * time.Millisecond)
	cluster.removeErr = errors.New("unavailable")
	if err := service.ReconcileSessions(ctx); err == nil || latest().EndReason != EndReasonExpired || latest().CleanedUp {
		t.Fatalf("unexpected session %+v, %v", latest(), err)
	}
	cluster.removeErr = nil
	if second = reconcile(); !second.CleanedUp || len(cluster.workers) != 0 {
		t.Fatalf("the cleanup was not retried: %+v, %v", second, cluster.workers)
	}

	service.SessionPolicy = SessionPolicy{StartTimeout: time.Second}
	startSandbox(t, service, channelID)
	time.Sleep(1100 * time.Millisecond)
	if third := reconcile(); third.Status != SessionFailed || third.FailureReason == "" || !third.CleanedUp {
		t.Fatalf("unexpected session %+v", third)
	}
	// Deleting the channel's deployments ends an active session.
	startSandbox(t, service, channelID)
	report(latest(), ObservedApplied)
	if fourth := latest(); fourth.Status != SessionRunning || fourth.ExpiresAt != nil {
		t.Fatalf("unexpected session without a time limit %+v", fourth)
	}
}

func randomSuffix() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

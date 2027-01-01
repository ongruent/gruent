package deployments

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	sqlcdb "github.com/ongruent/gruent/db/sqlc"
	"github.com/ongruent/gruent/services/controller/internal/plan"
)

// openSessionIndex allows a channel one session that isn't cleaned up.
const openSessionIndex = "idx_sandbox_sessions_open"

// CreateSession implements SessionStore.
func (s *PostgresStore) CreateSession(ctx context.Context, session NewSession) (Session, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Session{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	queries := sqlcdb.New(tx)

	production := productionArtifacts(session.Production)
	// First, so that a second session never changes the deployment of the first.
	row, err := queries.CreateSandboxSession(ctx, sqlcdb.CreateSandboxSessionParams{
		DeploymentID:                      session.DeploymentID,
		ChannelID:                         session.Sandbox.ChannelID,
		ChannelVersion:                    int32(session.ChannelVersion),
		PlanVersion:                       session.Sandbox.artifact(plan.ArtifactPlan).Version,
		ProductionPlanVersion:             production.Plan,
		ProductionDependencyBundleVersion: production.DependencyBundle,
		ProductionRoutingVersion:          production.Routing,
		DurationSeconds:                   positiveInt32Ptr(int(session.Policy.Duration.Seconds())),
		StartTimeoutSeconds:               int32(session.Policy.StartTimeout.Seconds()),
		LockSeconds:                       int32(session.Lock.Seconds()),
	})
	var constraint *pgconn.PgError
	if errors.As(err, &constraint) && constraint.ConstraintName == openSessionIndex {
		return Session{}, ErrSandboxActive
	}
	if err != nil {
		return Session{}, fmt.Errorf("create sandbox session: %w", err)
	}
	if err := recordArtifacts(ctx, queries, session.Production); err != nil {
		return Session{}, err
	}
	if _, err := recordPrepared(ctx, queries, session.Sandbox); err != nil {
		return Session{}, err
	}
	if _, err := queries.ResetChannelDeploymentObserved(ctx, session.DeploymentID); err != nil {
		return Session{}, err
	}
	return sessionFromRow(row), tx.Commit(ctx)
}

// GetSession implements SessionStore.
func (s *PostgresStore) GetSession(ctx context.Context, id string) (Session, error) {
	return sessionOrNotFound(sqlcdb.New(s.Pool).GetSandboxSession(ctx, id))
}

// LatestSession implements SessionStore.
func (s *PostgresStore) LatestSession(ctx context.Context, channelID string) (Session, error) {
	return sessionOrNotFound(sqlcdb.New(s.Pool).GetLatestSandboxSession(ctx, channelID))
}

// ListOpenSessions implements SessionStore.
func (s *PostgresStore) ListOpenSessions(ctx context.Context) ([]OpenSession, error) {
	rows, err := sqlcdb.New(s.Pool).ListOpenSandboxSessions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list open sandbox sessions: %w", err)
	}
	sessions := make([]OpenSession, len(rows))
	for i, row := range rows {
		sessions[i] = OpenSession{
			Session:       sessionFromRow(row.AppSandboxSession),
			Expired:       row.Expired,
			StartTimedOut: row.StartTimedOut,
			Locked:        row.Locked,
		}
	}
	return sessions, nil
}

// SetSessionRunning implements SessionStore.
func (s *PostgresStore) SetSessionRunning(ctx context.Context, id string) error {
	_, err := matched(sqlcdb.New(s.Pool).SetSandboxSessionRunning(ctx, id))
	return err
}

// FinishSession implements SessionStore.
func (s *PostgresStore) FinishSession(ctx context.Context, id string, outcome Outcome, from ...string) (bool, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	queries := sqlcdb.New(tx)

	row, err := queries.FinishSandboxSession(ctx, outcome.Status, stringPtr(outcome.EndReason), stringPtr(outcome.FailureReason), id, from)
	if finished, err := matched(row, err); err != nil || !finished {
		return false, err
	}
	if _, err := queries.SetChannelDeploymentUnpublished(ctx, row.ChannelID, EnvironmentSandbox); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// LockSession implements SessionStore.
func (s *PostgresStore) LockSession(ctx context.Context, id string, lock time.Duration) (bool, error) {
	return matched(sqlcdb.New(s.Pool).LockSandboxSessionForCleanup(ctx, int32(lock.Seconds()), id))
}

// UnlockSession implements SessionStore.
func (s *PostgresStore) UnlockSession(ctx context.Context, id string) error {
	return sqlcdb.New(s.Pool).UnlockSandboxSession(ctx, id)
}

// SetSessionCleanedUp implements SessionStore.
func (s *PostgresStore) SetSessionCleanedUp(ctx context.Context, id string) error {
	return sqlcdb.New(s.Pool).SetSandboxSessionCleanedUp(ctx, id)
}

// matched reports whether a conditional update changed the session.
func matched(_ sqlcdb.AppSandboxSession, err error) (bool, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func sessionOrNotFound(row sqlcdb.AppSandboxSession, err error) (Session, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, err
	}
	return sessionFromRow(row), nil
}

func sessionFromRow(row sqlcdb.AppSandboxSession) Session {
	return Session{
		ID:             row.ID,
		DeploymentID:   row.DeploymentID,
		ChannelID:      row.ChannelID,
		ChannelVersion: int(row.ChannelVersion),
		PlanVersion:    row.PlanVersion,
		Production: ProductionArtifacts{
			Plan:             row.ProductionPlanVersion,
			DependencyBundle: row.ProductionDependencyBundleVersion,
			Routing:          row.ProductionRoutingVersion,
		},
		Status:        row.Status,
		EndReason:     stringValue(row.EndReason),
		FailureReason: stringValue(row.FailureReason),
		StartedAt:     row.StartedAt,
		ReadyAt:       timeValue(row.ReadyAt),
		ExpiresAt:     timeValue(row.ExpiresAt),
		EndedAt:       timeValue(row.EndedAt),
		CleanedUp:     row.CleanedUpAt.Valid,
	}
}

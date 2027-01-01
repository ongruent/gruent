package deployments

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	sqlcdb "github.com/ongruent/gruent/db/sqlc"
	"github.com/ongruent/gruent/services/controller/internal/compiler"
	"github.com/ongruent/gruent/services/controller/internal/plan"
)

// PostgresStore stores deployment state in app.channel_deployments, app.runtime_workers and
// app.channel_artifacts.
type PostgresStore struct {
	Pool *pgxpool.Pool
}

// Reserve implements Store.
func (s *PostgresStore) Reserve(ctx context.Context, channelID, environment, spaceID string) (State, error) {
	queries := sqlcdb.New(s.Pool)
	row, err := queries.ReserveChannelDeployment(ctx, channelID, environment, spaceID)
	return stateOrNotFound(ctx, queries, row, err)
}

// RecordPrepared implements Store.
func (s *PostgresStore) RecordPrepared(ctx context.Context, prepared Prepared) (State, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return State{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	state, err := recordPrepared(ctx, sqlcdb.New(tx), prepared)
	if err != nil {
		return State{}, err
	}
	return state, tx.Commit(ctx)
}

// recordArtifacts records uploaded artifacts.
func recordArtifacts(ctx context.Context, queries *sqlcdb.Queries, prepared Prepared) error {
	for _, reference := range prepared.Artifacts {
		err := queries.UpsertChannelArtifact(ctx, sqlcdb.UpsertChannelArtifactParams{
			ChannelID:    prepared.ChannelID,
			Kind:         reference.Kind,
			Version:      reference.Version,
			StorageKey:   reference.Key,
			SignatureKey: reference.SignatureKey,
			SigningKeyID: reference.SigningKeyID,
			SizeBytes:    reference.SizeBytes,
		})
		if err != nil {
			return fmt.Errorf("record artifact %s: %w", reference.Key, err)
		}
	}
	return nil
}

// recordPrepared records the artifacts and makes the plan the desired version. It runs in a transaction.
func recordPrepared(ctx context.Context, queries *sqlcdb.Queries, prepared Prepared) (State, error) {
	if err := recordArtifacts(ctx, queries, prepared); err != nil {
		return State{}, err
	}
	planRef := prepared.artifact(plan.ArtifactPlan)
	bundle := prepared.artifact(plan.ArtifactDependencyBundle)
	routing := prepared.artifact(plan.ArtifactRouting)

	resources := prepared.Policies.Deployment.Resources
	concurrency := prepared.Policies.Runtime.Concurrency
	row, err := queries.RecordChannelDeploymentPrepared(ctx, sqlcdb.RecordChannelDeploymentPreparedParams{
		ChannelID:                  prepared.ChannelID,
		Environment:                prepared.Environment,
		SpaceID:                    prepared.SpaceID,
		DesiredVersion:             &planRef.Version,
		PlanStorageKey:             &planRef.Key,
		DependencyBundleVersion:    &bundle.Version,
		DependencyBundleStorageKey: &bundle.Key,
		RoutingVersion:             &routing.Version,
		RoutingStorageKey:          &routing.Key,
		MemoryMib:                  int32Ptr(resources.MemoryMiB),
		MemoryReservationMib:       int32Ptr(resources.MemoryReservationMiB),
		CpuMillis:                  positiveInt32Ptr(resources.CPUMillis),
		MaxConcurrentExecutions:    int32Ptr(concurrency.MaxConcurrentExecutions),
		MaxQueuedExecutions:        int32Ptr(concurrency.MaxQueuedExecutions),
	})
	if err != nil {
		return State{}, fmt.Errorf("record desired state: %w", err)
	}
	return loadState(ctx, queries, row)
}

// RecordFailure implements Store.
func (s *PostgresStore) RecordFailure(ctx context.Context, failure Failure) (State, error) {
	queries := sqlcdb.New(s.Pool)
	row, err := queries.RecordChannelDeploymentFailed(ctx, failure.ChannelID, failure.Environment, failure.SpaceID, &failure.Stage, &failure.Message)
	return stateOrNotFound(ctx, queries, row, err)
}

// SetUnpublished implements Store.
func (s *PostgresStore) SetUnpublished(ctx context.Context, channelID, environment string) (State, error) {
	queries := sqlcdb.New(s.Pool)
	row, err := queries.SetChannelDeploymentUnpublished(ctx, channelID, environment)
	return stateOrNotFound(ctx, queries, row, err)
}

// Get implements Store.
func (s *PostgresStore) Get(ctx context.Context, channelID, environment string) (State, error) {
	queries := sqlcdb.New(s.Pool)
	row, err := queries.GetChannelDeployment(ctx, channelID, environment)
	return stateOrNotFound(ctx, queries, row, err)
}

// GetByID implements Store.
func (s *PostgresStore) GetByID(ctx context.Context, deploymentID string) (State, error) {
	queries := sqlcdb.New(s.Pool)
	row, err := queries.GetChannelDeploymentByID(ctx, deploymentID)
	return stateOrNotFound(ctx, queries, row, err)
}

// List implements Store.
func (s *PostgresStore) List(ctx context.Context, channelID string) ([]State, error) {
	queries := sqlcdb.New(s.Pool)
	rows, err := queries.ListChannelDeployments(ctx, channelID)
	if err != nil {
		return nil, err
	}
	states := make([]State, 0, len(rows))
	for _, row := range rows {
		state, err := loadState(ctx, queries, row)
		if err != nil {
			return nil, err
		}
		states = append(states, state)
	}
	return states, nil
}

// AssignWorker implements Store.
func (s *PostgresStore) AssignWorker(ctx context.Context, deploymentID, worker string) (State, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return State{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	queries := sqlcdb.New(tx)

	deployment, err := queries.GetChannelDeploymentByID(ctx, deploymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return State{}, ErrNotFound
	}
	if err != nil {
		return State{}, err
	}
	assigned, err := queries.UpsertRuntimeWorker(ctx, worker, deployment.Environment)
	if err != nil {
		return State{}, err
	}
	row, err := queries.SetChannelDeploymentWorker(ctx, &assigned.ID, deploymentID)
	if err != nil {
		return State{}, err
	}
	// Every sandbox session has a worker of its own, so the last one's isn't used anymore.
	if deployment.WorkerID != nil && *deployment.WorkerID != assigned.ID {
		if err := queries.DeleteUnusedRuntimeWorker(ctx, *deployment.WorkerID); err != nil {
			return State{}, err
		}
	}
	state := stateFromRow(row)
	state.Worker = assigned.Name
	return state, tx.Commit(ctx)
}

// DeleteAll implements Store.
func (s *PostgresStore) DeleteAll(ctx context.Context, channelID string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	queries := sqlcdb.New(tx)

	rows, err := queries.ListChannelDeployments(ctx, channelID)
	if err != nil {
		return err
	}
	if err := queries.DeleteChannelDeployments(ctx, channelID); err != nil {
		return err
	}
	for _, row := range rows {
		if row.WorkerID == nil {
			continue
		}
		if err := queries.DeleteUnusedRuntimeWorker(ctx, *row.WorkerID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ArtifactExists implements Store.
func (s *PostgresStore) ArtifactExists(ctx context.Context, channelID, kind, version string) (bool, error) {
	return sqlcdb.New(s.Pool).ChannelArtifactExists(ctx, channelID, kind, version)
}

// RecordObserved implements Store.
func (s *PostgresStore) RecordObserved(ctx context.Context, observation Observation) (State, error) {
	queries := sqlcdb.New(s.Pool)
	row, err := queries.RecordChannelDeploymentObserved(ctx, observation.Status, stringPtr(observation.Version), stringPtr(observation.Message), observation.DeploymentID)
	return stateOrNotFound(ctx, queries, row, err)
}

func stateOrNotFound(ctx context.Context, queries *sqlcdb.Queries, row sqlcdb.AppChannelDeployment, err error) (State, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return State{}, ErrNotFound
	}
	if err != nil {
		return State{}, err
	}
	return loadState(ctx, queries, row)
}

// loadState returns the state of a row with the name of its worker.
func loadState(ctx context.Context, queries *sqlcdb.Queries, row sqlcdb.AppChannelDeployment) (State, error) {
	state := stateFromRow(row)
	if row.WorkerID != nil {
		worker, err := queries.GetRuntimeWorker(ctx, *row.WorkerID)
		if err != nil {
			return State{}, fmt.Errorf("get worker of deployment %s: %w", row.ID, err)
		}
		state.Worker = worker.Name
	}
	return state, nil
}

func stateFromRow(row sqlcdb.AppChannelDeployment) State {
	state := State{
		ID:                      row.ID,
		Environment:             row.Environment,
		ChannelID:               row.ChannelID,
		SpaceID:                 row.SpaceID,
		DesiredState:            row.DesiredState,
		MemoryMiB:               intValue(row.MemoryMib),
		MemoryReservationMiB:    intValue(row.MemoryReservationMib),
		CPUMillis:               intValue(row.CpuMillis),
		MaxConcurrentExecutions: intValue(row.MaxConcurrentExecutions),
		MaxQueuedExecutions:     intValue(row.MaxQueuedExecutions),
		PreparationStatus:       row.PreparationStatus,
		PreparationErrorStage:   stringValue(row.PreparationErrorStage),
		PreparationError:        stringValue(row.PreparationError),
		PreparedAt:              timeValue(row.PreparedAt),
		ObservedStatus:          row.ObservedStatus,
		ObservedVersion:         stringValue(row.ObservedVersion),
		ObservedMessage:         stringValue(row.ObservedMessage),
		ObservedAt:              timeValue(row.ObservedAt),
		UpdatedAt:               row.UpdatedAt,
	}
	state.Plan = artifactRef(row.DesiredVersion, row.PlanStorageKey)
	state.DependencyBundle = artifactRef(row.DependencyBundleVersion, row.DependencyBundleStorageKey)
	state.Routing = artifactRef(row.RoutingVersion, row.RoutingStorageKey)
	return state
}

func artifactRef(version, key *string) *ArtifactRef {
	if version == nil || key == nil {
		return nil
	}
	return &ArtifactRef{Version: *version, StorageKey: *key}
}

// PostgresChannels loads channels and resolves their dependencies from the app schema.
type PostgresChannels struct {
	Queries sqlcdb.Querier
}

// Channel implements ChannelSource.
func (p *PostgresChannels) Channel(ctx context.Context, channelID string) (compiler.Input, error) {
	channel, err := p.Queries.GetChannel(ctx, channelID)
	if errors.Is(err, pgx.ErrNoRows) {
		return compiler.Input{}, ErrNotFound
	}
	if err != nil {
		return compiler.Input{}, fmt.Errorf("get channel: %w", err)
	}
	return p.input(ctx, channel)
}

// Draft implements ChannelSource.
func (p *PostgresChannels) Draft(ctx context.Context, channelID string) (Draft, error) {
	draft, err := p.Queries.GetChannelDraft(ctx, channelID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Draft{}, ErrNotFound
	}
	if err != nil {
		return Draft{}, fmt.Errorf("get channel draft: %w", err)
	}
	input, err := p.input(ctx, draft.AppChannel)
	return Draft{Input: input, Version: int(draft.Version)}, err
}

func (p *PostgresChannels) input(ctx context.Context, channel sqlcdb.AppChannel) (compiler.Input, error) {
	space, err := p.Queries.GetSpace(ctx, channel.SpaceID)
	if err != nil {
		return compiler.Input{}, fmt.Errorf("get space %s: %w", channel.SpaceID, err)
	}
	return compiler.Input{
		OrgID:       space.OrganizationID,
		SpaceID:     channel.SpaceID,
		ChannelID:   channel.ID,
		ChannelName: channel.Name,
		Config:      channel.Config,
	}, nil
}

// Model implements compiler.Resolver.
func (p *PostgresChannels) Model(ctx context.Context, spaceID, modelID string) (compiler.ModelRecord, error) {
	model, err := p.Queries.GetModel(ctx, modelID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && model.SpaceID != spaceID) {
		return compiler.ModelRecord{}, compiler.ErrNotFound
	}
	if err != nil {
		return compiler.ModelRecord{}, err
	}
	return compiler.ModelRecord{ID: model.ID, Name: model.Name, Attributes: model.Attributes}, nil
}

// Connection implements compiler.Resolver.
func (p *PostgresChannels) Connection(ctx context.Context, spaceID, connectionID string) (compiler.ConnectionRecord, error) {
	connection, err := p.Queries.GetConnection(ctx, connectionID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && connection.SpaceID != spaceID) {
		return compiler.ConnectionRecord{}, compiler.ErrNotFound
	}
	if err != nil {
		return compiler.ConnectionRecord{}, err
	}
	// The revision is derived from the last update rather than the attributes, which can hold
	// credentials.
	revision := connection.ID + "\x00" + connection.UpdatedAt.UTC().Format(time.RFC3339Nano)
	return compiler.ConnectionRecord{
		ID:         connection.ID,
		Name:       connection.Name,
		Category:   connection.ConnectionCategory,
		Revision:   plan.Digest([]byte(revision)),
		Attributes: connection.Attributes,
	}, nil
}

func int32Ptr(value int) *int32 {
	v := int32(value)
	return &v
}

// positiveInt32Ptr returns nil for zero.
func positiveInt32Ptr(value int) *int32 {
	if value == 0 {
		return nil
	}
	return int32Ptr(value)
}

func intValue(value *int32) int {
	if value == nil {
		return 0
	}
	return int(*value)
}

func stringPtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func timeValue(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	t := value.Time
	return &t
}

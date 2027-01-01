-- name: UpsertChannelArtifact :exec
INSERT INTO app.channel_artifacts (
  channel_id, kind, version, storage_key, signature_key, signing_key_id, size_bytes
) VALUES (
  $1, $2, $3, $4, $5, $6, $7
)
ON CONFLICT (channel_id, kind, version) DO NOTHING;

-- name: ChannelArtifactExists :one
SELECT EXISTS (
  SELECT 1 FROM app.channel_artifacts
  WHERE channel_id = $1 AND kind = $2 AND version = $3
);

-- name: GetChannelDeployment :one
SELECT * FROM app.channel_deployments
WHERE channel_id = $1 AND environment = $2;

-- name: GetChannelDeploymentByID :one
SELECT * FROM app.channel_deployments
WHERE id = $1;

-- name: ListChannelDeployments :many
SELECT * FROM app.channel_deployments
WHERE channel_id = $1
ORDER BY environment;

-- name: ReserveChannelDeployment :one
-- The no-op update makes the statement return the deployment if it exists.
INSERT INTO app.channel_deployments (channel_id, environment, space_id, desired_state, preparation_status)
VALUES ($1, $2, $3, 'unpublished', 'ready')
ON CONFLICT (channel_id, environment) DO UPDATE SET environment = EXCLUDED.environment
RETURNING *;

-- name: RecordChannelDeploymentPrepared :one
INSERT INTO app.channel_deployments (
  channel_id, environment, space_id, desired_state, desired_version, plan_storage_key, dependency_bundle_version,
  dependency_bundle_storage_key, routing_version,
  routing_storage_key, memory_mib, memory_reservation_mib, max_concurrent_executions,
  max_queued_executions, cpu_millis, preparation_status, prepared_at
) VALUES (
  sqlc.arg(channel_id), sqlc.arg(environment), sqlc.arg(space_id), 'published', sqlc.arg(desired_version),
  sqlc.arg(plan_storage_key), sqlc.arg(dependency_bundle_version),
  sqlc.arg(dependency_bundle_storage_key), sqlc.arg(routing_version), sqlc.arg(routing_storage_key),
  sqlc.arg(memory_mib), sqlc.arg(memory_reservation_mib), sqlc.arg(max_concurrent_executions),
  sqlc.arg(max_queued_executions), sqlc.narg(cpu_millis), 'ready', NOW()
)
ON CONFLICT (channel_id, environment) DO UPDATE
SET desired_state = 'published',
    desired_version = EXCLUDED.desired_version,
    plan_storage_key = EXCLUDED.plan_storage_key,
    dependency_bundle_version = EXCLUDED.dependency_bundle_version,
    dependency_bundle_storage_key = EXCLUDED.dependency_bundle_storage_key,
    routing_version = EXCLUDED.routing_version,
    routing_storage_key = EXCLUDED.routing_storage_key,
    memory_mib = EXCLUDED.memory_mib,
    memory_reservation_mib = EXCLUDED.memory_reservation_mib,
    max_concurrent_executions = EXCLUDED.max_concurrent_executions,
    max_queued_executions = EXCLUDED.max_queued_executions,
    cpu_millis = EXCLUDED.cpu_millis,
    preparation_status = 'ready',
    preparation_error_stage = NULL,
    preparation_error = NULL,
    prepared_at = NOW(),
    updated_at = NOW()
RETURNING *;

-- name: RecordChannelDeploymentFailed :one
-- Keeps the last prepared version and its artifacts as the desired version.
INSERT INTO app.channel_deployments (
  channel_id, environment, space_id, desired_state, preparation_status, preparation_error_stage, preparation_error
) VALUES (
  sqlc.arg(channel_id), sqlc.arg(environment), sqlc.arg(space_id), 'published', 'failed', sqlc.arg(preparation_error_stage),
  sqlc.arg(preparation_error)
)
ON CONFLICT (channel_id, environment) DO UPDATE
SET desired_state = 'published',
    preparation_status = 'failed',
    preparation_error_stage = EXCLUDED.preparation_error_stage,
    preparation_error = EXCLUDED.preparation_error,
    updated_at = NOW()
RETURNING *;

-- name: SetChannelDeploymentUnpublished :one
UPDATE app.channel_deployments
SET desired_state = 'unpublished',
    updated_at = NOW()
WHERE channel_id = $1 AND environment = $2
RETURNING *;

-- name: RecordChannelDeploymentObserved :one
UPDATE app.channel_deployments
SET observed_status = sqlc.arg(observed_status),
    observed_version = sqlc.narg(observed_version),
    observed_message = sqlc.narg(observed_message),
    observed_at = NOW(),
    updated_at = NOW()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: ResetChannelDeploymentObserved :one
-- Forgets what the last worker reported, before a new one is deployed.
UPDATE app.channel_deployments
SET observed_status = 'unknown',
    observed_version = NULL,
    observed_message = NULL,
    observed_at = NULL,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: SetChannelDeploymentWorker :one
UPDATE app.channel_deployments
SET worker_id = sqlc.arg(worker_id),
    updated_at = NOW()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: DeleteChannelDeployments :exec
DELETE FROM app.channel_deployments
WHERE channel_id = $1;

-- name: UpsertRuntimeWorker :one
-- The no-op update makes the statement return the worker if it exists. A worker never changes environment.
INSERT INTO app.runtime_workers (name, environment) VALUES ($1, $2)
ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name
RETURNING *;

-- name: GetRuntimeWorker :one
SELECT * FROM app.runtime_workers
WHERE id = $1;

-- name: DeleteUnusedRuntimeWorker :exec
-- Keeps a worker that still runs a deployment.
DELETE FROM app.runtime_workers w
WHERE w.id = $1
  AND NOT EXISTS (SELECT 1 FROM app.channel_deployments d WHERE d.worker_id = w.id);

-- name: CreateSandboxSession :one
INSERT INTO app.sandbox_sessions (
  deployment_id, channel_id, channel_version, plan_version, production_plan_version,
  production_dependency_bundle_version, production_routing_version, duration_seconds, start_deadline, locked_until
) VALUES (
  sqlc.arg(deployment_id), sqlc.arg(channel_id), sqlc.arg(channel_version), sqlc.arg(plan_version),
  sqlc.arg(production_plan_version), sqlc.arg(production_dependency_bundle_version),
  sqlc.arg(production_routing_version), sqlc.narg(duration_seconds),
  NOW() + sqlc.arg(start_timeout_seconds)::integer * INTERVAL '1 second',
  NOW() + sqlc.arg(lock_seconds)::integer * INTERVAL '1 second'
)
RETURNING *;

-- name: GetSandboxSession :one
SELECT * FROM app.sandbox_sessions
WHERE id = $1;

-- name: GetLatestSandboxSession :one
SELECT * FROM app.sandbox_sessions
WHERE channel_id = $1
ORDER BY started_at DESC
LIMIT 1;

-- name: ListOpenSandboxSessions :many
-- Sessions that are not over or not cleaned up, compared with the database's clock.
SELECT sqlc.embed(s),
  COALESCE(s.expires_at <= NOW(), FALSE)::boolean AS expired,
  (s.start_deadline <= NOW())::boolean AS start_timed_out,
  (s.locked_until > NOW())::boolean AS locked
FROM app.sandbox_sessions s
WHERE s.cleaned_up_at IS NULL
ORDER BY s.started_at;

-- name: SetSandboxSessionRunning :one
UPDATE app.sandbox_sessions
SET status = 'running',
    ready_at = NOW(),
    expires_at = NOW() + duration_seconds * INTERVAL '1 second'
WHERE id = $1 AND status = 'starting'
RETURNING *;

-- name: FinishSandboxSession :one
-- Returns no row if the session has none of the given statuses anymore.
UPDATE app.sandbox_sessions
SET status = sqlc.arg(status),
    end_reason = sqlc.narg(end_reason),
    failure_reason = sqlc.narg(failure_reason),
    ended_at = NOW()
WHERE id = sqlc.arg(id) AND status = ANY(sqlc.arg(from_statuses)::text[])
RETURNING *;

-- name: LockSandboxSessionForCleanup :one
-- Returns no row if the session isn't over, is cleaned up, or is locked.
UPDATE app.sandbox_sessions
SET locked_until = NOW() + sqlc.arg(lock_seconds)::integer * INTERVAL '1 second'
WHERE id = sqlc.arg(id) AND status IN ('ended', 'failed') AND cleaned_up_at IS NULL AND locked_until <= NOW()
RETURNING *;

-- name: UnlockSandboxSession :exec
UPDATE app.sandbox_sessions
SET locked_until = NOW()
WHERE id = $1;

-- name: SetSandboxSessionCleanedUp :exec
UPDATE app.sandbox_sessions
SET cleaned_up_at = NOW(),
    locked_until = NOW()
WHERE id = $1;

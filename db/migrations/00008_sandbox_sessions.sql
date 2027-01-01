-- +goose Up
-- One run of a channel version in its sandbox, from start to cleanup (services/controller/SANDBOXES.md).
-- Sessions are kept after they are over.
CREATE TABLE app.sandbox_sessions (
  -- Lowercase hex, because it is part of Kubernetes object names.
  id TEXT PRIMARY KEY DEFAULT replace(gen_random_uuid()::text, '-', ''),
  deployment_id TEXT NOT NULL REFERENCES app.channel_deployments(id) ON DELETE CASCADE,
  channel_id TEXT NOT NULL,
  -- The tested version.
  channel_version INTEGER NOT NULL,
  -- The plan the sandbox runs, and the artifacts compiled for production from the same inputs. All of them
  -- are in app.channel_artifacts.
  plan_version TEXT NOT NULL,
  production_plan_version TEXT NOT NULL,
  production_dependency_bundle_version TEXT NOT NULL,
  production_routing_version TEXT NOT NULL,

  status TEXT NOT NULL DEFAULT 'starting' CHECK (status IN ('starting', 'running', 'ended', 'failed')),
  end_reason TEXT CHECK (end_reason IN ('stopped', 'expired')),
  failure_reason TEXT,

  -- NULL means no time limit.
  duration_seconds INTEGER CHECK (duration_seconds > 0),
  started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  -- The session fails if its worker isn't ready by then.
  start_deadline TIMESTAMPTZ NOT NULL,
  -- When the worker reported that it is ready, which starts the countdown to expires_at.
  ready_at TIMESTAMPTZ,
  expires_at TIMESTAMPTZ,
  ended_at TIMESTAMPTZ,

  -- Until then, a controller is deploying or removing the session's worker and route, and no other may
  -- remove them. It passes if that controller stops before it is done.
  locked_until TIMESTAMPTZ NOT NULL,
  -- When the worker and route were removed.
  cleaned_up_at TIMESTAMPTZ,

  FOREIGN KEY (channel_id, channel_version) REFERENCES app.channel_versions(channel_id, version) ON DELETE CASCADE,
  CHECK ((status = 'ended') = (end_reason IS NOT NULL)),
  CHECK ((status = 'failed') = (failure_reason IS NOT NULL)),
  CHECK ((status IN ('ended', 'failed')) = (ended_at IS NOT NULL)),
  CHECK (cleaned_up_at IS NULL OR ended_at IS NOT NULL)
);

-- A channel's sessions share its sandbox route, so the next one can't start until the last is cleaned up.
CREATE UNIQUE INDEX idx_sandbox_sessions_open ON app.sandbox_sessions(channel_id) WHERE cleaned_up_at IS NULL;
CREATE INDEX idx_sandbox_sessions_channel_id ON app.sandbox_sessions(channel_id, started_at DESC);
CREATE INDEX idx_sandbox_sessions_deployment_id ON app.sandbox_sessions(deployment_id);

-- +goose Down
DROP TABLE app.sandbox_sessions;

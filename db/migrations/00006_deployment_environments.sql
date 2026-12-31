-- +goose Up
-- The runtime workers (Kubernetes Deployments) that the controller manages. A worker is recorded
-- separately from the deployments it runs, so that production deployments can share one later. Today
-- every deployment has a worker of its own.
CREATE TABLE app.runtime_workers (
  id TEXT PRIMARY KEY DEFAULT replace(gen_random_uuid()::text, '-', ''),
  -- Name of the worker's Kubernetes Deployment.
  name TEXT NOT NULL UNIQUE,
  -- A worker only runs deployments of its own environment, which the foreign key of
  -- app.channel_deployments enforces.
  environment TEXT NOT NULL CHECK (environment IN ('sandbox', 'production')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (id, environment)
);

-- A channel has at most one deployment per environment. IDs are lowercase hex, because they are part of
-- Kubernetes object names and NATS subjects. Every existing deployment is a production deployment.
ALTER TABLE app.channel_deployments DROP CONSTRAINT channel_deployments_pkey;
ALTER TABLE app.channel_deployments
  ADD COLUMN id TEXT PRIMARY KEY DEFAULT replace(gen_random_uuid()::text, '-', ''),
  ADD COLUMN environment TEXT NOT NULL DEFAULT 'production' CHECK (environment IN ('sandbox', 'production')),
  -- The worker that runs the deployment, or NULL if it was never deployed. It is kept after
  -- unpublishing, to attribute the worker's last observation.
  ADD COLUMN worker_id TEXT,
  ADD CONSTRAINT channel_deployments_worker_id_environment_fkey
    FOREIGN KEY (worker_id, environment) REFERENCES app.runtime_workers(id, environment),
  ADD CONSTRAINT channel_deployments_channel_id_environment_key UNIQUE (channel_id, environment);
-- New deployments must name their environment.
ALTER TABLE app.channel_deployments ALTER COLUMN environment DROP DEFAULT;

CREATE INDEX idx_channel_deployments_worker_id ON app.channel_deployments(worker_id);

-- Existing workers are named after their channel and keep running under that name. Their Deployment
-- selector is immutable, so the controller replaces them the next time the channel is published.
INSERT INTO app.runtime_workers (name, environment)
SELECT DISTINCT 'channel-' || lower(channel_id), 'production'
FROM app.channel_deployments
WHERE desired_version IS NOT NULL;

UPDATE app.channel_deployments d
SET worker_id = w.id
FROM app.runtime_workers w
WHERE d.desired_version IS NOT NULL
  AND w.name = 'channel-' || lower(d.channel_id);

-- +goose Down
-- Only production deployments can be represented without an environment.
DELETE FROM app.channel_deployments WHERE environment <> 'production';
DROP INDEX app.idx_channel_deployments_worker_id;
ALTER TABLE app.channel_deployments
  DROP CONSTRAINT channel_deployments_channel_id_environment_key,
  DROP COLUMN worker_id,
  DROP COLUMN environment,
  DROP COLUMN id;
ALTER TABLE app.channel_deployments ADD PRIMARY KEY (channel_id);
DROP TABLE app.runtime_workers;

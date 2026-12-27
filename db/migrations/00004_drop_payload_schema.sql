-- +goose Up
-- Plans carry the resolved payload models, so the controller no longer compiles a payload schema artifact.
-- Schemas that were already uploaded stay listed in app.channel_artifacts.
ALTER TABLE app.channel_deployments
  DROP COLUMN payload_schema_version,
  DROP COLUMN payload_schema_storage_key;

-- +goose Down
ALTER TABLE app.channel_deployments
  ADD COLUMN payload_schema_version TEXT,
  ADD COLUMN payload_schema_storage_key TEXT;

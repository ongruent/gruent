-- +goose Up
-- CPU limit of the deployment's worker in thousandths of a core, copied from the desired plan like the
-- other resources. NULL means no limit.
ALTER TABLE app.channel_deployments ADD COLUMN cpu_millis INTEGER;

-- +goose Down
ALTER TABLE app.channel_deployments DROP COLUMN cpu_millis;

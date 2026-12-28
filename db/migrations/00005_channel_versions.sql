-- +goose Up
-- Every saved draft of a channel. Versions are immutable and numbered per channel from 1; the current
-- draft in app.channels.config is always the latest version. The full editor configuration, including
-- layout and notes that plans leave out, is stored in artifact storage at storage_key, which contains the
-- SHA-256 digest of the configuration.
CREATE TABLE app.channel_versions (
  channel_id TEXT NOT NULL REFERENCES app.channels(id) ON DELETE CASCADE,
  version INTEGER NOT NULL CHECK (version > 0),
  digest TEXT NOT NULL,
  storage_key TEXT NOT NULL,
  size_bytes BIGINT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_by TEXT NOT NULL,
  -- When the version was last published, or NULL if it was only ever a draft.
  published_at TIMESTAMPTZ,
  PRIMARY KEY (channel_id, version)
);

-- +goose Down
DROP TABLE app.channel_versions;

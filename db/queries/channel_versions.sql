-- name: LockChannel :one
-- Serializes writers that number the channel's versions. Use inside a transaction.
SELECT * FROM app.channels
WHERE id = $1
FOR UPDATE;

-- name: CreateChannelVersion :one
-- The caller must hold the lock from LockChannel, or have created the channel in the same transaction.
INSERT INTO app.channel_versions (
  channel_id, version, digest, storage_key, size_bytes, created_at, created_by
)
SELECT
  sqlc.arg(channel_id)::text, COALESCE(MAX(v.version), 0) + 1, sqlc.arg(digest)::text,
  sqlc.arg(storage_key)::text, sqlc.arg(size_bytes)::bigint, sqlc.arg(created_at)::timestamptz,
  sqlc.arg(created_by)::text
FROM app.channel_versions v
WHERE v.channel_id = sqlc.arg(channel_id)::text
RETURNING *;

-- name: GetLatestChannelVersion :one
SELECT * FROM app.channel_versions
WHERE channel_id = $1
ORDER BY version DESC
LIMIT 1;

-- name: GetChannelDraft :one
-- The channel with the number of its latest version, which is its draft, or 0 if none was recorded.
SELECT sqlc.embed(c),
  COALESCE((SELECT MAX(v.version) FROM app.channel_versions v WHERE v.channel_id = c.id), 0)::integer AS version
FROM app.channels c
WHERE c.id = $1;

-- name: GetChannelVersion :one
SELECT v.*, u.name AS created_by_name
FROM app.channel_versions v
LEFT JOIN app.users u ON u.id = v.created_by
WHERE v.channel_id = $1 AND v.version = $2;

-- name: CountChannelVersions :one
SELECT COUNT(*) FROM app.channel_versions
WHERE channel_id = $1;

-- name: ListChannelVersions :many
SELECT v.*, u.name AS created_by_name
FROM app.channel_versions v
LEFT JOIN app.users u ON u.id = v.created_by
WHERE v.channel_id = $1
ORDER BY v.version DESC
LIMIT $2 OFFSET $3;

-- name: MarkChannelVersionPublished :exec
UPDATE app.channel_versions
SET published_at = NOW()
WHERE channel_id = $1 AND version = $2;

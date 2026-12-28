package channelversions

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	sqldb "github.com/ongruent/gruent/db/sqlc"
	"github.com/ongruent/gruent/libs/engine/signing"
	"github.com/ongruent/gruent/services/http-api/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCanonicalIgnoresFormatting(t *testing.T) {
	a, err := canonical([]byte(`{"nodes": [], "id": "c1", "x": 1.0}`))
	require.NoError(t, err)
	b, err := canonical([]byte(`{"id":"c1","x":1,"nodes":[]}`))
	require.NoError(t, err)
	assert.Equal(t, signing.Digest(a), signing.Digest(b))
}

func TestStorageKey(t *testing.T) {
	assert.Equal(t, "orgs/o1/spaces/s1/channels/c1/config/abc.json", storageKey("o1", "s1", "c1", "sha256:abc"))
}

func TestResponseError(t *testing.T) {
	for err, code := range map[error]int{
		ErrChannelNotFound: fiber.StatusBadRequest,
		ErrVersionNotFound: fiber.StatusNotFound,
		ErrStorage:         fiber.StatusServiceUnavailable,
	} {
		var response *fiber.Error
		require.ErrorAs(t, ResponseError(fmt.Errorf("wrapped: %w", err)), &response)
		assert.Equal(t, code, response.Code)
	}
	other := errors.New("other")
	assert.Equal(t, other, ResponseError(other))
}

type memoryStorage struct {
	mu      sync.Mutex
	objects map[string][]byte
	err     error
}

func (m *memoryStorage) Put(_ context.Context, key string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return m.err
	}
	m.objects[key] = data
	return nil
}

func (m *memoryStorage) Get(_ context.Context, key string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.objects[key], m.err
}

type fixture struct {
	*Service
	storage *memoryStorage
	queries *sqldb.Queries
	spaceID string
}

// setup needs a migrated Postgres database at HTTP_API_TEST_DATABASE_URL, e.g. the local platform's.
func setup(t *testing.T) fixture {
	t.Helper()
	databaseURL := os.Getenv("HTTP_API_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("HTTP_API_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	queries := sqldb.New(pool)
	suffix := randomSuffix()
	_, err = queries.CreateOrganization(ctx, "o_"+suffix, "Org", "test", "test")
	require.NoError(t, err)
	_, err = queries.CreateSpace(ctx, "s_"+suffix, "o_"+suffix, "Space", "test", "test")
	require.NoError(t, err)

	storage := &memoryStorage{objects: map[string][]byte{}}
	return fixture{&Service{Pool: pool, Storage: storage}, storage, queries, "s_" + suffix}
}

func (f fixture) params(config string) sqldb.CreateChannelParams {
	return sqldb.CreateChannelParams{
		ID: "c_" + randomSuffix(), Name: "Channel", SpaceID: f.spaceID, Config: []byte(config), CreatedBy: "alice", UpdatedBy: "alice",
	}
}

func randomSuffix() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func TestSaveRecordsVersions(t *testing.T) {
	f, ctx := setup(t), context.Background()
	channel, err := f.Create(ctx, f.params(`{"notes":[{"text":"one"}]}`))
	require.NoError(t, err)

	_, err = f.Save(ctx, f.spaceID, channel.ID, []byte(`{"notes":[{"text":"two"}]}`), "bob")
	require.NoError(t, err)
	// Saving the same configuration again adds nothing
	_, err = f.Save(ctx, f.spaceID, channel.ID, []byte(`{ "notes": [{"text": "two"}] }`), "bob")
	require.NoError(t, err)

	first, err := f.Get(ctx, f.spaceID, channel.ID, 1)
	require.NoError(t, err)
	assert.JSONEq(t, `{"notes":[{"text":"one"}]}`, string(first.Config))

	// Restoring an old version adds a new one, even though its snapshot already exists
	_, err = f.Save(ctx, f.spaceID, channel.ID, first.Config, "bob")
	require.NoError(t, err)

	versions, total, err := f.List(ctx, f.spaceID, channel.ID, 2, 0)
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	require.Len(t, versions, 2)
	assert.Equal(t, []int{3, 2}, []int{versions[0].Version, versions[1].Version})
	assert.Equal(t, "bob", versions[0].CreatedBy)
	assert.Len(t, f.storage.objects, 2)
}

func TestSaveKeepsDraftsFromBeforeVersions(t *testing.T) {
	f, ctx := setup(t), context.Background()
	channel, err := f.queries.CreateChannel(ctx, f.params(`{"old":true}`))
	require.NoError(t, err)

	_, err = f.Save(ctx, f.spaceID, channel.ID, []byte(`{"old":false}`), "bob")
	require.NoError(t, err)

	first, err := f.Get(ctx, f.spaceID, channel.ID, 1)
	require.NoError(t, err)
	assert.JSONEq(t, `{"old":true}`, string(first.Config))
	assert.Equal(t, "alice", first.CreatedBy)
	assert.WithinDuration(t, channel.UpdatedAt, first.CreatedAt, 0)
}

func TestMarkPublished(t *testing.T) {
	f, ctx := setup(t), context.Background()
	channel, err := f.queries.CreateChannel(ctx, f.params(`{}`))
	require.NoError(t, err)

	version, err := f.Current(ctx, f.spaceID, channel.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, version)
	require.NoError(t, f.MarkPublished(ctx, channel.ID, version))
	_, err = f.Save(ctx, f.spaceID, channel.ID, []byte(`{"a":1}`), "bob")
	require.NoError(t, err)

	versions, _, err := f.List(ctx, f.spaceID, channel.ID, 10, 0)
	require.NoError(t, err)
	assert.Nil(t, versions[0].PublishedAt)
	assert.NotNil(t, versions[1].PublishedAt)
}

func TestConcurrentSavesGetDistinctVersions(t *testing.T) {
	f, ctx := setup(t), context.Background()
	channel, err := f.Create(ctx, f.params(`{}`))
	require.NoError(t, err)

	var wg sync.WaitGroup
	errs := make([]error, 10)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = f.Save(ctx, f.spaceID, channel.ID, fmt.Appendf(nil, `{"i":%d}`, i), "bob")
		}()
	}
	wg.Wait()
	require.NoError(t, errors.Join(errs...))
	_, total, err := f.List(ctx, f.spaceID, channel.ID, 100, 0)
	require.NoError(t, err)
	assert.Equal(t, 11, total)
}

func TestFailedUploadKeepsTheDraft(t *testing.T) {
	f, ctx := setup(t), context.Background()
	channel, err := f.Create(ctx, f.params(`{"a":1}`))
	require.NoError(t, err)

	f.storage.err = errors.New("down")
	_, err = f.Save(ctx, f.spaceID, channel.ID, []byte(`{"a":2}`), "bob")
	require.ErrorIs(t, err, ErrStorage)

	saved, err := f.queries.GetChannel(ctx, channel.ID)
	require.NoError(t, err)
	assert.JSONEq(t, `{"a":1}`, string(saved.Config))
}

func TestVersionsAreScopedToTheSpace(t *testing.T) {
	f, ctx := setup(t), context.Background()
	channel, err := f.Create(ctx, f.params(`{}`))
	require.NoError(t, err)

	_, _, err = f.List(ctx, "s_other", channel.ID, 10, 0)
	assert.ErrorIs(t, err, ErrChannelNotFound)
	_, err = f.Get(ctx, "s_other", channel.ID, 1)
	assert.ErrorIs(t, err, ErrChannelNotFound)
	_, err = f.Save(ctx, "s_other", channel.ID, []byte(`{"a":1}`), "mallory")
	assert.ErrorIs(t, err, ErrChannelNotFound)
	_, err = f.Get(ctx, f.spaceID, channel.ID, 99)
	assert.ErrorIs(t, err, ErrVersionNotFound)
}

// TestS3Storage needs a MinIO server at HTTP_API_TEST_S3_ENDPOINT with a "channel-artifacts" bucket, e.g. the
// local platform's.
func TestS3Storage(t *testing.T) {
	endpoint := os.Getenv("HTTP_API_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("HTTP_API_TEST_S3_ENDPOINT is not set")
	}
	previous := config.VaultConf
	t.Cleanup(func() { config.VaultConf = previous })
	config.VaultConf = &config.VaultConfig{
		ArtifactStorageEndpoint:        endpoint,
		ArtifactStorageAccessKeyID:     os.Getenv("HTTP_API_TEST_S3_ACCESS_KEY_ID"),
		ArtifactStorageSecretAccessKey: os.Getenv("HTTP_API_TEST_S3_SECRET_ACCESS_KEY"),
		ArtifactStorageBucket:          "channel-artifacts",
		ArtifactStorageRegion:          "us-east-1",
	}
	storage, err := newS3Storage()
	require.NoError(t, err)

	ctx, key := context.Background(), storageKey("o", "s", "c_"+randomSuffix(), "sha256:abc")
	require.NoError(t, storage.Put(ctx, key, []byte(`{"a":1}`)))
	data, err := storage.Get(ctx, key)
	require.NoError(t, err)
	assert.Equal(t, `{"a":1}`, string(data))
	_, err = storage.Get(ctx, key+".missing")
	assert.Error(t, err)
}

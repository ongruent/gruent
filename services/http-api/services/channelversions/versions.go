// Package channelversions keeps every saved draft of a channel.
//
// Plans leave out layout and notes, so an editor configuration cannot be rebuilt from one. Each version is
// instead a snapshot of the full configuration in artifact storage, indexed by app.channel_versions.
// Snapshots are content-addressed and never change. The current draft is always the latest version, and
// restoring an old version saves its configuration as a new one.
package channelversions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	sqldb "github.com/ongruent/gruent/db/sqlc"
	"github.com/ongruent/gruent/libs/engine/signing"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	"github.com/ongruent/gruent/services/http-api/services/sqlc"
)

const storageTimeout = 10 * time.Second

var (
	ErrChannelNotFound = errors.New("channel not found")
	ErrVersionNotFound = errors.New("channel version not found")
	// ErrStorage is returned when a snapshot could not be written or read.
	ErrStorage = errors.New("channel version storage is unavailable")
)

// Version describes a saved draft without its configuration.
type Version struct {
	Version       int        `json:"version"`
	CreatedAt     time.Time  `json:"createdAt"`
	CreatedBy     string     `json:"createdBy"`
	CreatedByName *string    `json:"createdByName"`
	PublishedAt   *time.Time `json:"publishedAt"`
}

// VersionWithConfig is a saved draft and its full editor configuration.
type VersionWithConfig struct {
	Version
	Config json.RawMessage `json:"config"`
}

// Service saves and reads channel versions.
type Service struct {
	Pool    *pgxpool.Pool
	Storage Storage
}

// New creates a service from the HTTP API's database pool and artifact storage configuration.
func New() (*Service, error) {
	storage, err := newS3Storage()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrStorage, err)
	}
	return &Service{Pool: sqlc.Pool, Storage: storage}, nil
}

// Create creates a channel with its configuration as version 1.
func (s *Service) Create(ctx context.Context, params sqldb.CreateChannelParams) (sqldb.AppChannel, error) {
	var channel sqldb.AppChannel
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := sqldb.New(tx)
		var err error
		if channel, err = queries.CreateChannel(ctx, params); err != nil {
			return err
		}
		_, err = s.record(ctx, queries, channel)
		return err
	})
	return channel, err
}

// Save replaces the channel's draft and records it as a new version. Saving an unchanged configuration
// does not add a version.
func (s *Service) Save(ctx context.Context, spaceID, channelID string, config []byte, actorID string) (sqldb.AppChannel, error) {
	var channel sqldb.AppChannel
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := sqldb.New(tx)
		previous, err := lockChannel(ctx, queries, spaceID, channelID)
		if err != nil {
			return err
		}
		// Keep a draft that was saved before channels had versions
		if _, err := s.record(ctx, queries, previous); err != nil {
			return err
		}
		if channel, err = queries.UpdateChannelConfig(ctx, channelID, config, actorID); err != nil {
			return err
		}
		_, err = s.record(ctx, queries, channel)
		return err
	})
	return channel, err
}

// Current returns the version number of the channel's draft, recording the draft if it has no version yet.
func (s *Service) Current(ctx context.Context, spaceID, channelID string) (int, error) {
	var version int
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		queries := sqldb.New(tx)
		channel, err := lockChannel(ctx, queries, spaceID, channelID)
		if err != nil {
			return err
		}
		version, err = s.record(ctx, queries, channel)
		return err
	})
	return version, err
}

// MarkPublished records that a version was published.
func (s *Service) MarkPublished(ctx context.Context, channelID string, version int) error {
	return sqldb.New(s.Pool).MarkChannelVersionPublished(ctx, channelID, int32(version))
}

// List returns a page of the channel's versions, newest first, and the total number of versions.
func (s *Service) List(ctx context.Context, spaceID, channelID string, limit, offset int) ([]Version, int, error) {
	queries := sqldb.New(s.Pool)
	if _, err := inSpace(spaceID)(queries.GetChannel(ctx, channelID)); err != nil {
		return nil, 0, err
	}
	total, err := queries.CountChannelVersions(ctx, channelID)
	if err != nil {
		return nil, 0, err
	}
	rows, err := queries.ListChannelVersions(ctx, channelID, int32(limit), int32(offset))
	if err != nil {
		return nil, 0, err
	}
	versions := make([]Version, len(rows))
	for i, row := range rows {
		versions[i] = versionFromRow(sqldb.GetChannelVersionRow(row))
	}
	return versions, int(total), nil
}

// Get returns a version with its configuration.
func (s *Service) Get(ctx context.Context, spaceID, channelID string, version int) (*VersionWithConfig, error) {
	queries := sqldb.New(s.Pool)
	if _, err := inSpace(spaceID)(queries.GetChannel(ctx, channelID)); err != nil {
		return nil, err
	}
	row, err := queries.GetChannelVersion(ctx, channelID, int32(version))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrVersionNotFound
	}
	if err != nil {
		return nil, err
	}

	storageCtx, cancel := context.WithTimeout(ctx, storageTimeout)
	defer cancel()
	config, err := s.Storage.Get(storageCtx, row.StorageKey)
	if err != nil {
		return nil, fmt.Errorf("%w: read %s: %w", ErrStorage, row.StorageKey, err)
	}
	if signing.Digest(config) != row.Digest {
		return nil, fmt.Errorf("%w: %s does not match its digest", ErrStorage, row.StorageKey)
	}
	return &VersionWithConfig{Version: versionFromRow(row), Config: config}, nil
}

// record makes sure that the channel's configuration is its latest version, and returns the version number.
// The snapshot is uploaded before it is recorded, so a version never refers to a missing object. The caller
// must hold the channel's lock.
func (s *Service) record(ctx context.Context, queries *sqldb.Queries, channel sqldb.AppChannel) (int, error) {
	config, err := canonical(channel.Config)
	if err != nil {
		return 0, err
	}
	digest := signing.Digest(config)

	latest, err := queries.GetLatestChannelVersion(ctx, channel.ID)
	if err == nil && latest.Digest == digest {
		return int(latest.Version), nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}

	space, err := queries.GetSpace(ctx, channel.SpaceID)
	if err != nil {
		return 0, err
	}
	key := storageKey(space.OrganizationID, channel.SpaceID, channel.ID, digest)
	storageCtx, cancel := context.WithTimeout(ctx, storageTimeout)
	defer cancel()
	if err := s.Storage.Put(storageCtx, key, config); err != nil {
		return 0, fmt.Errorf("%w: upload %s: %w", ErrStorage, key, err)
	}

	created, err := queries.CreateChannelVersion(ctx, sqldb.CreateChannelVersionParams{
		ChannelID:  channel.ID,
		Digest:     digest,
		StorageKey: key,
		SizeBytes:  int64(len(config)),
		CreatedAt:  channel.UpdatedAt,
		CreatedBy:  channel.UpdatedBy,
	})
	return int(created.Version), err
}

// ResponseError converts a service error to an API error. Unknown errors are returned unchanged.
func ResponseError(err error) error {
	switch {
	case errors.Is(err, ErrChannelNotFound):
		return responseError(fiber.StatusBadRequest, "Channel not found")
	case errors.Is(err, ErrVersionNotFound):
		return responseError(fiber.StatusNotFound, "Channel version not found")
	case errors.Is(err, ErrStorage):
		return responseError(fiber.StatusServiceUnavailable, "Channel version storage is unavailable. Please try again.")
	default:
		return err
	}
}

func responseError(code int, message string) error {
	response := gruenthttp.NewErrorResponse([]any{message})
	encoded, _ := response.MarshalJson()
	return fiber.NewError(code, string(encoded))
}

func lockChannel(ctx context.Context, queries *sqldb.Queries, spaceID, channelID string) (sqldb.AppChannel, error) {
	return inSpace(spaceID)(queries.LockChannel(ctx, channelID))
}

// inSpace reports channels of other spaces as missing, since requests are only authorized for one space.
func inSpace(spaceID string) func(sqldb.AppChannel, error) (sqldb.AppChannel, error) {
	return func(channel sqldb.AppChannel, err error) (sqldb.AppChannel, error) {
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && channel.SpaceID != spaceID) {
			return sqldb.AppChannel{}, ErrChannelNotFound
		}
		return channel, err
	}
}

// canonical re-encodes a configuration with sorted keys and no whitespace, so that equal configurations have
// equal digests regardless of how Postgres formats them.
func canonical(config []byte) ([]byte, error) {
	var value any
	if err := json.Unmarshal(config, &value); err != nil {
		return nil, fmt.Errorf("decode channel configuration: %w", err)
	}
	return json.Marshal(value)
}

// storageKey follows the layout of the controller's artifacts, e.g.
// "orgs/o1/spaces/s1/channels/c1/config/<sha256 hex>.json".
func storageKey(orgID, spaceID, channelID, digest string) string {
	return fmt.Sprintf("orgs/%s/spaces/%s/channels/%s/config/%s.json", orgID, spaceID, channelID, strings.TrimPrefix(digest, "sha256:"))
}

func versionFromRow(row sqldb.GetChannelVersionRow) Version {
	version := Version{
		Version:       int(row.Version),
		CreatedAt:     row.CreatedAt,
		CreatedBy:     row.CreatedBy,
		CreatedByName: row.CreatedByName,
	}
	if row.PublishedAt.Valid {
		version.PublishedAt = &row.PublishedAt.Time
	}
	return version
}

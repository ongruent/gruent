package testreports

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/http-api/config"
)

const maxReportBytes = 16 * 1024 * 1024

var (
	ErrNotFound = errors.New("test report not found")
	ErrTooLarge = errors.New("test report exceeds the supported size")
)

// Report describes a stored report without exposing its storage key.
type Report struct {
	RunID        string    `json:"runId"`
	LastModified time.Time `json:"lastModified"`
}

// Getter reads a single report artifact.
type Getter interface {
	Get(context.Context, string) ([]byte, error)
}

// Lister lists report artifacts under a storage prefix.
type Lister interface {
	List(context.Context, string) ([]Report, error)
}

// Store reads report artifacts from the configured S3-compatible bucket.
type Store struct {
	client *minio.Client
	bucket string
}

// New creates a report store from the HTTP API's artifact-storage configuration.
func New() (*Store, error) {
	if config.VaultConf == nil || config.VaultConf.ArtifactStorageEndpoint == "" || config.VaultConf.ArtifactStorageBucket == "" {
		return nil, errors.New("artifact storage is not configured")
	}
	client, err := minio.New(config.VaultConf.ArtifactStorageEndpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(config.VaultConf.ArtifactStorageAccessKeyID, config.VaultConf.ArtifactStorageSecretAccessKey, ""),
		Secure: config.VaultConf.ArtifactStorageUseSSL,
		Region: config.VaultConf.ArtifactStorageRegion,
	})
	if err != nil {
		return nil, fmt.Errorf("create artifact storage client: %w", err)
	}
	return &Store{client: client, bucket: config.VaultConf.ArtifactStorageBucket}, nil
}

// Get retrieves and size-limits a report artifact.
func (s *Store) Get(ctx context.Context, key string) ([]byte, error) {
	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, storageError(key, err)
	}
	defer object.Close()
	data, err := io.ReadAll(io.LimitReader(object, maxReportBytes+1))
	if err != nil {
		return nil, storageError(key, err)
	}
	if len(data) > maxReportBytes {
		return nil, ErrTooLarge
	}
	return data, nil
}

// List returns the channel's stored reports, newest first.
func (s *Store) List(ctx context.Context, prefix string) ([]Report, error) {
	reports := make([]Report, 0)
	for object := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: true}) {
		if object.Err != nil {
			return nil, fmt.Errorf("list test reports: %w", object.Err)
		}
		remainder := strings.TrimPrefix(object.Key, prefix)
		if !strings.HasSuffix(remainder, "/report.json") {
			continue
		}
		runID := strings.TrimSuffix(remainder, "/report.json")
		if runID == "" || strings.Contains(runID, "/") {
			continue
		}
		reports = append(reports, Report{RunID: runID, LastModified: object.LastModified})
	}
	sort.Slice(reports, func(i, j int) bool {
		if reports[i].LastModified.Equal(reports[j].LastModified) {
			return reports[i].RunID > reports[j].RunID
		}
		return reports[i].LastModified.After(reports[j].LastModified)
	})
	return reports, nil
}

// Prefix returns the storage prefix containing every report for a channel.
func Prefix(orgID, spaceID, channelID string) string {
	return fmt.Sprintf("orgs/%s/spaces/%s/channels/%s/test-runs/", orgID, spaceID, channelID)
}

// Key returns the deterministic storage key for a run report.
func Key(orgID, spaceID, channelID, runID string) string {
	return testrunner.ReportStorageKey(orgID, spaceID, channelID, runID)
}

func storageError(key string, err error) error {
	response := minio.ToErrorResponse(err)
	if response.Code == "NoSuchKey" {
		return fmt.Errorf("%s: %w", key, ErrNotFound)
	}
	return fmt.Errorf("read test report %s: %w", key, err)
}

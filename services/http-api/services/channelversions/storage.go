package channelversions

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/ongruent/gruent/services/http-api/config"
)

// Storage is file storage for configuration snapshots.
type Storage interface {
	Put(ctx context.Context, key string, data []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
}

type s3Storage struct {
	client *minio.Client
	bucket string
}

// newS3Storage uses the bucket that the controller uploads plans to.
func newS3Storage() (*s3Storage, error) {
	conf := config.VaultConf
	if conf == nil || conf.ArtifactStorageEndpoint == "" || conf.ArtifactStorageBucket == "" {
		return nil, errors.New("artifact storage is not configured")
	}
	client, err := minio.New(conf.ArtifactStorageEndpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(conf.ArtifactStorageAccessKeyID, conf.ArtifactStorageSecretAccessKey, ""),
		Secure: conf.ArtifactStorageUseSSL,
		Region: conf.ArtifactStorageRegion,
	})
	if err != nil {
		return nil, fmt.Errorf("create artifact storage client: %w", err)
	}
	return &s3Storage{client: client, bucket: conf.ArtifactStorageBucket}, nil
}

func (s *s3Storage) Put(ctx context.Context, key string, data []byte) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{
		ContentType: "application/json",
	})
	return err
}

func (s *s3Storage) Get(ctx context.Context, key string) ([]byte, error) {
	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer object.Close()
	return io.ReadAll(object)
}

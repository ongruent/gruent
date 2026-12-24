package reporting

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
)

// MinIOConfig configures an S3-compatible report store, such as MinIO locally or Amazon S3.
type MinIOConfig struct {
	Endpoint        string
	AccessKeyID     string
	SecretAccessKey string
	Bucket          string
	Region          string
	UseSSL          bool
}

type minioClient interface {
	BucketExists(context.Context, string) (bool, error)
	MakeBucket(context.Context, string, minio.MakeBucketOptions) error
	PutObject(context.Context, string, string, io.Reader, int64, minio.PutObjectOptions) (minio.UploadInfo, error)
}

// MinIOReporter stores versioned report JSON in an S3-compatible bucket.
type MinIOReporter struct {
	client minioClient
	bucket string
}

// NewMinIOReporter connects to the report bucket, creating it when necessary.
func NewMinIOReporter(ctx context.Context, config MinIOConfig) (*MinIOReporter, error) {
	if config.Endpoint == "" || config.Bucket == "" {
		return nil, fmt.Errorf("artifact storage endpoint and bucket are required")
	}
	client, err := minio.New(config.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(config.AccessKeyID, config.SecretAccessKey, ""),
		Secure: config.UseSSL,
		Region: config.Region,
	})
	if err != nil {
		return nil, fmt.Errorf("create artifact storage client: %w", err)
	}
	return newMinIOReporter(ctx, client, config)
}

func newMinIOReporter(ctx context.Context, client minioClient, config MinIOConfig) (*MinIOReporter, error) {
	exists, err := client.BucketExists(ctx, config.Bucket)
	if err != nil {
		return nil, fmt.Errorf("check artifact bucket %s: %w", config.Bucket, err)
	}
	if !exists {
		if err := client.MakeBucket(ctx, config.Bucket, minio.MakeBucketOptions{Region: config.Region}); err != nil {
			return nil, fmt.Errorf("create artifact bucket %s: %w", config.Bucket, err)
		}
	}
	return &MinIOReporter{client: client, bucket: config.Bucket}, nil
}

// Persist validates and uploads a report, then returns its stable storage reference.
func (r *MinIOReporter) Persist(ctx context.Context, report *testrunner.Report) (*testrunner.ReportRef, error) {
	encoded, err := testrunner.MarshalReport(report)
	if err != nil {
		return nil, fmt.Errorf("marshal report: %w", err)
	}
	run := report.GetRun()
	configuration := run.GetConfiguration()
	key := testrunner.ReportStorageKey(configuration.GetOrgId(), configuration.GetSpaceId(), configuration.GetChannelId(), run.GetRunId())
	if _, err := r.client.PutObject(ctx, r.bucket, key, bytes.NewReader(encoded), int64(len(encoded)), minio.PutObjectOptions{
		ContentType: "application/json",
	}); err != nil {
		return nil, fmt.Errorf("store report %s: %w", key, err)
	}
	return &testrunner.ReportRef{StorageKey: key, ReportVersion: testrunner.ReportAPIVersion}, nil
}

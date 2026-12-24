package testreports

import (
	"errors"
	"testing"

	"github.com/minio/minio-go/v7"
)

func TestStorageErrorClassifiesMissingObjects(t *testing.T) {
	err := storageError("report.json", minio.ErrorResponse{Code: "NoSuchKey"})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v; want ErrNotFound", err)
	}
}

func TestStorageErrorDoesNotClassifyMissingBucketAsMissingReport(t *testing.T) {
	err := storageError("report.json", minio.ErrorResponse{Code: "NoSuchBucket"})
	if errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v; want storage failure", err)
	}
}

package reporting

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/minio/minio-go/v7"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
)

type fakeMinIOClient struct {
	exists       bool
	existsErr    error
	makeErr      error
	putErr       error
	madeBucket   string
	madeRegion   string
	putBucket    string
	putKey       string
	putBody      []byte
	putOptions   minio.PutObjectOptions
	putCallCount int
}

func (f *fakeMinIOClient) BucketExists(context.Context, string) (bool, error) {
	return f.exists, f.existsErr
}

func (f *fakeMinIOClient) MakeBucket(_ context.Context, bucket string, options minio.MakeBucketOptions) error {
	f.madeBucket = bucket
	f.madeRegion = options.Region
	return f.makeErr
}

func (f *fakeMinIOClient) PutObject(_ context.Context, bucket, key string, reader io.Reader, _ int64, options minio.PutObjectOptions) (minio.UploadInfo, error) {
	f.putCallCount++
	f.putBucket = bucket
	f.putKey = key
	f.putOptions = options
	if f.putErr != nil {
		return minio.UploadInfo{}, f.putErr
	}
	body, err := io.ReadAll(reader)
	if err != nil {
		return minio.UploadInfo{}, err
	}
	f.putBody = body
	return minio.UploadInfo{}, nil
}

func validReport() *testrunner.Report {
	return testrunner.NewReport(&testrunner.Run{
		RunId: "run-1",
		Configuration: &testrunner.RunConfiguration{
			OrgId: "org-1", SpaceId: "space-1", ChannelId: "channel-1", PlannedInputs: 1,
		},
		Summary: &testrunner.ReportSummary{
			PlannedInputs: 1, ScheduledInputs: 1, AttemptedInputs: 1, AcceptedInputs: 1,
			HttpStatusCounts: map[uint32]uint64{202: 1},
		},
	})
}

func TestNewMinIOReporterCreatesMissingBucket(t *testing.T) {
	client := &fakeMinIOClient{}
	reporter, err := newMinIOReporter(context.Background(), client, MinIOConfig{Bucket: "reports", Region: "us-east-1"})
	if err != nil {
		t.Fatal(err)
	}
	if reporter.bucket != "reports" || client.madeBucket != "reports" || client.madeRegion != "us-east-1" {
		t.Fatalf("bucket was not initialized: reporter=%+v client=%+v", reporter, client)
	}

	existing := &fakeMinIOClient{exists: true}
	if _, err := newMinIOReporter(context.Background(), existing, MinIOConfig{Bucket: "reports"}); err != nil {
		t.Fatal(err)
	}
	if existing.madeBucket != "" {
		t.Fatalf("existing bucket was recreated: %q", existing.madeBucket)
	}
}

func TestNewMinIOReporterRequiresStorageLocation(t *testing.T) {
	for _, config := range []MinIOConfig{{Bucket: "reports"}, {Endpoint: "localhost:9000"}} {
		if _, err := NewMinIOReporter(context.Background(), config); err == nil {
			t.Fatalf("expected incomplete storage configuration to fail: %+v", config)
		}
	}
}

func TestMinIOReporterPersistsCanonicalJSON(t *testing.T) {
	client := &fakeMinIOClient{exists: true}
	reporter, err := newMinIOReporter(context.Background(), client, MinIOConfig{Bucket: "reports"})
	if err != nil {
		t.Fatal(err)
	}
	report := validReport()
	report.LatencyMs = &testrunner.LatencyMetrics{Count: 1, Mean: 12}
	report.Errors = []*testrunner.AggregatedError{{Code: "SUBMISSION_FAILED", Message: "connection refused", Count: 2}}
	reference, err := reporter.Persist(context.Background(), report)
	if err != nil {
		t.Fatal(err)
	}
	key := "orgs/org-1/spaces/space-1/channels/channel-1/test-runs/run-1/report.json"
	if reference.GetStorageKey() != key || reference.GetReportVersion() != testrunner.ReportAPIVersion {
		t.Fatalf("unexpected report reference: %+v", reference)
	}
	if client.putBucket != "reports" || client.putKey != key || client.putOptions.ContentType != "application/json" {
		t.Fatalf("unexpected object upload: bucket=%q key=%q options=%+v", client.putBucket, client.putKey, client.putOptions)
	}
	stored, err := testrunner.UnmarshalReport(client.putBody)
	if err != nil {
		t.Fatalf("stored report is invalid: %v", err)
	}
	if stored.GetRun().GetRunId() != "run-1" || stored.GetDownstreamValidationStatus() != testrunner.DownstreamValidationStatus_DOWNSTREAM_VALIDATION_STATUS_NOT_PERFORMED || len(stored.GetErrors()) != 1 {
		t.Fatalf("stored report lost run results: %+v", stored)
	}
}

func TestMinIOReporterRejectsInvalidReportBeforeUpload(t *testing.T) {
	client := &fakeMinIOClient{exists: true}
	reporter, err := newMinIOReporter(context.Background(), client, MinIOConfig{Bucket: "reports"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reporter.Persist(context.Background(), validReport()); err == nil {
		t.Fatal("expected invalid report to be rejected")
	}
	if client.putCallCount != 0 {
		t.Fatal("invalid report was uploaded")
	}
}

func TestMinIOReporterStorageErrors(t *testing.T) {
	if _, err := newMinIOReporter(context.Background(), &fakeMinIOClient{existsErr: errors.New("unavailable")}, MinIOConfig{Bucket: "reports"}); err == nil {
		t.Fatal("expected bucket check failure")
	}
	if _, err := newMinIOReporter(context.Background(), &fakeMinIOClient{makeErr: errors.New("denied")}, MinIOConfig{Bucket: "reports"}); err == nil {
		t.Fatal("expected bucket creation failure")
	}
	client := &fakeMinIOClient{exists: true, putErr: errors.New("denied")}
	reporter, err := newMinIOReporter(context.Background(), client, MinIOConfig{Bucket: "reports"})
	if err != nil {
		t.Fatal(err)
	}
	report := validReport()
	report.LatencyMs = &testrunner.LatencyMetrics{Count: 1}
	if _, err := reporter.Persist(context.Background(), report); err == nil {
		t.Fatal("expected upload failure")
	}
}

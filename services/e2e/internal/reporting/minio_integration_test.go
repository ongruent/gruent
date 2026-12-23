package reporting

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/ongruent/gruent/libs/protocols/testrunner"
)

type s3TestServer struct {
	mu       sync.Mutex
	bucket   bool
	object   []byte
	key      string
	metadata http.Header
}

func (s *s3TestServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case r.Method == http.MethodHead && r.URL.Path == "/reports/":
		if !s.bucket {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodPut && r.URL.Path == "/reports/":
		s.bucket = true
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodPut && s.bucket:
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if r.Header.Get("X-Amz-Content-Sha256") == "STREAMING-AWS4-HMAC-SHA256-PAYLOAD" {
			start := bytes.Index(body, []byte("\r\n"))
			end := bytes.LastIndex(body, []byte("\r\n0;chunk-signature="))
			if start < 0 || end < start {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			body = body[start+2 : end]
		}
		s.object = body
		s.key = r.URL.Path
		s.metadata = r.Header.Clone()
		w.Header().Set("ETag", "\"report-etag\"")
		w.WriteHeader(http.StatusOK)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func TestMinIOReporterOverS3HTTP(t *testing.T) {
	storage := &s3TestServer{}
	server := httptest.NewServer(storage)
	defer server.Close()
	reporter, err := NewMinIOReporter(context.Background(), MinIOConfig{
		Endpoint: strings.TrimPrefix(server.URL, "http://"), AccessKeyID: "minioadmin",
		SecretAccessKey: "minioadmin", Bucket: "reports", Region: "us-east-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	report := validReport()
	report.LatencyMs = &testrunner.LatencyMetrics{Count: 1, Mean: 12}
	reference, err := reporter.Persist(context.Background(), report)
	if err != nil {
		t.Fatal(err)
	}
	storage.mu.Lock()
	defer storage.mu.Unlock()
	if !storage.bucket || storage.key != "/reports/"+reference.GetStorageKey() {
		t.Fatalf("unexpected stored object: bucket=%v key=%q", storage.bucket, storage.key)
	}
	if storage.metadata.Get("Content-Type") != "application/json" {
		t.Fatalf("stored content type = %q", storage.metadata.Get("Content-Type"))
	}
	stored, err := testrunner.UnmarshalReport(storage.object)
	if err != nil {
		t.Fatalf("decode stored report: %v; body=%q; metadata=%v", err, storage.object, storage.metadata)
	}
	if stored.GetRun().GetRunId() != report.GetRun().GetRunId() {
		t.Fatalf("stored run ID = %q; want %q", stored.GetRun().GetRunId(), report.GetRun().GetRunId())
	}
}

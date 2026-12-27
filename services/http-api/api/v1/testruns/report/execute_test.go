package testrunsReport

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
	gruenthttp "github.com/ongruent/gruent/libs/http"
	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"github.com/ongruent/gruent/services/http-api/services/testreports"
	"go.opentelemetry.io/otel/trace"
)

type fakeGetter struct {
	data []byte
	err  error
	key  string
}

func (f *fakeGetter) Get(_ context.Context, key string) ([]byte, error) {
	f.key = key
	return f.data, f.err
}

func reportRequest() *gruenthttp.Request[Input] {
	return &gruenthttp.Request[Input]{
		Context: context.Background(), Span: trace.SpanFromContext(context.Background()),
		Input: Input{OrgId: "org-1", SpaceId: "space-1", ChannelId: "channel-1", RunId: "run-1"},
	}
}

func encodedReport(runID, orgID, spaceID, channelID string) []byte {
	data, err := testrunner.MarshalReport(&testrunner.Report{
		ApiVersion: testrunner.ReportAPIVersion,
		Kind:       testrunner.ReportKind,
		Run: &testrunner.Run{
			RunId:         runID,
			Configuration: &testrunner.RunConfiguration{OrgId: orgID, SpaceId: spaceID, ChannelId: channelID, PlannedInputs: 1},
			Summary:       &testrunner.ReportSummary{PlannedInputs: 1, ScheduledInputs: 1, AttemptedInputs: 1, AcceptedInputs: 1, HttpStatusCounts: map[uint32]uint64{200: 1}},
		},
		LatencyMs:                  &testrunner.LatencyMetrics{Count: 1},
		DownstreamValidationStatus: testrunner.DownstreamValidationStatus_DOWNSTREAM_VALIDATION_STATUS_NOT_PERFORMED,
	})
	if err != nil {
		panic(err)
	}
	return data
}

func TestExecuteWithReaderReturnsValidatedReport(t *testing.T) {
	reader := &fakeGetter{data: encodedReport("run-1", "org-1", "space-1", "channel-1")}
	output, err := executeWithReader(reportRequest(), reader)
	if err != nil {
		t.Fatal(err)
	}
	if reader.key != "orgs/org-1/spaces/space-1/channels/channel-1/test-runs/run-1/report.json" {
		t.Fatalf("unexpected key %q", reader.key)
	}
	var body struct {
		Run struct {
			RunID string `json:"runId"`
		} `json:"run"`
	}
	if err := json.Unmarshal(output.Report, &body); err != nil {
		t.Fatal(err)
	}
	if body.Run.RunID != "run-1" {
		t.Fatalf("unexpected report %s", output.Report)
	}
}

func TestExecuteWithReaderAcceptsZeroValuedReport(t *testing.T) {
	data, err := testrunner.MarshalReport(&testrunner.Report{
		ApiVersion: testrunner.ReportAPIVersion,
		Kind:       testrunner.ReportKind,
		Run: &testrunner.Run{
			RunId:         "run-1",
			Configuration: &testrunner.RunConfiguration{OrgId: "org-1", SpaceId: "space-1", ChannelId: "channel-1"},
			Summary:       &testrunner.ReportSummary{},
		},
		LatencyMs:                  &testrunner.LatencyMetrics{},
		DownstreamValidationStatus: testrunner.DownstreamValidationStatus_DOWNSTREAM_VALIDATION_STATUS_NOT_PERFORMED,
	})
	if err != nil {
		t.Fatal(err)
	}
	output, err := executeWithReader(reportRequest(), &fakeGetter{data: data})
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(output.Report, &body); err != nil {
		t.Fatal(err)
	}
}

func TestExecuteWithReaderRejectsMismatchedScope(t *testing.T) {
	reader := &fakeGetter{data: encodedReport("run-1", "org-2", "space-1", "channel-1")}
	_, err := executeWithReader(reportRequest(), reader)
	fiberError, ok := err.(*fiber.Error)
	if !ok || fiberError.Code != fiber.StatusNotFound {
		t.Fatalf("error = %v; want 404", err)
	}
}

func TestExecuteWithReaderRejectsMissingReport(t *testing.T) {
	_, err := executeWithReader(reportRequest(), &fakeGetter{err: testreports.ErrNotFound})
	fiberError, ok := err.(*fiber.Error)
	if !ok || fiberError.Code != fiber.StatusNotFound {
		t.Fatalf("error = %v; want 404", err)
	}
}

func TestExecuteWithReaderRejectsInvalidReport(t *testing.T) {
	_, err := executeWithReader(reportRequest(), &fakeGetter{data: []byte(`{}`)})
	fiberError, ok := err.(*fiber.Error)
	if !ok || fiberError.Code != fiber.StatusBadGateway {
		t.Fatalf("error = %v; want 502", err)
	}
}

func TestExecuteWithReaderHidesStorageFailures(t *testing.T) {
	expected := errors.New("storage key and backend details")
	_, err := executeWithReader(reportRequest(), &fakeGetter{err: expected})
	fiberError, ok := err.(*fiber.Error)
	if !ok || fiberError.Code != fiber.StatusBadGateway || strings.Contains(fiberError.Message, expected.Error()) {
		t.Fatalf("error = %v; want safe 502", err)
	}
}

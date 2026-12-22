package testrunner

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const testPlanFingerprint = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func validRequest() *StartRunRequest {
	return &StartRunRequest{
		RunId: "run-1", OrgId: "org-1", SpaceId: "space-1", ChannelId: "channel-1",
		PlanFingerprint: testPlanFingerprint,
		Payloads:        []*InputPayload{{Id: "warm", ContentType: "application/json", Body: []byte(`{"ok":true}`)}},
		Duration:        durationpb.New(60 * time.Second), MaxRequestsPerSecond: 10,
		LifecycleCurve: LifecycleCurve_LIFECYCLE_CURVE_LINEAR,
	}
}

func TestPlannedInputs(t *testing.T) {
	t.Parallel()
	got, err := PlannedInputs(time.Second-time.Nanosecond, 1, LifecycleCurve_LIFECYCLE_CURVE_SQUARE)
	if err != nil || got != 0 {
		t.Errorf("sub-second total = %d, %v; want 0", got, err)
	}
	got, err = PlannedInputs(time.Second, 1, LifecycleCurve_LIFECYCLE_CURVE_SQUARE)
	if err != nil || got != 1 {
		t.Errorf("one-second total = %d, %v; want 1", got, err)
	}
	tests := []struct {
		curve LifecycleCurve
		want  uint64
	}{
		{LifecycleCurve_LIFECYCLE_CURVE_SQUARE, 600},
		{LifecycleCurve_LIFECYCLE_CURVE_LINEAR, 330},
		{LifecycleCurve_LIFECYCLE_CURVE_EASE_IN, 240},
		{LifecycleCurve_LIFECYCLE_CURVE_EASE_OUT, 420},
	}
	for _, test := range tests {
		got, err := PlannedInputs(time.Minute, 10, test.curve)
		if err != nil || got != test.want {
			t.Errorf("PlannedInputs(%v) = %d, %v; want %d", test.curve, got, err, test.want)
		}
	}
	for _, curve := range []LifecycleCurve{
		LifecycleCurve_LIFECYCLE_CURVE_SQUARE,
		LifecycleCurve_LIFECYCLE_CURVE_LINEAR,
		LifecycleCurve_LIFECYCLE_CURVE_EASE_IN,
		LifecycleCurve_LIFECYCLE_CURVE_EASE_OUT,
	} {
		got, err := PlannedInputs(time.Minute, 1, curve)
		if err != nil || got != 60 {
			t.Errorf("one RPS %v = %d, %v; want 60", curve, got, err)
		}
	}
}

func TestRateAt(t *testing.T) {
	t.Parallel()
	if _, err := RateAt(LifecycleCurve_LIFECYCLE_CURVE_LINEAR, 10, math.NaN()); err == nil {
		t.Fatal("expected non-finite progress rejection")
	}
	for _, curve := range []LifecycleCurve{
		LifecycleCurve_LIFECYCLE_CURVE_LINEAR,
		LifecycleCurve_LIFECYCLE_CURVE_EASE_IN,
		LifecycleCurve_LIFECYCLE_CURVE_EASE_OUT,
	} {
		start, startErr := RateAt(curve, 10, 0)
		end, endErr := RateAt(curve, 10, 1)
		if startErr != nil || endErr != nil || start != 1 || end != 10 {
			t.Errorf("%v endpoints = %v, %v (%v, %v); want 1 and 10", curve, start, end, startErr, endErr)
		}
	}
}

func TestRequestValidation(t *testing.T) {
	t.Parallel()
	if err := validRequest().Validate(1000); err != nil {
		t.Fatalf("valid request: %v", err)
	}
	overCeiling := validRequest()
	overCeiling.MaxTotalInputs = 100
	if err := overCeiling.Validate(1000); err == nil || !strings.Contains(err.Error(), "planned inputs 330") {
		t.Fatalf("expected planned-input ceiling rejection, got %v", err)
	}
	tooLarge := validRequest()
	tooLarge.Payloads[0].Body = make([]byte, MaxPayloadBytes+1)
	if err := tooLarge.Validate(1000); err == nil {
		t.Fatal("expected oversized payload rejection")
	}
	duplicate := validRequest()
	duplicate.Payloads = append(duplicate.Payloads, duplicate.Payloads[0])
	if err := duplicate.Validate(1000); err == nil {
		t.Fatal("expected duplicate payload ID rejection")
	}
	badRevision := validRequest()
	badRevision.PlanFingerprint = "channel-updated-at"
	if err := badRevision.Validate(1000); err == nil {
		t.Fatal("expected mutable revision rejection")
	}
}

func TestResolveConfigurationOmitsBodies(t *testing.T) {
	t.Parallel()
	configuration, err := ResolveConfiguration(validRequest(), testPlanFingerprint, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if configuration.PlannedInputs != 330 || configuration.MaxTotalInputs != 1000 {
		t.Fatalf("unexpected resolved limits: %+v", configuration)
	}
	if len(configuration.Payloads) != 1 || configuration.Payloads[0].Sha256 != PayloadDigest([]byte(`{"ok":true}`)) {
		t.Fatalf("unexpected payload descriptor: %+v", configuration.Payloads)
	}
}

func TestResolveConfigurationRejectsRevisionDrift(t *testing.T) {
	t.Parallel()
	otherRevision := "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if _, err := ResolveConfiguration(validRequest(), otherRevision, 1000); err == nil {
		t.Fatal("expected revision drift rejection")
	}
}

func validReport() *Report {
	configuration, err := ResolveConfiguration(validRequest(), testPlanFingerprint, 1000)
	if err != nil {
		panic(err)
	}
	configuration.Duration = durationpb.New(time.Second)
	configuration.PlannedInputs = 1
	configuration.MaxRequestsPerSecond = 1
	configuration.LifecycleCurve = LifecycleCurve_LIFECYCLE_CURVE_SQUARE
	run := &Run{
		RunId: "run-1", Configuration: configuration, Status: RunStatus_RUN_STATUS_COMPLETED,
		CreatedAt: timestamppb.New(time.Unix(0, 0).UTC()),
		Summary: &ReportSummary{
			PlannedInputs: 1, ScheduledInputs: 1, AttemptedInputs: 1, AcceptedInputs: 1,
			HttpStatusCounts: map[uint32]uint64{202: 1},
		},
	}
	return NewReport(run)
}

func TestReportJSON(t *testing.T) {
	t.Parallel()
	report := validReport()
	report.Run.Summary.Elapsed = durationpb.New(1200 * time.Millisecond)
	report.Run.Summary.AchievedRequestsPerSecond = 0.8333333333333334
	report.Run.Summary.AcceptedRequestsPerSecond = 0.8333333333333334
	report.LatencyMs = &LatencyMetrics{Count: 1, Min: 12, Mean: 12, P50: 12, P90: 12, P95: 12, P99: 12, Max: 12}
	encoded, err := MarshalReport(report)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "ok") || strings.Contains(string(encoded), "body") {
		t.Fatalf("report retained raw payload data: %s", encoded)
	}
	var document struct {
		APIVersion string `json:"apiVersion"`
		Kind       string `json:"kind"`
		Run        struct {
			Configuration struct {
				PlanFingerprint string `json:"planFingerprint"`
			} `json:"configuration"`
			Summary json.RawMessage `json:"summary"`
		} `json:"run"`
		DownstreamValidationStatus string `json:"downstreamValidationStatus"`
	}
	if err := json.Unmarshal(encoded, &document); err != nil {
		t.Fatal(err)
	}
	if document.APIVersion != ReportAPIVersion || document.Kind != ReportKind ||
		document.Run.Configuration.PlanFingerprint != testPlanFingerprint ||
		document.DownstreamValidationStatus != DownstreamValidationStatus_DOWNSTREAM_VALIDATION_STATUS_NOT_PERFORMED.String() ||
		!strings.Contains(string(document.Run.Summary), `"httpStatusCounts"`) {
		t.Fatalf("unexpected report JSON envelope: %s", encoded)
	}
	decoded, err := UnmarshalReport(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Run.Configuration.Payloads[0].Sha256 != report.Run.Configuration.Payloads[0].Sha256 {
		t.Fatal("payload descriptor did not survive round trip")
	}
}

func TestReportBucketCounters(t *testing.T) {
	t.Parallel()
	report := validReport()
	report.LatencyMs = &LatencyMetrics{Count: 1}
	report.Buckets = []*TimeBucket{{
		Offset: durationpb.New(0), TargetRequestsPerSecond: 1,
		AttemptedInputs: 1, AcceptedInputs: 1,
		LatencyMs: &LatencyMetrics{Count: 1},
	}}
	if err := report.Validate(); err != nil {
		t.Fatalf("valid report buckets: %v", err)
	}
	report.Buckets[0].AttemptedInputs = 0
	report.Buckets[0].AcceptedInputs = 0
	report.Buckets[0].LatencyMs.Count = 0
	if err := report.Validate(); err == nil {
		t.Fatal("expected bucket summary mismatch rejection")
	}
}

func TestReportValidation(t *testing.T) {
	t.Parallel()
	report := validReport()
	report.LatencyMs = &LatencyMetrics{Count: 1}
	if err := report.Validate(); err != nil {
		t.Fatalf("valid report: %v", err)
	}
	report.Run.Summary.RejectedInputs = 1
	if err := report.Validate(); err == nil {
		t.Fatal("expected attempted-input invariant rejection")
	}
	report.Run.Summary.RejectedInputs = 0
	report.Run.Summary.HttpStatusCounts = map[uint32]uint64{500: 1}
	if err := report.Validate(); err == nil {
		t.Fatal("expected HTTP status classification rejection")
	}
}

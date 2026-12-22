// Package testrunner defines the duration-based channel test contract and report artifact.
package testrunner

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"regexp"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/durationpb"
)

const (
	// ReportAPIVersion identifies the report schema. Breaking changes require a new version.
	ReportAPIVersion = "gruent.com/v1"
	// ReportKind is the report artifact's "kind" field.
	ReportKind = "ChannelTestReport"
	// MaxPayloadBytes matches the external HTTP trigger's request-body limit.
	MaxPayloadBytes = 512 * 1024
	// MaxAggregatedErrors bounds report size when submissions fail repeatedly.
	MaxAggregatedErrors = 100
)

var planFingerprintPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// IsTerminal reports whether no further execution is expected for the status.
func (s RunStatus) IsTerminal() bool {
	switch s {
	case RunStatus_RUN_STATUS_COMPLETED, RunStatus_RUN_STATUS_FAILED,
		RunStatus_RUN_STATUS_CANCELLED, RunStatus_RUN_STATUS_INTERRUPTED:
		return true
	default:
		return false
	}
}

// RateAt returns the instantaneous request rate at normalized progress x. R is the configured
// maximum requests/second. Non-square curves start at one request/second.
func RateAt(curve LifecycleCurve, maximum, x float64) (float64, error) {
	if math.IsNaN(maximum) || math.IsInf(maximum, 0) || maximum < 1 {
		return 0, errors.New("maximum requests/second must be finite and at least 1")
	}
	if math.IsNaN(x) || math.IsInf(x, 0) || x < 0 || x > 1 {
		return 0, errors.New("normalized progress must be finite and between 0 and 1")
	}
	switch curve {
	case LifecycleCurve_LIFECYCLE_CURVE_SQUARE:
		return maximum, nil
	case LifecycleCurve_LIFECYCLE_CURVE_LINEAR:
		return 1 + (maximum-1)*x, nil
	case LifecycleCurve_LIFECYCLE_CURVE_EASE_IN:
		return 1 + (maximum-1)*x*x, nil
	case LifecycleCurve_LIFECYCLE_CURVE_EASE_OUT:
		return 1 + (maximum-1)*(2*x-x*x), nil
	default:
		return 0, errors.New("lifecycle curve is required")
	}
}

// PlannedInputs returns the discrete number of submissions in a complete run. Execution schedules
// input n when the curve's cumulative integral reaches n; flooring the integral at duration makes
// the last submission and total deterministic. Advancing by one floating-point ULP compensates for
// arithmetic rounding at exact integers without rounding genuinely smaller totals up.
func PlannedInputs(duration time.Duration, maximum float64, curve LifecycleCurve) (uint64, error) {
	if duration <= 0 {
		return 0, errors.New("duration must be positive")
	}
	if _, err := RateAt(curve, maximum, 0); err != nil {
		return 0, err
	}

	seconds := duration.Seconds()
	var meanRate float64
	switch curve {
	case LifecycleCurve_LIFECYCLE_CURVE_SQUARE:
		meanRate = maximum
	case LifecycleCurve_LIFECYCLE_CURVE_LINEAR:
		meanRate = (maximum + 1) / 2
	case LifecycleCurve_LIFECYCLE_CURVE_EASE_IN:
		meanRate = (maximum + 2) / 3
	case LifecycleCurve_LIFECYCLE_CURVE_EASE_OUT:
		meanRate = (2*maximum + 1) / 3
	}
	total := seconds * meanRate
	if math.IsInf(total, 0) || total > math.MaxUint64 {
		return 0, errors.New("planned inputs exceed the supported range")
	}
	return uint64(math.Floor(math.Nextafter(total, math.Inf(1)))), nil
}

// Validate checks the request against the service-wide total-input safety ceiling.
func (r *StartRunRequest) Validate(serviceMaxTotalInputs uint64) error {
	if r == nil {
		return errors.New("request is required")
	}
	if r.RunId == "" || r.OrgId == "" || r.SpaceId == "" || r.ChannelId == "" {
		return errors.New("run, organization, space, and channel IDs are required")
	}
	if r.PlanFingerprint != "" && !planFingerprintPattern.MatchString(r.PlanFingerprint) {
		return errors.New("plan fingerprint must be sha256 followed by 64 lowercase hexadecimal characters")
	}
	if len(r.Payloads) == 0 {
		return errors.New("at least one input payload is required")
	}
	ids := make(map[string]struct{}, len(r.Payloads))
	for _, payload := range r.Payloads {
		if payload == nil || payload.Id == "" || payload.ContentType == "" {
			return errors.New("each payload requires an ID and content type")
		}
		if _, exists := ids[payload.Id]; exists {
			return fmt.Errorf("payload ID %q is duplicated", payload.Id)
		}
		ids[payload.Id] = struct{}{}
		if len(payload.Body) > MaxPayloadBytes {
			return fmt.Errorf("payload %q exceeds the 512 KiB body limit", payload.Id)
		}
	}
	if r.Duration == nil || !r.Duration.IsValid() || r.Duration.AsDuration() <= 0 {
		return errors.New("a positive, valid duration is required")
	}
	planned, err := PlannedInputs(r.Duration.AsDuration(), r.MaxRequestsPerSecond, r.LifecycleCurve)
	if err != nil {
		return err
	}
	ceiling, err := EffectiveMaxTotalInputs(r.MaxTotalInputs, serviceMaxTotalInputs)
	if err != nil {
		return err
	}
	if planned > ceiling {
		return fmt.Errorf("planned inputs %d exceed the total-input ceiling %d", planned, ceiling)
	}
	return nil
}

// EffectiveMaxTotalInputs resolves a per-run ceiling against the mandatory service ceiling.
func EffectiveMaxTotalInputs(requested, service uint64) (uint64, error) {
	if service == 0 {
		return 0, errors.New("service total-input ceiling must be positive")
	}
	if requested == 0 {
		return service, nil
	}
	if requested > service {
		return 0, errors.New("per-run total-input ceiling exceeds the service ceiling")
	}
	return requested, nil
}

// ResolveConfiguration pins the plan fingerprint and converts raw payloads to non-sensitive descriptors.
// planFingerprint is required even when the request omitted it: the caller resolves the published revision.
func ResolveConfiguration(r *StartRunRequest, planFingerprint string, serviceMaxTotalInputs uint64) (*RunConfiguration, error) {
	if err := r.Validate(serviceMaxTotalInputs); err != nil {
		return nil, err
	}
	if !planFingerprintPattern.MatchString(planFingerprint) {
		return nil, errors.New("resolved plan fingerprint must be an immutable sha256 digest")
	}
	if r.PlanFingerprint != "" && r.PlanFingerprint != planFingerprint {
		return nil, errors.New("resolved plan fingerprint differs from the requested fingerprint")
	}
	ceiling, _ := EffectiveMaxTotalInputs(r.MaxTotalInputs, serviceMaxTotalInputs)
	planned, _ := PlannedInputs(r.Duration.AsDuration(), r.MaxRequestsPerSecond, r.LifecycleCurve)
	descriptors := make([]*PayloadDescriptor, 0, len(r.Payloads))
	for _, payload := range r.Payloads {
		descriptors = append(descriptors, &PayloadDescriptor{
			Id:          payload.Id,
			ContentType: payload.ContentType,
			SizeBytes:   uint64(len(payload.Body)),
			Sha256:      PayloadDigest(payload.Body),
		})
	}
	return &RunConfiguration{
		OrgId:                r.OrgId,
		SpaceId:              r.SpaceId,
		ChannelId:            r.ChannelId,
		PlanFingerprint:      planFingerprint,
		Payloads:             descriptors,
		Duration:             durationpb.New(r.Duration.AsDuration()),
		MaxRequestsPerSecond: r.MaxRequestsPerSecond,
		LifecycleCurve:       r.LifecycleCurve,
		MaxTotalInputs:       ceiling,
		PlannedInputs:        planned,
	}, nil
}

// ReportStorageKey returns the object key for a run's report. It is a reference, not a public URL.
func ReportStorageKey(orgID, spaceID, channelID, runID string) string {
	return fmt.Sprintf("orgs/%s/spaces/%s/channels/%s/test-runs/%s/report.json", orgID, spaceID, channelID, runID)
}

// NewReport creates a v1 report with downstream validation explicitly excluded.
func NewReport(run *Run) *Report {
	return &Report{
		ApiVersion:                 ReportAPIVersion,
		Kind:                       ReportKind,
		Run:                        run,
		DownstreamValidationStatus: DownstreamValidationStatus_DOWNSTREAM_VALIDATION_STATUS_NOT_PERFORMED,
	}
}

// Validate checks the report envelope and counter invariants.
func (r *Report) Validate() error {
	if r == nil || r.ApiVersion != ReportAPIVersion || r.Kind != ReportKind {
		return errors.New("report requires apiVersion gruent.com/v1 and kind ChannelTestReport")
	}
	if r.Run == nil || r.Run.Configuration == nil || r.Run.Summary == nil {
		return errors.New("report requires a run, resolved configuration, and summary")
	}
	if r.DownstreamValidationStatus != DownstreamValidationStatus_DOWNSTREAM_VALIDATION_STATUS_NOT_PERFORMED {
		return errors.New("v1 reports must mark downstream validation as not performed")
	}
	s := r.Run.Summary
	if s.PlannedInputs != r.Run.Configuration.PlannedInputs {
		return errors.New("summary and configuration planned inputs differ")
	}
	if s.AttemptedInputs != s.AcceptedInputs+s.RejectedInputs+s.SubmissionErrors {
		return errors.New("attempted inputs must equal accepted, rejected, and submission errors")
	}
	if s.ScheduledInputs > s.PlannedInputs || s.AttemptedInputs > s.ScheduledInputs {
		return errors.New("attempted inputs cannot exceed scheduled or planned inputs")
	}
	if r.LatencyMs == nil || r.LatencyMs.Count != s.AttemptedInputs {
		return errors.New("latency count must equal attempted inputs")
	}
	if len(r.Errors) > MaxAggregatedErrors {
		return fmt.Errorf("report contains more than %d aggregated errors", MaxAggregatedErrors)
	}
	var acceptedResponses, rejectedResponses uint64
	for statusCode, count := range s.HttpStatusCounts {
		if statusCode < 100 || statusCode > 599 {
			return errors.New("HTTP status counts contain an invalid status code")
		}
		if statusCode >= 200 && statusCode < 300 {
			acceptedResponses += count
		} else {
			rejectedResponses += count
		}
	}
	if acceptedResponses != s.AcceptedInputs || rejectedResponses != s.RejectedInputs {
		return errors.New("HTTP status counts must match accepted (2xx) and rejected (non-2xx) inputs")
	}
	var bucketAttempts, bucketAccepted, bucketRejected, bucketErrors, bucketLatencyCount uint64
	for _, bucket := range r.Buckets {
		if bucket == nil || bucket.AttemptedInputs != bucket.AcceptedInputs+bucket.RejectedInputs+bucket.SubmissionErrors {
			return errors.New("each bucket must preserve the attempted-input invariant")
		}
		if bucket.LatencyMs == nil || bucket.LatencyMs.Count != bucket.AttemptedInputs {
			return errors.New("each bucket's latency count must equal its attempted inputs")
		}
		bucketAttempts += bucket.AttemptedInputs
		bucketAccepted += bucket.AcceptedInputs
		bucketRejected += bucket.RejectedInputs
		bucketErrors += bucket.SubmissionErrors
		bucketLatencyCount += bucket.LatencyMs.Count
	}
	if len(r.Buckets) > 0 && (bucketAttempts != s.AttemptedInputs || bucketAccepted != s.AcceptedInputs ||
		bucketRejected != s.RejectedInputs || bucketErrors != s.SubmissionErrors || bucketLatencyCount != r.LatencyMs.Count) {
		return errors.New("bucket counters must sum to the report summary")
	}
	return nil
}

// MarshalReport validates and encodes the versioned protojson representation.
func MarshalReport(report *Report) ([]byte, error) {
	if err := report.Validate(); err != nil {
		return nil, err
	}
	return (protojson.MarshalOptions{Multiline: true, Indent: "  "}).Marshal(report)
}

// UnmarshalReport decodes and validates a report, rejecting unknown fields from incompatible schemas.
func UnmarshalReport(data []byte) (*Report, error) {
	report := &Report{}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(data, report); err != nil {
		return nil, err
	}
	if err := report.Validate(); err != nil {
		return nil, err
	}
	return report, nil
}

// PayloadDigest returns the descriptor digest for a raw payload.
func PayloadDigest(body []byte) string {
	digest := sha256.Sum256(body)
	return fmt.Sprintf("sha256:%x", digest)
}

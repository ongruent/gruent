package execution

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type latencyStats struct {
	samples []float64
	total   float64
	min     float64
	max     float64
}

func (s *latencyStats) add(milliseconds float64) {
	if len(s.samples) == 0 || milliseconds < s.min {
		s.min = milliseconds
	}
	if milliseconds > s.max {
		s.max = milliseconds
	}
	s.samples = append(s.samples, milliseconds)
	s.total += milliseconds
}

func (s *latencyStats) proto() *testrunner.LatencyMetrics {
	if s == nil || len(s.samples) == 0 {
		return &testrunner.LatencyMetrics{}
	}
	sorted := append([]float64(nil), s.samples...)
	sort.Float64s(sorted)
	percentile := func(fraction float64) float64 {
		index := int(float64(len(sorted)-1) * fraction)
		return sorted[index]
	}
	return &testrunner.LatencyMetrics{
		Count: uint64(len(sorted)), Min: s.min, Mean: s.total / float64(len(sorted)),
		P50: percentile(0.5), P90: percentile(0.9), P95: percentile(0.95), P99: percentile(0.99), Max: s.max,
	}
}

type measurements struct {
	mu            sync.Mutex
	configuration *testrunner.RunConfiguration
	startedAt     time.Time
	now           func() time.Time
	scheduled     uint64
	attempted     uint64
	accepted      uint64
	rejected      uint64
	errors        uint64
	statusCounts  map[uint32]uint64
	latency       latencyStats
	buckets       []*testrunner.TimeBucket
	bucketLatency map[int]*latencyStats
	aggregated    map[string]*testrunner.AggregatedError
}

func newMeasurements(configuration *testrunner.RunConfiguration, startedAt time.Time, now func() time.Time) *measurements {
	bucketCount := int(configuration.GetDuration().AsDuration()/time.Second) + 1
	m := &measurements{
		configuration: configuration, startedAt: startedAt, now: now,
		statusCounts: make(map[uint32]uint64), bucketLatency: make(map[int]*latencyStats),
		aggregated: make(map[string]*testrunner.AggregatedError),
	}
	for index := range bucketCount {
		target, _ := testrunner.RateAt(configuration.GetLifecycleCurve(), configuration.GetMaxRequestsPerSecond(), (float64(index)+0.5)/float64(bucketCount))
		m.buckets = append(m.buckets, &testrunner.TimeBucket{
			Offset: durationpb.New(time.Duration(index) * time.Second), TargetRequestsPerSecond: target,
			LatencyMs: &testrunner.LatencyMetrics{},
		})
	}
	return m
}

func (m *measurements) dispatch(offset time.Duration) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.scheduled++
	index := int(offset / time.Second)
	if index >= len(m.buckets) {
		index = len(m.buckets) - 1
	}
	return index
}

func (m *measurements) start() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.attempted++
}

func (m *measurements) finish(bucket int, status int, latency time.Duration, code, message string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.latency.add(float64(latency) / float64(time.Millisecond))
	if m.bucketLatency[bucket] == nil {
		m.bucketLatency[bucket] = &latencyStats{}
	}
	m.bucketLatency[bucket].add(float64(latency) / float64(time.Millisecond))
	m.buckets[bucket].AttemptedInputs++
	if status > 0 {
		m.statusCounts[uint32(status)]++
	}
	switch {
	case status >= 200 && status < 300:
		m.accepted++
		m.buckets[bucket].AcceptedInputs++
	case status > 0:
		m.rejected++
		m.buckets[bucket].RejectedInputs++
	default:
		m.errors++
		m.buckets[bucket].SubmissionErrors++
	}
	if code == "" {
		return
	}
	key := code + "\x00" + message
	now := m.now().UTC()
	if existing := m.aggregated[key]; existing != nil {
		existing.Count++
		existing.LastOccurredAt = timestamppb.New(now)
		return
	}
	if len(m.aggregated) >= testrunner.MaxAggregatedErrors {
		code = "SUBMISSION_ERRORS_AGGREGATED"
		message = fmt.Sprintf("additional submission errors aggregated after %d distinct errors", testrunner.MaxAggregatedErrors)
		key = code + "\x00" + message
		if existing := m.aggregated[key]; existing != nil {
			existing.Count++
			existing.LastOccurredAt = timestamppb.New(now)
			return
		}
	}
	m.aggregated[key] = &testrunner.AggregatedError{Code: code, Message: message, Count: 1, FirstOccurredAt: timestamppb.New(now), LastOccurredAt: timestamppb.New(now)}
}

func (m *measurements) summary() *testrunner.ReportSummary {
	m.mu.Lock()
	defer m.mu.Unlock()
	elapsed := m.now().Sub(m.startedAt)
	if elapsed < 0 {
		elapsed = 0
	}
	seconds := elapsed.Seconds()
	summary := &testrunner.ReportSummary{
		PlannedInputs: m.configuration.GetPlannedInputs(), ScheduledInputs: m.scheduled,
		AttemptedInputs: m.attempted, AcceptedInputs: m.accepted, RejectedInputs: m.rejected,
		SubmissionErrors: m.errors, Elapsed: durationpb.New(elapsed), HttpStatusCounts: make(map[uint32]uint64, len(m.statusCounts)),
	}
	if seconds > 0 {
		summary.AchievedRequestsPerSecond = float64(m.attempted) / seconds
		summary.AcceptedRequestsPerSecond = float64(m.accepted) / seconds
	}
	for status, count := range m.statusCounts {
		summary.HttpStatusCounts[status] = count
	}
	return summary
}

func (m *measurements) result() *ExecutionResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	lastBucket := -1
	for index, bucket := range m.buckets {
		bucket.LatencyMs = m.bucketLatency[index].proto()
		if bucket.AttemptedInputs > 0 {
			lastBucket = index
		}
	}
	keys := make([]string, 0, len(m.aggregated))
	for key := range m.aggregated {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := &ExecutionResult{LatencyMs: m.latency.proto()}
	for _, key := range keys {
		result.Errors = append(result.Errors, m.aggregated[key])
	}
	result.Buckets = append([]*testrunner.TimeBucket(nil), m.buckets[:lastBucket+1]...)
	return result
}

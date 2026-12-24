package execution

import (
	"fmt"
	"testing"
	"time"

	"github.com/ongruent/gruent/libs/protocols/testrunner"
	"google.golang.org/protobuf/types/known/durationpb"
)

func TestAggregatedErrorsStayWithinReportLimit(t *testing.T) {
	configuration := &testrunner.RunConfiguration{
		Duration: durationpb.New(time.Second), MaxRequestsPerSecond: 1,
		LifecycleCurve: testrunner.LifecycleCurve_LIFECYCLE_CURVE_SQUARE,
	}
	measurements := newMeasurements(configuration, time.Now(), time.Now)
	for index := 0; index < testrunner.MaxAggregatedErrors+2; index++ {
		measurements.finish(0, 0, time.Millisecond, fmt.Sprintf("ERROR_%d", index), "unique error")
	}
	result := measurements.result()
	if len(result.Errors) != testrunner.MaxAggregatedErrors {
		t.Fatalf("aggregated errors = %d; want %d", len(result.Errors), testrunner.MaxAggregatedErrors)
	}
	var occurrences uint64
	var overflow *testrunner.AggregatedError
	for _, aggregated := range result.Errors {
		occurrences += aggregated.GetCount()
		if aggregated.GetCode() == "SUBMISSION_ERRORS_AGGREGATED" {
			overflow = aggregated
		}
	}
	if occurrences != testrunner.MaxAggregatedErrors+2 || overflow == nil || overflow.GetCount() != 3 {
		t.Fatalf("submission errors were lost: occurrences=%d overflow=%+v", occurrences, overflow)
	}
}

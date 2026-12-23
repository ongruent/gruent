package execution

import (
	"math"
	"testing"
	"time"

	"github.com/ongruent/gruent/libs/protocols/testrunner"
)

func TestPlannedOffsetsSquare(t *testing.T) {
	offsets, err := plannedOffsets(time.Second, 4, testrunner.LifecycleCurve_LIFECYCLE_CURVE_SQUARE, 4)
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{250 * time.Millisecond, 500 * time.Millisecond, 750 * time.Millisecond, time.Second}
	for index := range want {
		if offsets[index] != want[index] {
			t.Errorf("offset %d = %v; want %v", index, offsets[index], want[index])
		}
	}
}

func TestInverseCumulativeMatchesEveryCurve(t *testing.T) {
	curves := []testrunner.LifecycleCurve{
		testrunner.LifecycleCurve_LIFECYCLE_CURVE_SQUARE,
		testrunner.LifecycleCurve_LIFECYCLE_CURVE_LINEAR,
		testrunner.LifecycleCurve_LIFECYCLE_CURVE_EASE_IN,
		testrunner.LifecycleCurve_LIFECYCLE_CURVE_EASE_OUT,
	}
	for _, curve := range curves {
		for _, maximum := range []float64{1, 4, 10000} {
			total := cumulative(1, maximum, curve)
			for _, fraction := range []float64{0, 0.01, 0.25, 0.5, 0.9, 1} {
				x, err := inverseCumulative(fraction, maximum, curve)
				if err != nil {
					t.Fatal(err)
				}
				if math.Abs(cumulative(x, maximum, curve)/total-fraction) > 1e-10 {
					t.Errorf("%v maximum %v fraction %v: x=%v normalized cumulative=%v", curve, maximum, fraction, x, cumulative(x, maximum, curve)/total)
				}
			}
		}
	}
}

func TestPlannedOffsetsAreMonotonicAndBounded(t *testing.T) {
	for _, curve := range []testrunner.LifecycleCurve{
		testrunner.LifecycleCurve_LIFECYCLE_CURVE_LINEAR,
		testrunner.LifecycleCurve_LIFECYCLE_CURVE_EASE_IN,
		testrunner.LifecycleCurve_LIFECYCLE_CURVE_EASE_OUT,
	} {
		planned, err := testrunner.PlannedInputs(2*time.Second, 5, curve)
		if err != nil {
			t.Fatal(err)
		}
		offsets, err := plannedOffsets(2*time.Second, 5, curve, planned)
		if err != nil {
			t.Fatal(err)
		}
		for index, offset := range offsets {
			if offset < 0 || offset > 2*time.Second || (index > 0 && offset < offsets[index-1]) {
				t.Fatalf("%v offset %d = %v in %v", curve, index, offset, offsets)
			}
		}
	}
}

// Package execution schedules rate-controlled inputs and measures their HTTP submissions.
package execution

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/ongruent/gruent/libs/protocols/testrunner"
)

// plannedOffsets solves the inverse cumulative integral for each input. This keeps dispatch times
// independent of response durations and gives each lifecycle curve its exact configured shape.
func plannedOffsets(duration time.Duration, maximum float64, curve testrunner.LifecycleCurve, count uint64) ([]time.Duration, error) {
	if duration <= 0 {
		return nil, errors.New("duration must be positive")
	}
	if _, err := testrunner.RateAt(curve, maximum, 0); err != nil {
		return nil, err
	}
	if count > uint64(math.MaxInt) {
		return nil, errors.New("too many planned inputs")
	}
	mean, err := meanRate(maximum, curve)
	if err != nil {
		return nil, err
	}
	offsets := make([]time.Duration, 0, int(count))
	for input := uint64(1); input <= count; input++ {
		fraction, err := inverseCumulative(float64(input)/(duration.Seconds()*mean), maximum, curve)
		if err != nil {
			return nil, fmt.Errorf("schedule input %d: %w", input, err)
		}
		offsets = append(offsets, time.Duration(math.Round(float64(duration)*fraction)))
	}
	return offsets, nil
}

func meanRate(maximum float64, curve testrunner.LifecycleCurve) (float64, error) {
	switch curve {
	case testrunner.LifecycleCurve_LIFECYCLE_CURVE_SQUARE:
		return maximum, nil
	case testrunner.LifecycleCurve_LIFECYCLE_CURVE_LINEAR:
		return (maximum + 1) / 2, nil
	case testrunner.LifecycleCurve_LIFECYCLE_CURVE_EASE_IN:
		return (maximum + 2) / 3, nil
	case testrunner.LifecycleCurve_LIFECYCLE_CURVE_EASE_OUT:
		return (2*maximum + 1) / 3, nil
	default:
		return 0, errors.New("lifecycle curve is required")
	}
}

// inverseCumulative returns x where the curve's normalized cumulative integral equals fraction.
// fraction is the proportion of the complete run's planned input count, not a raw request count.
func inverseCumulative(fraction, maximum float64, curve testrunner.LifecycleCurve) (float64, error) {
	if math.IsNaN(fraction) || math.IsInf(fraction, 0) || fraction < 0 || fraction > 1 {
		return 0, errors.New("cumulative progress must be finite and between 0 and 1")
	}
	var x float64
	target := fraction * cumulative(1, maximum, curve)
	switch {
	case maximum == 1 || curve == testrunner.LifecycleCurve_LIFECYCLE_CURVE_SQUARE:
		x = fraction
	case curve == testrunner.LifecycleCurve_LIFECYCLE_CURVE_LINEAR:
		// x + (R-1)x²/2 = fraction.
		a := (maximum - 1) / 2
		x = 2 * target / (1 + math.Sqrt(1+4*a*target))
	case curve == testrunner.LifecycleCurve_LIFECYCLE_CURVE_EASE_IN:
		// x + (R-1)x³/3 = fraction. Newton's method converges monotonically from x=1.
		x = inverseMonotonic(target, maximum, curve, 1)
	case curve == testrunner.LifecycleCurve_LIFECYCLE_CURVE_EASE_OUT:
		// x + (R-1)(x²-x³/3) = fraction. Newton's method converges monotonically from x=0.
		x = inverseMonotonic(target, maximum, curve, 0)
	default:
		return 0, errors.New("lifecycle curve is required")
	}
	return math.Max(0, math.Min(1, x)), nil
}

func inverseMonotonic(fraction, maximum float64, curve testrunner.LifecycleCurve, initial float64) float64 {
	x := initial
	for range 32 {
		rate, _ := testrunner.RateAt(curve, maximum, x)
		value := cumulative(x, maximum, curve)
		next := math.Max(0, math.Min(1, x-(value-fraction)/rate))
		if next == x || math.Abs(value-fraction) <= 1e-15 {
			return next
		}
		x = next
	}
	return x
}

func cumulative(x, maximum float64, curve testrunner.LifecycleCurve) float64 {
	switch curve {
	case testrunner.LifecycleCurve_LIFECYCLE_CURVE_LINEAR:
		return x + (maximum-1)*x*x/2
	case testrunner.LifecycleCurve_LIFECYCLE_CURVE_EASE_IN:
		return x + (maximum-1)*x*x*x/3
	case testrunner.LifecycleCurve_LIFECYCLE_CURVE_EASE_OUT:
		return x + (maximum-1)*(x*x-x*x*x/3)
	default:
		return maximum * x
	}
}

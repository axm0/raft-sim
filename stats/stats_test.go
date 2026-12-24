package stats

import (
	"math"
	"testing"
)

func near(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 5e-4 {
		t.Errorf("%s = %.5f, want %.5f", what, got, want)
	}
}

func TestKnownValues(t *testing.T) {
	near(t, "Fisher 3/4 v 1/4", FisherGreater(3, 4, 1, 4), 0.24286) // Fisher's tea test
	near(t, "Fisher 10 v 0", FisherGreater(10, 1000, 0, 1000), 0.00096)
	near(t, "Fisher 0 v 0", FisherGreater(0, 10, 0, 10), 1)
	lo, hi := Wilson(9, 20)
	near(t, "Wilson low", lo, 0.2582)
	near(t, "Wilson high", hi, 0.6579)
	near(t, "median", Median([]float64{4, 1, 3, 2}), 2.5)
}

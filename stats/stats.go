// Package stats has the few statistics the report needs.
package stats

import (
	"math"
	"math/rand/v2"
	"slices"
)

func logChoose(n, k int) float64 {
	a, _ := math.Lgamma(float64(n + 1))
	b, _ := math.Lgamma(float64(k + 1))
	c, _ := math.Lgamma(float64(n - k + 1))
	return a - b - c
}

// FisherGreater is the one-sided Fisher exact p-value for x1 of n1 being a
// higher rate than x2 of n2.
func FisherGreater(x1, n1, x2, n2 int) float64 {
	k, p := x1+x2, 0.0
	for x := x1; x <= min(k, n1); x++ {
		if k-x <= n2 {
			p += math.Exp(logChoose(n1, x) + logChoose(n2, k-x) - logChoose(n1+n2, k))
		}
	}
	return min(p, 1)
}

// Wilson is the 95% Wilson score interval for x successes in n trials.
func Wilson(x, n int) (lo, hi float64) {
	if n == 0 {
		return 0, 1
	}
	const z = 1.959964
	p, m := float64(x)/float64(n), float64(n)
	mid := (p + z*z/(2*m)) / (1 + z*z/m)
	half := z / (1 + z*z/m) * math.Sqrt(p*(1-p)/m+z*z/(4*m*m))
	return max(0, mid-half), min(1, mid+half)
}

// Bootstrap is the 95% percentile interval of the mean of xs, resampling xs.
func Bootstrap(xs []float64, seed uint64) (lo, hi float64) {
	if len(xs) == 0 {
		return 0, 0
	}
	r := rand.New(rand.NewPCG(seed, 0))
	means := make([]float64, 10000)
	for i := range means {
		for range xs {
			means[i] += xs[r.IntN(len(xs))]
		}
		means[i] /= float64(len(xs))
	}
	slices.Sort(means)
	return means[250], means[9749]
}

// Median returns the middle value of xs, which it sorts.
func Median(xs []float64) float64 {
	if len(xs) == 0 {
		return math.NaN()
	}
	slices.Sort(xs)
	if n := len(xs); n%2 == 0 {
		return (xs[n/2-1] + xs[n/2]) / 2
	}
	return xs[len(xs)/2]
}

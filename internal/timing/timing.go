// Package timing holds the paired-ratio rule every Tartarus timing test uses
// (CP 5.10, CP 7.15a) and the rule that keeps timing tests in their own
// invocation.
//
// The rule: bench the old and the new code in alternating rounds of one
// session, take each side's median, and pass when old/new >= 1 - noise,
// where noise is the larger A/A spread ((max-min)/min) of the two sides.
// CP 7.15a adds a ceiling on that spread: above it the host was too busy for
// the window to mean anything, so the verdict is Inconclusive (retry once,
// then report it; never a pass, never a wider window).
package timing

import (
	"flag"
	"fmt"
	"slices"
	"strings"
)

// AASpreadCeiling is the largest A/A spread a pass may rest on (5%).
const AASpreadCeiling = 0.05

// InconclusiveMessage is what a timing test reports when the spread stayed
// above the ceiling after its one retry.
const InconclusiveMessage = "timing inconclusive: host too busy, rerun the timing set when quiet (make test-timing)"

// Verdict is the outcome of one paired comparison.
type Verdict int

const (
	Pass Verdict = iota
	Fail
	Inconclusive
)

func (v Verdict) String() string {
	return [...]string{"pass", "fail", "inconclusive"}[v]
}

// Result is a judged comparison: Ratio is old/new (above 1 means the new
// code is faster, for samples where lower is better), Noise the larger A/A
// spread.
type Result struct {
	Ratio, Noise float64
	Verdict      Verdict
}

func (r Result) String() string {
	return fmt.Sprintf("%.4fx, A/A spread %.2f%% (ceiling %.0f%%): %s", r.Ratio, 100*r.Noise, 100*AASpreadCeiling, r.Verdict)
}

// Median is the middle sample (the upper middle for an even count).
func Median(s []float64) float64 {
	s = slices.Clone(s)
	slices.Sort(s)
	return s[len(s)/2]
}

// Spread is (max-min)/min.
func Spread(s []float64) float64 {
	return (slices.Max(s) - slices.Min(s)) / slices.Min(s)
}

// Judge applies the paired rule to samples where lower is better (cycles,
// ticks, nanoseconds). A ratio below the window fails whatever the noise;
// a pass needs the noise at or under the ceiling.
func Judge(old, cur []float64) Result {
	r := Result{Ratio: Median(old) / Median(cur), Noise: max(Spread(old), Spread(cur))}
	switch {
	case r.Ratio < 1.0-r.Noise:
		r.Verdict = Fail
	case r.Noise > AASpreadCeiling:
		r.Verdict = Inconclusive
	default:
		r.Verdict = Pass
	}
	return r
}

// JudgeWithRetry measures with sample, judges, and measures once more when
// the first verdict is Inconclusive.
func JudgeWithRetry(sample func() (old, cur []float64)) (Result, int) {
	r := Judge(sample())
	if r.Verdict != Inconclusive {
		return r, 1
	}
	return Judge(sample()), 2
}

// Selected reports whether this test binary's -run pattern names the timing
// test, every part of it (a test and its subtest, as in
// -run '^TestX$/^bench$'). CP 7.15a: a timed test runs only in its own
// invocation (make test-timing), never beside other packages' containers in
// go test ./...
func Selected(names ...string) bool {
	f := flag.Lookup("test.run")
	if f == nil || len(names) == 0 {
		return false
	}
	for _, n := range names {
		if !strings.Contains(f.Value.String(), n) {
			return false
		}
	}
	return true
}

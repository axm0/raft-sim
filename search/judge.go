package search

import (
	"slices"

	"raftsim/build"
	"raftsim/stats"
)

// strata are the groups of seeds in which signatures are compared. Upstream has
// open bugs that fail often and look alike, and each needs one feature. Leaving
// out the seeds that use the feature leaves out the bug, on both sides.
var strata = []struct {
	Name string
	Not  []string
}{
	{"all seeds", nil},
	{"no pipeline", []string{"pipeline"}},
	{"no membership", []string{"membership"}},
	{"no transfer", []string{"transfer"}},
	{"no snapshots", []string{"snapshots"}},
	{"none of them", []string{"pipeline", "membership", "transfer"}},
}

// Alpha is the significance level for one signature over all seeds. The other
// strata share a second Alpha.
const Alpha = 0.001

func alpha(stratum int) float64 {
	if stratum == 0 {
		return Alpha
	}
	return Alpha / float64(len(strata)-1)
}

func (s Seed) in(not []string) bool {
	for _, t := range not {
		if slices.Contains(s.Tags, t) {
			return false
		}
	}
	return true
}

// Finding compares one signature before and after a fix.
type Finding struct {
	Signature, Stratum string
	Before, BeforeN    int
	After, AfterN      int
	P                  float64
	First              []float64 // seeds tried up to the first failing one, per repetition; all if none
	CPU                []float64 // the same in CPU seconds
	Hits               int       // repetitions with a failing seed
	Seed               uint64    // first failing seed
	Hash               string
}

// Verdict is the judgement on one bug by one tool.
type Verdict struct {
	Bug   Bug
	Tool  build.Mode
	Seeds [2]int
	Lost  [2]int
	// Best is the detection found earliest, if any.
	Best *Finding
	// AllSeeds is true when the detection holds without leaving out any seeds.
	AllSeeds bool
	// Weak failed before and never after, but too rarely. Drop fails after the
	// fix as well, but significantly less often.
	Weak, Drop *Finding
	Missing    bool // no results: the version did not build
}

func (v Verdict) Detected() bool { return v.Best != nil }

// Judge applies the rule of PLAN.md. other is "after", or "control".
func Judge(dir string, bug Bug, tool build.Mode, other string, reps int) Verdict {
	v := Verdict{Bug: bug, Tool: tool}
	var runs [2][][]Seed
	for i, side := range []string{"before", other} {
		for r := range reps {
			s, err := Read(dir, Job{bug, side, tool, r})
			if err != nil || len(s) == 0 {
				v.Missing = true
				return v
			}
			runs[i] = append(runs[i], s)
			for _, x := range s {
				v.Seeds[i]++
				if x.Lost != "" {
					v.Lost[i]++
				}
			}
		}
	}
	for si, st := range strata {
		count := [2]map[string]int{{}, {}}
		var n [2]int
		for i := range runs {
			for _, rep := range runs[i] {
				for _, s := range rep {
					if s.Lost == "" && s.in(st.Not) {
						n[i]++
						if sig := s.Signature(); sig != "" {
							count[i][sig]++
						}
					}
				}
			}
		}
		for sig, x := range count[0] {
			y := count[1][sig]
			f := &Finding{Signature: sig, Stratum: st.Name, Before: x, BeforeN: n[0], After: y, AfterN: n[1],
				P: stats.FisherGreater(x, n[0], y, n[1])}
			f.locate(runs[0], st.Not)
			sure := f.P < alpha(si)
			switch {
			case sure && y == 0:
				if v.Best == nil || f.better(v.Best) {
					v.Best = f
				}
				v.AllSeeds = v.AllSeeds || si == 0
			case y == 0:
				if v.Weak == nil || f.better(v.Weak) {
					v.Weak = f
				}
			case sure:
				if v.Drop == nil || f.P < v.Drop.P {
					v.Drop = f
				}
			}
		}
	}
	return v
}

// better orders findings by evidence, then by name so that ties do not depend
// on map order.
func (f *Finding) better(g *Finding) bool {
	if f.Before != g.Before {
		return f.Before > g.Before
	}
	if f.Stratum != g.Stratum {
		return f.Stratum < g.Stratum
	}
	return f.Signature < g.Signature
}

func (f *Finding) locate(reps [][]Seed, not []string) {
	for _, rep := range reps {
		at := len(rep) - 1
		for i, s := range rep {
			if s.in(not) && s.Signature() == f.Signature {
				at = i
				f.Hits++
				if f.Seed == 0 {
					f.Seed, f.Hash = s.Seed, s.Hash
				}
				break
			}
		}
		f.First = append(f.First, float64(at+1))
		f.CPU = append(f.CPU, rep[at].CPUMS/1000)
	}
}

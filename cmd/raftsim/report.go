package main

import (
	"fmt"

	"raftsim/build"
	"raftsim/search"
	"raftsim/stats"
)

// report prints one table row per bug and tool, then recall with intervals.
func report(dir string, bugs []search.Bug, tools []string, other string, reps int, budget float64) {
	fmt.Println("| bug | tool | result | failing before | failing after | signature | group of seeds | reps that hit | median s to first | first seed |")
	fmt.Println("|---|---|---|---|---|---|---|---|---|---|")
	found := map[string][]float64{}
	strict := map[string]int{}
	for _, bug := range bugs {
		for _, tool := range tools {
			v := search.Judge(dir, bug, build.Mode(tool), other, reps, budget)
			label, f := "missed", (*search.Finding)(nil)
			hit := 0.0
			switch {
			case v.Missing:
				label = "not built"
			case v.Detected():
				label, f, hit = "**found**", v.Best, 1
				if v.AllSeeds {
					strict[tool]++
				}
			case v.Weak != nil && (v.Drop == nil || v.Weak.Before >= 3):
				label, f = "missed (weak)", v.Weak
			case v.Drop != nil:
				label, f = "missed (rate drop)", v.Drop
			}
			found[tool] = append(found[tool], hit)
			if f == nil {
				fmt.Printf("| %s | %s | %s | 0/%d | 0/%d | | | | | |\n", bug.ID, tool, label, v.Seeds[0], v.Seeds[1])
				continue
			}
			fmt.Printf("| %s | %s | %s | %d/%d | %d/%d | %s | %s | %d/%d | %.1f | %d |\n", bug.ID, tool, label,
				f.Before, f.BeforeN, f.After, f.AfterN, f.Signature, f.Stratum, f.Hits, reps, stats.Median(f.First), f.Seed)
		}
	}
	fmt.Println()
	for _, tool := range tools {
		n := 0
		for _, x := range found[tool] {
			n += int(x)
		}
		lo, hi := stats.Wilson(n, len(bugs))
		fmt.Printf("%s: found %d of %d (%.0f%%, 95%% interval %.0f%% to %.0f%%); %d of them without leaving out any seeds\n",
			tool, n, len(bugs), 100*float64(n)/float64(len(bugs)), 100*lo, 100*hi, strict[tool])
	}
	if len(tools) == 2 {
		diff := make([]float64, len(bugs))
		a, b := 0, 0
		for i := range bugs {
			diff[i] = found[tools[0]][i] - found[tools[1]][i]
			if diff[i] > 0 {
				a++
			} else if diff[i] < 0 {
				b++
			}
		}
		lo, hi := stats.Bootstrap(diff, 1)
		fmt.Printf("only %s: %d; only %s: %d; recall difference 95%% interval %+.0f to %+.0f points\n", tools[0], a, tools[1], b, 100*lo, 100*hi)
	}
}

// verify replays the first failing seed of every detection.
func verify(b build.Builder, dir string, bugs []search.Bug, reps int, budget float64) error {
	bad := 0
	for _, bug := range bugs {
		v := search.Judge(dir, bug, build.Sim, "after", reps, budget)
		if !v.Detected() {
			continue
		}
		bin, err := b.Build(bug.Before, build.Sim)
		if err != nil {
			return err
		}
		f := v.Best
		out, _, _ := search.Exec(bin, f.Seed, 1, 3)
		ok := len(out) == 1 && out[0].Hash == f.Hash && out[0].Signature() == f.Signature
		fmt.Printf("%s seed %d hash %s same=%v\n", bug.ID, f.Seed, f.Hash, ok)
		if !ok {
			bad++
		}
	}
	if bad > 0 {
		return fmt.Errorf("%d seeds did not replay", bad)
	}
	return nil
}

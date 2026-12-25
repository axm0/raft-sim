package main

import (
	"fmt"
	"strings"

	"raftsim/build"
	"raftsim/search"
	"raftsim/stats"
)

// judge judges every pair of bug and tool, by "bug tool". It returns an error if
// any result is missing, because a bug without results would count as missed.
func judge(dir string, bugs []search.Bug, tools []string, other string, reps int) (map[string]search.Verdict, error) {
	verdicts := map[string]search.Verdict{}
	var missing []string
	for _, bug := range bugs {
		for _, tool := range tools {
			v := search.Judge(dir, bug, build.Mode(tool), other, reps)
			verdicts[bug.ID+" "+tool] = v
			if v.Missing || v.Seeds[0] == 0 || v.Seeds[1] == 0 {
				missing = append(missing, bug.ID+" "+tool)
			}
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%s has no complete results for %d of %d pairs of bug and tool, such as %s\n"+
			"choose the folder with -out, for example -out results/heldout",
			dir, len(missing), len(bugs)*len(tools), missing[0])
	}
	return verdicts, nil
}

// report prints one table row per bug and tool, then recall with intervals. It
// prints nothing if any result is missing.
func report(dir string, bugs []search.Bug, tools []string, other string, reps int) error {
	verdicts, err := judge(dir, bugs, tools, other, reps)
	if err != nil {
		return err
	}
	fmt.Println("| bug | tool | result | failing before | failing after | signature | group of seeds | reps that hit | median seeds to first | median CPU s to first | first seed |")
	fmt.Println("|---|---|---|---|---|---|---|---|---|---|---|")
	found := map[string][]float64{}
	strict := map[string]int{}
	drops := map[string][]string{}
	plain := map[string][2]int{} // found and total, without hinted bugs
	for _, bug := range bugs {
		for _, tool := range tools {
			v := verdicts[bug.ID+" "+tool]
			label, f := "missed", (*search.Finding)(nil)
			hit := 0.0
			switch {
			case v.Detected():
				label, f, hit = "**found**", v.Best, 1
				if v.AllSeeds {
					strict[tool]++
				}
			case v.Drop != nil:
				label, f = "missed (rate drop)", v.Drop
			case v.Weak != nil:
				label, f = "missed (weak)", v.Weak
			}
			if !v.Detected() && v.Drop != nil {
				drops[tool] = append(drops[tool], bug.ID)
			}
			found[tool] = append(found[tool], hit)
			if !bug.Hinted {
				p := plain[tool]
				plain[tool] = [2]int{p[0] + int(hit), p[1] + 1}
			}
			if f == nil {
				fmt.Printf("| %s | %s | %s | 0/%d | 0/%d | | | | | | |\n", bug.ID, tool, label, v.Seeds[0], v.Seeds[1])
				continue
			}
			fmt.Printf("| %s | %s | %s | %d/%d | %d/%d | %s | %s | %d/%d | %.0f | %.0f | %d |\n", bug.ID, tool, label,
				f.Before, f.BeforeN, f.After, f.AfterN, f.Signature, f.Stratum, f.Hits, reps, stats.Median(f.First), stats.Median(f.CPU), f.Seed)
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
		p := plain[tool]
		lo, hi = stats.Wilson(p[0], p[1])
		fmt.Printf("%s: %d of the %d bugs that no part of the harness was made for (95%% interval %.0f%% to %.0f%%)\n",
			tool, p[0], p[1], 100*lo, 100*hi)
		fmt.Printf("%s: not counted, but some failure became significantly rarer for %d more: %s\n",
			tool, len(drops[tool]), strings.Join(drops[tool], " "))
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
	return nil
}

// verify replays the first failing seed of every detection. It replays nothing
// if any result is missing.
func verify(b build.Builder, dir string, bugs []search.Bug, reps int) error {
	verdicts, err := judge(dir, bugs, []string{string(build.Sim)}, "after", reps)
	if err != nil {
		return err
	}
	bad := 0
	for _, bug := range bugs {
		v := verdicts[bug.ID+" "+string(build.Sim)]
		if !v.Detected() {
			continue
		}
		bin, err := b.Build(bug.Before, build.Sim)
		if err != nil {
			return err
		}
		f := v.Best
		out, _, _ := search.Exec(bin, f.Seed, 1)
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

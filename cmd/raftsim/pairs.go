package main

import (
	"fmt"
	"sort"

	"raftsim/build"
	"raftsim/search"
)

// Pair by seed only for simulator trials. Changing the implementation can
// change the schedule too, so this is diagnostic, not a causal test.
type changes struct{ Gone, Changed, New, Both, First uint64 }

func compareSeeds(left, right []search.Seed) (map[string]changes, int, error) {
	if len(left) == 0 || len(left) != len(right) {
		return nil, 0, fmt.Errorf("unequal or empty trials")
	}
	after := map[uint64]search.Seed{}
	for _, s := range right {
		after[s.Seed] = s
	}
	out := map[string]changes{}
	lost := 0
	for _, a := range left {
		b, ok := after[a.Seed]
		if !ok {
			return nil, 0, fmt.Errorf("unmatched seed %d", a.Seed)
		}
		delete(after, a.Seed)
		if a.Lost != "" || b.Lost != "" {
			lost++
			continue
		}
		x, y := a.Signature(), b.Signature()
		if x != "" {
			c := out[x]
			if x == y {
				c.Both++
			} else {
				if y == "" {
					c.Gone++
				} else {
					c.Changed++
				}
				if c.First == 0 || a.Seed < c.First {
					c.First = a.Seed
				}
			}
			out[x] = c
		}
		if y != "" && y != x {
			c := out[y]
			c.New++
			out[y] = c
		}
	}
	return out, lost, nil
}

func pairs(dir string, bugs []search.Bug, reps int) error {
	fmt.Println("bug\tcleared\tdifferent_failure\tafter_only\tboth\tfirst_before_only\tsignature")
	for _, bug := range bugs {
		var runs [2][]search.Seed
		for rep := 0; rep < reps; rep++ {
			for i, side := range []string{"before", "after"} {
				r, err := search.Read(dir, search.Job{Bug: bug, Side: side, Tool: build.Sim, Rep: rep})
				if err != nil {
					return err
				}
				if len(r) == 0 {
					return fmt.Errorf("empty repetition %d", rep)
				}
				runs[i] = append(runs[i], r...)
			}
		}
		diff, lost, err := compareSeeds(runs[0], runs[1])
		if err != nil {
			return err
		}
		var keys []string
		for k := range diff {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := diff[k]
			fmt.Printf("%s\t%d\t%d\t%d\t%d\t%d\t%s\n", bug.ID, v.Gone, v.Changed, v.New, v.Both, v.First, k)
		}
		if lost > 0 {
			fmt.Printf("%s\t-\t-\t-\t-\t-\t%d lost pairs excluded\n", bug.ID, lost)
		}
	}
	return nil
}

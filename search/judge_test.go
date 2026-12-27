package search

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"testing"

	"raftsim/build"
)

// save writes a repetition of n seeds, of which the first bad ones fail.
func save(t *testing.T, dir string, j Job, n, bad int, tags []string) {
	t.Helper()
	f, err := os.Create(j.Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z := gzip.NewWriter(f)
	defer z.Close()
	enc := json.NewEncoder(z)
	for i := range n {
		line := map[string]any{"seed": i + 1, "cpu_ms": 100 * (i + 1), "tags": tags}
		if i < bad {
			line["violation"] = map[string]string{"kind": "log-matching"}
		}
		if err := enc.Encode(line); err != nil {
			t.Fatal(err)
		}
	}
}

func TestJudge(t *testing.T) {
	for _, c := range []struct {
		name                  string
		before, after         int
		detected, weak, drops bool
	}{
		{"clear", 10, 0, true, false, false},
		{"too few", 9, 0, false, true, false},
		{"still there", 60, 10, false, false, true},
		{"no change", 20, 20, false, false, false},
	} {
		dir, bug := t.TempDir(), Bug{ID: "x"}
		save(t, dir, Job{bug, "before", build.Sim, 0}, 1000, c.before, []string{"pipeline", "membership", "transfer", "snapshots"})
		save(t, dir, Job{bug, "after", build.Sim, 0}, 1000, c.after, []string{"pipeline", "membership", "transfer", "snapshots"})
		v := Judge(dir, bug, build.Sim, "after", 1)
		if v.Detected() != c.detected || (v.Weak != nil) != c.weak || (v.Drop != nil) != c.drops {
			t.Errorf("%s: detected %v, weak %v, drop %v", c.name, v.Detected(), v.Weak, v.Drop)
		}
		if c.detected && (v.Best.First[0] != 1 || v.Best.CPU[0] != 0.1) {
			t.Errorf("%s: first %v, CPU %v", c.name, v.Best.First, v.Best.CPU)
		}
	}
}

func TestMissingResultsAreNotDetections(t *testing.T) {
	if v := Judge(t.TempDir(), Bug{ID: "x"}, build.Sim, "after", 1); !v.Missing || v.Detected() {
		t.Errorf("%+v", v)
	}
}

func TestIncompleteRepetition(t *testing.T) {
	for _, kind := range []string{"empty", "missing footer"} {
		t.Run(kind, func(t *testing.T) {
			dir, bug := t.TempDir(), Bug{ID: "partial"}
			for _, side := range []string{"before", "after"} {
				for rep := range 2 {
					save(t, dir, Job{bug, side, build.Sim, rep}, 10, 0, nil)
				}
			}
			j := Job{bug, "after", build.Sim, 1}
			if kind == "empty" {
				save(t, dir, j, 0, 0, nil)
			} else {
				info, err := os.Stat(j.Path(dir))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Truncate(j.Path(dir), info.Size()-4); err != nil {
					t.Fatal(err)
				}
			}
			if !Judge(dir, bug, build.Sim, "after", 2).Missing {
				t.Fatal("accepted incomplete repetition")
			}
		})
	}
}

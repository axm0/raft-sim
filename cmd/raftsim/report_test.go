package main

import (
	"compress/gzip"
	"os"
	"strings"
	"testing"

	"raftsim/build"
	"raftsim/search"
)

func TestReportNeedsEveryResult(t *testing.T) {
	heldout, err := search.Load("../..", "heldout")
	if err != nil {
		t.Fatal(err)
	}
	tools := []string{"sim", "native"}
	if err := report("../../results/heldout", heldout, tools, "after", 5); err != nil {
		t.Errorf("complete results: %v", err)
	}
	// The default folder of the command holds only the tuned bugs.
	err = report("../../results/tuned", heldout, tools, "after", 5)
	if err == nil || !strings.Contains(err.Error(), "68 of 68") || !strings.Contains(err.Error(), "-out") {
		t.Errorf("wrong folder: %v", err)
	}
	// One repetition too many is missing for every bug.
	if err := report("../../results/heldout", heldout[:1], tools[:1], "after", 6); err == nil {
		t.Error("a missing repetition gave no error")
	}
}

func TestVerifyNeedsEveryResult(t *testing.T) {
	heldout, err := search.Load("../..", "heldout")
	if err != nil {
		t.Fatal(err)
	}
	// Results of the right name, but without a single seed.
	hollow := t.TempDir()
	for _, side := range []string{"before", "after"} {
		f, err := os.Create(search.Job{Bug: heldout[0], Side: side, Tool: build.Sim}.Path(hollow))
		if err != nil {
			t.Fatal(err)
		}
		if err := gzip.NewWriter(f).Close(); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	for _, c := range []struct {
		name, dir string
		bugs      []search.Bug
		reps      int
		want      string
	}{
		{"wrong folder", "../../results/tuned", heldout, 5, "34 of 34"},
		{"empty folder", t.TempDir(), heldout, 5, "34 of 34"},
		{"no folder", t.TempDir() + "/none", heldout, 5, "34 of 34"},
		{"a missing repetition", "../../results/heldout", heldout[:1], 6, "1 of 1"},
		{"no seeds", hollow, heldout[:1], 1, "1 of 1"},
	} {
		// It must stop before it builds anything, so no builder is needed.
		err := verify(build.Builder{}, c.dir, c.bugs, c.reps)
		if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "-out") {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// The command must hand the error on, since main turns it into the exit code.
func TestCommandsFailWithoutResults(t *testing.T) {
	t.Chdir("../..")
	for _, cmd := range []string{"report", "verify"} {
		for _, args := range [][]string{{"-set", "heldout"}, {"-out", t.TempDir()}} {
			if err := run(cmd, args); err == nil || !strings.Contains(err.Error(), "no complete results") {
				t.Errorf("%s %v: %v", cmd, args, err)
			}
		}
	}
}

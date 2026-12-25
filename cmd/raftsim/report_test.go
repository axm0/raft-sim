package main

import (
	"strings"
	"testing"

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

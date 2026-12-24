package build_test

import (
	"path/filepath"
	"testing"

	"raftsim/build"
	"raftsim/search"
)

const upstream = "dd4346dbb127604c840301273c1441db09728bad"

func builder(t *testing.T, old, new string) string {
	t.Helper()
	if testing.Short() {
		t.Skip("downloads and compiles hashicorp/raft")
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	bin, err := build.Builder{Root: root, Plant: [2]string{old, new}}.Build(upstream, build.Sim)
	if err != nil {
		t.Fatal(err)
	}
	return bin
}

// A seed must give the same trace in another process, whatever the number of
// threads and wherever in the process the seed runs.
func TestReplay(t *testing.T) {
	bin := builder(t, "", "")
	all, _, fault := search.Exec(bin, 1, 40, 8)
	if fault != "" || len(all) != 40 {
		t.Fatalf("%d seeds, fault %q", len(all), fault)
	}
	hashes := map[string]bool{}
	for _, s := range all {
		hashes[s.Hash] = true
		if s.Seed%4 != 0 {
			continue
		}
		again, _, _ := search.Exec(bin, s.Seed, 1, 1)
		if len(again) != 1 || again[0].Hash != s.Hash || again[0].Signature() != s.Signature() {
			t.Errorf("seed %d: %+v then %+v", s.Seed, s, again)
		}
	}
	if len(hashes) != 40 {
		t.Errorf("40 seeds gave %d different traces", len(hashes))
	}
}

// Each planted bug breaks one of Raft's rules. The matching checker must see it.
func TestCheckersSeePlantedBugs(t *testing.T) {
	for _, c := range []struct{ name, old, new, want string }{
		{"minority quorum", "return voters/2 + 1", "return max(1, voters/2)", "election-safety"},
		{"minority quorum", "return voters/2 + 1", "return max(1, voters/2)", "leader-completeness"},
		{"conflicting entries kept", "if entry.Term != storeEntry.Term {", "if false && entry.Term != storeEntry.Term {", "state-machine-safety: divergence"},
	} {
		out, _, _ := search.Exec(builder(t, c.old, c.new), 1, 120, 2)
		n := 0
		for _, s := range out {
			if s.Signature() == c.want {
				n++
			}
		}
		t.Logf("%s: %s in %d of %d seeds", c.name, c.want, n, len(out))
		if n < 3 {
			t.Errorf("%s: %s seen only %d times", c.name, c.want, n)
		}
	}
}

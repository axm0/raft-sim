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

// seeds runs seeds 1 to count, ten per process. A process keeps its finished
// clusters in memory, so many seeds in one process need gigabytes.
func seeds(t *testing.T, bin string, count int) []search.Seed {
	t.Helper()
	const batch = 10
	var out []search.Seed
	for done := 0; done < count; done += batch {
		part, _, fault := search.Exec(bin, uint64(done+1), batch)
		if fault != "" || len(part) != batch {
			t.Fatalf("%d of %d seeds from %d, fault %q", len(part), batch, done+1, fault)
		}
		out = append(out, part...)
	}
	return out
}

// A seed must give the same trace in another process, wherever in the process it
// runs.
func TestReplay(t *testing.T) {
	bin := builder(t, "", "")
	all := seeds(t, bin, 40)
	hashes := map[string]bool{}
	for _, s := range all {
		hashes[s.Hash] = true
		if s.Seed%4 != 0 {
			continue
		}
		again, _, _ := search.Exec(bin, s.Seed, 1)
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
		{"minority quorum", "return voters/2 + 1", "return voters / 2", "election-safety"},
		{"minority quorum", "return voters/2 + 1", "return voters / 2", "leader-completeness"},
		{"conflicting entries kept", "if entry.Term != storeEntry.Term {", "if false && entry.Term != storeEntry.Term {", "state-machine-safety: divergence"},
	} {
		out := seeds(t, builder(t, c.old, c.new), 120)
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

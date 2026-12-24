package main

import (
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/hashicorp/raft"
	"raftsim/rt"
)

// violation is one failed check. Kind and Detail identify it across versions,
// so they hold no server names, indexes or terms; Text has those.
type violation struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail,omitempty"`
	Text   string `json:"text"`
	AtMS   int64  `json:"at_ms"`
}

type entry struct {
	term, digest uint64
	seenTerm     uint64 // term of the server that first applied it, at that time
}

// checker holds a global view of the cluster and tests Raft's safety
// properties (Figure 3 of the Raft paper) as events happen.
type checker struct {
	c          *cluster
	mu         sync.Mutex
	first      *violation
	leaders    map[uint64]string       // term -> server
	entries    map[[2]uint64][2]uint64 // index, term -> digest, previous term
	committed  map[uint64]entry        // commands some server has applied
	states     map[uint64]uint64       // index -> state machine hash after it
	diskErrors atomic.Int64
}

func newChecker(c *cluster) *checker {
	return &checker{c: c, leaders: map[uint64]string{}, entries: map[[2]uint64][2]uint64{},
		committed: map[uint64]entry{}, states: map[uint64]uint64{}}
}

// fail records the first violation; later ones are usually consequences.
func (k *checker) fail(kind, detail, format string, args ...any) {
	if k.first == nil {
		k.first = &violation{Kind: kind, Detail: detail, Text: fmt.Sprintf(format, args...), AtMS: k.c.elapsed().Milliseconds()}
		rt.Event("VIOLATION " + kind + " " + detail + ": " + k.first.Text)
	}
}

func (k *checker) report(kind, detail, format string, args ...any) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.fail(kind, detail, format, args...)
}

func (k *checker) failed() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.first != nil
}

// stored runs just before a log entry reaches a disk.
func (k *checker) stored(inc *incarnation, l *raft.Log, prevTerm uint64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	name := inc.node.name
	digest := mix(uint64(l.Type)+1, l.Data)
	rt.Event(fmt.Sprintf("%s store %d/%d type%d %x", name, l.Index, l.Term, l.Type, digest))
	id := [2]uint64{l.Index, l.Term}
	was, ok := k.entries[id]
	switch {
	case !ok:
		k.entries[id] = [2]uint64{digest, prevTerm}
	case was[0] != digest:
		k.fail("log-matching", "", "two entries at index %d term %d; the second on %s", l.Index, l.Term, name)
	case was[1] == 0:
		k.entries[id] = [2]uint64{digest, prevTerm}
	case prevTerm != 0 && was[1] != prevTerm:
		k.fail("log-matching", "", "entry %d/%d on %s follows term %d, elsewhere term %d", l.Index, l.Term, name, prevTerm, was[1])
	}
	r := inc.raft.Load()
	if r == nil {
		return
	}
	if leader, term := role(r.(*raft.Raft)); leader && term == l.Term && l.Type == raft.LogNoop {
		k.leading(inc, term, l.Index)
	}
}

// role reads a server's state twice so that a change in between is noticed.
func role(r *raft.Raft) (leader bool, term uint64) {
	rt.Atomic(func() {
		a, t1, _ := raft.ProbeState(r)
		b, t2, _ := raft.ProbeState(r)
		leader, term = a && b && t1 == t2, t1
	})
	return
}

// leading notes that a server leads a term. The caller holds mu. noop is the
// index of the entry that opened its term, or 0 when only sampled.
func (k *checker) leading(inc *incarnation, term, noop uint64) {
	name := inc.node.name
	was, ok := k.leaders[term]
	if ok && was != name {
		k.fail("election-safety", "", "%s and %s both lead term %d", was, name, term)
		return
	}
	if !ok {
		rt.Event(fmt.Sprintf("%s leads term %d", name, term))
		k.leaders[term] = name
	}
	if noop == 0 {
		return
	}
	// Leader completeness: everything known committed before this term must be
	// in the new leader's log, unless its snapshot already covers it.
	d := inc.node.disk
	covered := d.snapIndex()
	for index, e := range k.committed {
		if e.seenTerm >= term || index <= covered {
			continue
		}
		if l := d.logs[index]; l == nil || l.Term != e.term {
			k.fail("leader-completeness", "", "leader %s of term %d lacks committed entry %d/%d", name, term, index, e.term)
			return
		}
	}
}

func (k *checker) sample(inc *incarnation, r *raft.Raft) {
	if leader, term := role(r); leader {
		k.mu.Lock()
		defer k.mu.Unlock()
		k.leading(inc, term, 0)
	}
}

// applied runs when a state machine applies a command.
func (k *checker) applied(inc *incarnation, l *raft.Log, before, after state) {
	k.mu.Lock()
	defer k.mu.Unlock()
	name := inc.node.name
	rt.Event(fmt.Sprintf("%s apply %d/%d %x", name, l.Index, l.Term, after.Hash))
	if l.Index <= before.Index {
		k.fail("state-machine-safety", "order", "%s applied %d after %d", name, l.Index, before.Index)
	}
	digest := mix(uint64(l.Type)+1, l.Data)
	if e, ok := k.committed[l.Index]; ok && e.digest != digest {
		k.fail("state-machine-safety", "divergence", "%s applied a different command at index %d", name, l.Index)
	} else if !ok {
		var term uint64
		if r := inc.raft.Load(); r != nil {
			rt.Atomic(func() { _, term, _ = raft.ProbeState(r.(*raft.Raft)) })
		}
		k.committed[l.Index] = entry{term: l.Term, digest: digest, seenTerm: max(term, l.Term)}
	}
	if h, ok := k.states[l.Index]; ok && h != after.Hash {
		k.fail("state-machine-safety", "divergence", "%s has a different state after index %d", name, l.Index)
	}
	k.states[l.Index] = after.Hash
}

// restored runs when a state machine is replaced by a snapshot.
func (k *checker) restored(inc *incarnation, before, after state) {
	k.mu.Lock()
	defer k.mu.Unlock()
	rt.Event(fmt.Sprintf("%s restore %d user=%v", inc.node.name, after.Index, after.User))
	if !after.User && !before.User && after.Index < before.Index {
		k.fail("state-machine-safety", "rollback", "%s went back from %d to %d", inc.node.name, before.Index, after.Index)
	}
}

// acked runs when a client learns that its command committed.
func (k *checker) acked(index uint64, data []byte) {
	k.mu.Lock()
	defer k.mu.Unlock()
	digest := mix(uint64(raft.LogCommand)+1, data)
	if e, ok := k.committed[index]; ok && e.digest != digest {
		k.fail("state-machine-safety", "lost-ack", "an acknowledged command is not the one applied at index %d", index)
	}
}

package main

import (
	"encoding/json"
	"io"
	"sync"
	"time"

	"github.com/hashicorp/raft"
)

// state is the replicated state machine: a running hash of every command, so
// two servers agree only if they applied the same commands in the same order.
type state struct {
	Index uint64 // last command applied; 0 after a restore made by a user
	Hash  uint64
	User  bool `json:",omitempty"`
}

type fsm struct {
	inc *incarnation
	mu  sync.Mutex
	st  state
}

func (f *fsm) Apply(l *raft.Log) interface{} {
	f.inc.fence()
	if d := f.inc.node.c.plan.applyDelay; d > 0 {
		time.Sleep(d)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	before := f.st
	f.st = state{Index: l.Index, Hash: mix(f.st.Hash, l.Data)}
	f.inc.node.c.check.applied(f.inc, l, before, f.st)
	return f.st.Hash
}

func (f *fsm) get() state {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.st
}

// batchFSM also implements raft.BatchingFSM.
type batchFSM struct{ *fsm }

func (f batchFSM) ApplyBatch(ls []*raft.Log) []interface{} {
	out := make([]interface{}, len(ls))
	for i, l := range ls {
		if l.Type == raft.LogCommand {
			out[i] = f.Apply(l)
		}
	}
	return out
}

func (f *fsm) Snapshot() (raft.FSMSnapshot, error) {
	f.inc.fence()
	return fsmSnapshot(f.get()), nil
}

func (f *fsm) Restore(r io.ReadCloser) error {
	f.inc.fence()
	defer r.Close()
	var st state
	if err := json.NewDecoder(r).Decode(&st); err != nil {
		return err
	}
	if _, err := io.Copy(io.Discard, r); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inc.node.c.check.restored(f.inc, f.st, st)
	if f.inc.node.c.quiet.Load() {
		f.inc.loads.Add(1)
	}
	f.st = st
	return nil
}

type fsmSnapshot state

func (s fsmSnapshot) Persist(k raft.SnapshotSink) error {
	err := json.NewEncoder(k).Encode(state(s))
	if err != nil {
		k.Cancel()
		return err
	}
	return k.Close()
}

func (s fsmSnapshot) Release() {}

func mix(h uint64, data []byte) uint64 {
	h ^= 14695981039346656037
	for _, b := range data {
		h = (h ^ uint64(b)) * 1099511628211
	}
	return h ^ h>>31
}

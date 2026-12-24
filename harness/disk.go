package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/hashicorp/raft"
	"raftsim/rt"
)

var (
	errDisk     = errors.New("simulated disk error")
	errNotFound = errors.New("not found") // the text raft expects of a StableStore
)

// disk is what survives a crash of one server. Each operation is atomic: a
// crash leaves it either done or not started.
type disk struct {
	mu    sync.Mutex
	rng   *rt.Rand
	logs  map[uint64]*raft.Log
	first uint64
	last  uint64
	kv    map[string][]byte
	snaps []*snapshot
	seq   int

	latency time.Duration // bound on one write
	errRate float64       // chance that a write fails
	gapless bool          // refuse writes that leave a gap, as raft-wal does
}

type snapshot struct {
	meta raft.SnapshotMeta
	data []byte
}

func newDisk(rng *rt.Rand) *disk {
	return &disk{rng: rng, logs: map[uint64]*raft.Log{}, kv: map[string][]byte{}}
}

// calm ends disk errors.
func (d *disk) calm() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.errRate = 0
}

// store is one incarnation's handle on its disk. It implements LogStore,
// StableStore and SnapshotStore.
type store struct {
	*disk
	inc *incarnation
}

// write runs one durable operation. A crash can fall before or after it.
func (s *store) write(op func()) error {
	s.inc.fence()
	s.mu.Lock()
	d := time.Duration(s.rng.Float64() * float64(s.latency))
	fail := s.rng.Float64() < s.errRate
	s.mu.Unlock()
	time.Sleep(d / 2)
	s.inc.fence()
	if fail {
		s.inc.node.c.check.diskErrors.Add(1)
		return errDisk
	}
	s.mu.Lock()
	op()
	s.mu.Unlock()
	time.Sleep(d - d/2)
	s.inc.fence()
	return nil
}

func (s *store) FirstIndex() (uint64, error) {
	s.inc.fence()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.first, nil
}

func (s *store) LastIndex() (uint64, error) {
	s.inc.fence()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last, nil
}

func (s *store) GetLog(index uint64, out *raft.Log) error {
	s.inc.fence()
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.logs[index]
	if !ok {
		return raft.ErrLogNotFound
	}
	*out = *l
	return nil
}

func (s *store) StoreLog(l *raft.Log) error { return s.StoreLogs([]*raft.Log{l}) }

func (s *store) StoreLogs(logs []*raft.Log) error {
	copies := make([]*raft.Log, len(logs))
	for i, l := range logs {
		c := *l
		c.Data = append([]byte(nil), l.Data...)
		copies[i] = &c
	}
	var gap error
	err := s.write(func() {
		for _, l := range copies {
			if s.gapless && s.last != 0 && l.Index != s.last+1 {
				gap = fmt.Errorf("non-contiguous append: last %d, new %d", s.last, l.Index)
				return
			}
			var prev uint64
			if p := s.logs[l.Index-1]; p != nil {
				prev = p.Term
			}
			s.inc.node.c.check.stored(s.inc, l, prev)
			s.logs[l.Index] = l
			if s.first == 0 || l.Index < s.first {
				s.first = l.Index
			}
			s.last = max(s.last, l.Index)
		}
	})
	return errors.Join(err, gap)
}

func (s *store) DeleteRange(lo, hi uint64) error {
	return s.write(func() {
		rt.Event(fmt.Sprintf("%s delete %d-%d", s.inc.node.name, lo, hi))
		for i := max(lo, s.first); i <= min(hi, s.last); i++ {
			delete(s.logs, i)
		}
		// First and last are the ends of what is left, even across a gap, as
		// in a store ordered by key.
		if len(s.logs) == 0 {
			s.first, s.last = 0, 0
			return
		}
		for s.logs[s.first] == nil {
			s.first++
		}
		for s.logs[s.last] == nil {
			s.last--
		}
	})
}

func (s *store) Set(key, val []byte) error {
	k, v := string(key), append([]byte(nil), val...)
	return s.write(func() { s.kv[k] = v })
}

func (s *store) Get(key []byte) ([]byte, error) {
	s.inc.fence()
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.kv[string(key)]
	if !ok {
		return nil, errNotFound
	}
	return v, nil
}

func (s *store) SetUint64(key []byte, val uint64) error {
	return s.Set(key, binary.BigEndian.AppendUint64(nil, val))
}

func (s *store) GetUint64(key []byte) (uint64, error) {
	v, err := s.Get(key)
	if err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint64(v), nil
}

// sink writes one snapshot; it becomes visible when Close succeeds.
type sink struct {
	st   *store
	snap *snapshot
	buf  bytes.Buffer
	done bool
}

func (s *store) newSink(meta raft.SnapshotMeta) (raft.SnapshotSink, error) {
	if err := s.write(func() {
		s.seq++
		meta.ID = fmt.Sprintf("%d-%d-%d", meta.Term, meta.Index, s.seq)
	}); err != nil {
		return nil, err
	}
	return &sink{st: s, snap: &snapshot{meta: meta}}, nil
}

func (k *sink) ID() string { return k.snap.meta.ID }

func (k *sink) Write(p []byte) (int, error) {
	k.st.inc.fence()
	return k.buf.Write(p)
}

func (k *sink) Cancel() error { k.done = true; return nil }

func (k *sink) Close() error {
	if k.done {
		return nil
	}
	k.done = true
	return k.st.write(func() {
		k.snap.data = k.buf.Bytes()
		k.snap.meta.Size = int64(len(k.snap.data))
		k.st.snaps = append(k.st.snaps, k.snap)
		rt.Event(fmt.Sprintf("%s snapshot %s", k.st.inc.node.name, k.snap.meta.ID))
	})
}

// List returns the two newest snapshots, newest first, as FileSnapshotStore
// does with a retention of two.
func (s *store) List() ([]*raft.SnapshotMeta, error) {
	s.inc.fence()
	s.mu.Lock()
	defer s.mu.Unlock()
	var best []*snapshot
	for i := len(s.snaps) - 1; i >= 0; i-- {
		sn, at := s.snaps[i], 0
		for at < len(best) && !newer(&sn.meta, &best[at].meta) {
			at++
		}
		best = append(best[:at], append([]*snapshot{sn}, best[at:]...)...)
	}
	best = best[:min(len(best), 2)]
	s.snaps = nil
	out := make([]*raft.SnapshotMeta, len(best))
	for i, sn := range best {
		m := sn.meta
		out[i] = &m
		s.snaps = append([]*snapshot{sn}, s.snaps...)
	}
	return out, nil
}

func newer(a, b *raft.SnapshotMeta) bool {
	if a.Term != b.Term {
		return a.Term > b.Term
	}
	return a.Index > b.Index
}

func (s *store) Open(id string) (*raft.SnapshotMeta, io.ReadCloser, error) {
	s.inc.fence()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sn := range s.snaps {
		if sn.meta.ID == id {
			m := sn.meta
			return &m, io.NopCloser(bytes.NewReader(sn.data)), nil
		}
	}
	return nil, nil, fmt.Errorf("snapshot %s not found", id)
}

// gaplessStore marks the log store as raft-wal does; see raft.MonotonicLogStore.
type gaplessStore struct{ *store }

func (gaplessStore) IsMonotonic() bool { return true }

// snapIndex is the last index any stored snapshot covers. The caller holds mu.
func (d *disk) snapIndex() (index uint64) {
	for _, sn := range d.snaps {
		index = max(index, sn.meta.Index)
	}
	return index
}

// atSnapshot compares the log with the newest snapshot at the snapshot's index.
func (d *disk) atSnapshot() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var last raft.SnapshotMeta
	for _, sn := range d.snaps {
		if newer(&sn.meta, &last) {
			last = sn.meta
		}
	}
	switch l := d.logs[last.Index]; {
	case l == nil:
		return "log entry missing"
	case l.Term != last.Term:
		return "log entry conflicts"
	}
	return "log entry agrees"
}

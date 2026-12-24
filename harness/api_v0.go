//go:build raftv0

package main

import (
	"errors"
	"io"
	"net"
	"time"

	"github.com/hashicorp/raft"
)

const hasServerIDs = false

func (l *listener) Dial(a string, timeout time.Duration) (net.Conn, error) { return l.dial(a, timeout) }

func (s *store) Create(index, term uint64, peers []byte) (raft.SnapshotSink, error) {
	return s.newSink(raft.SnapshotMeta{Index: index, Term: term, Peers: peers})
}

// peerStore keeps the peer list on the simulated disk.
type peerStore struct{ *store }

func (p peerStore) Peers() ([]string, error) {
	p.inc.fence()
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.inc.node.peers...), nil
}

func (p peerStore) SetPeers(peers []string) error {
	return p.write(func() { p.inc.node.peers = append([]string(nil), peers...) })
}

func newRaft(inc *incarnation, conf *raft.Config, f raft.FSM, logs raft.LogStore, st *store, tr raft.Transport) (*raft.Raft, error) {
	n := inc.node
	if !n.started && n.member {
		n.peers = nil
		for _, m := range n.c.nodes {
			if m.member {
				n.peers = append(n.peers, m.addr)
			}
		}
	}
	return raft.NewRaft(conf, f, logs, st, st, peerStore{st}, tr)
}

func (t *transport) AppendEntriesPipeline(a string) (raft.AppendPipeline, error) {
	if t.plan.noPipeline {
		return nil, raft.ErrPipelineReplicationNotSupported
	}
	return t.NetworkTransport.AppendEntriesPipeline(a)
}

func apply(r *raft.Raft, data []byte, timeout time.Duration) raft.ApplyFuture {
	return r.Apply(data, timeout)
}

func membership(r *raft.Raft, op string, target *node) raft.Future {
	if op == "remove" {
		return r.RemovePeer(target.addr)
	}
	return r.AddPeer(target.addr)
}

var membershipOps = []string{"add-voter", "remove"}

func members(n *node, _ *raft.Raft) (voters, all map[string]bool, err error) {
	n.disk.mu.Lock()
	defer n.disk.mu.Unlock()
	all = map[string]bool{n.name: true}
	for _, p := range n.peers {
		all[nameOf(p)] = true
	}
	return all, all, nil
}

func restore(*raft.Raft, int64, io.Reader) error { return errors.New("not available in this version") }

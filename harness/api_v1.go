//go:build !raftv0

package main

import (
	"io"
	"net"
	"time"

	"github.com/hashicorp/raft"
)

// This file adapts the harness to raft 1.0 and later, api_v0.go to the API
// before it, where a server is known only by its address.

const hasServerIDs = true

func (l *listener) Dial(a raft.ServerAddress, timeout time.Duration) (net.Conn, error) {
	return l.dial(string(a), timeout)
}

func (s *store) Create(v raft.SnapshotVersion, index, term uint64, cfg raft.Configuration, cfgIndex uint64, _ raft.Transport) (raft.SnapshotSink, error) {
	return s.newSink(raft.SnapshotMeta{Version: v, Index: index, Term: term, Configuration: cfg, ConfigurationIndex: cfgIndex})
}

func newRaft(inc *incarnation, conf *raft.Config, f raft.FSM, logs raft.LogStore, st *store, tr raft.Transport) (*raft.Raft, error) {
	n := inc.node
	conf.LocalID = raft.ServerID(n.name)
	if !n.started && n.member {
		var cfg raft.Configuration
		for _, m := range n.c.nodes {
			if m.member {
				cfg.Servers = append(cfg.Servers, raft.Server{ID: raft.ServerID(m.name), Address: raft.ServerAddress(m.addr)})
			}
		}
		if err := raft.BootstrapCluster(conf, logs, st, st, tr, cfg); err != nil && err != raft.ErrCantBootstrap {
			return nil, err
		}
	}
	return raft.NewRaft(conf, f, logs, st, st, tr)
}

func (t *transport) AppendEntriesPipeline(id raft.ServerID, a raft.ServerAddress) (raft.AppendPipeline, error) {
	if t.plan.noPipeline {
		return nil, raft.ErrPipelineReplicationNotSupported
	}
	return t.NetworkTransport.AppendEntriesPipeline(id, a)
}

func apply(r *raft.Raft, data []byte, timeout time.Duration) raft.ApplyFuture {
	return r.Apply(data, timeout)
}

// membership performs one membership operation through the leader r.
func membership(r *raft.Raft, op string, target *node) raft.Future {
	id, addr := raft.ServerID(target.name), raft.ServerAddress(target.addr)
	switch op {
	case "add-voter":
		return r.AddVoter(id, addr, 0, 0)
	case "add-nonvoter":
		return r.AddNonvoter(id, addr, 0, 0)
	case "demote":
		return r.DemoteVoter(id, 0, 0)
	case "remove":
		return r.RemoveServer(id, 0, 0)
	}
	panic(op)
}

var membershipOps = []string{"add-voter", "add-nonvoter", "demote", "remove"}

// members returns the servers in the latest configuration of n, a leader.
func members(_ *node, r *raft.Raft) (voters, all map[string]bool, err error) {
	f := r.GetConfiguration()
	if err := f.Error(); err != nil {
		return nil, nil, err
	}
	voters, all = map[string]bool{}, map[string]bool{}
	for _, s := range f.Configuration().Servers {
		all[string(s.ID)] = true
		if s.Suffrage == raft.Voter {
			voters[string(s.ID)] = true
		}
	}
	return voters, all, nil
}

func restore(r *raft.Raft, size int64, data io.Reader) error {
	return r.Restore(&raft.SnapshotMeta{Version: raft.SnapshotVersionMax, Size: size}, data, 0)
}

//go:build !raftv0 && !raftaddr

package main

import "github.com/hashicorp/raft"

func (t *transport) AppendEntriesPipeline(id raft.ServerID, a raft.ServerAddress) (raft.AppendPipeline, error) {
	if t.plan.noPipeline {
		return nil, raft.ErrPipelineReplicationNotSupported
	}
	return t.NetworkTransport.AppendEntriesPipeline(id, a)
}

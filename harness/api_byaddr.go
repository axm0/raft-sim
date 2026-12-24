//go:build raftaddr

// Between June 2016 and August 2017 the transport was not told server IDs.

package main

import "github.com/hashicorp/raft"

func (t *transport) AppendEntriesPipeline(a raft.ServerAddress) (raft.AppendPipeline, error) {
	if t.plan.noPipeline {
		return nil, raft.ErrPipelineReplicationNotSupported
	}
	return t.NetworkTransport.AppendEntriesPipeline(a)
}

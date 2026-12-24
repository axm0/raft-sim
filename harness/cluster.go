package main

import (
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync/atomic"
	"time"

	"github.com/hashicorp/raft"
	"raftsim/rt"
)

// cluster is one simulated run.
type cluster struct {
	plan   *plan
	net    *network
	nodes  []*node
	check  *checker
	start  time.Time
	logs   io.Writer
	groups int
	quiet  atomic.Bool // faults have ended
	moving *node       // server whose new address is not committed yet
}

func (c *cluster) elapsed() time.Duration { return time.Since(c.start) }

// node is a server: a disk, and at most one running incarnation.
type node struct {
	c       *cluster
	name    string
	addr    string
	member  bool // part of the first configuration
	started bool
	peers   []string // peer list of raft before 1.0
	disk    *disk
	inc     *incarnation // nil while down
	moves   int          // address changes
}

// incarnation is one process lifetime of a server.
type incarnation struct {
	node  *node
	group int
	dead  atomic.Bool
	raft  atomic.Value // *raft.Raft, once started
	fsm   *fsm
	lis   *listener
	loads atomic.Int64 // snapshots restored since faults ended
	app   atomic.Int64 // last value seen on LeaderCh: 0 none, 1 false, 2 true
}

// fence stops the calling goroutine for good if its server has crashed.
func (i *incarnation) fence() {
	if i.dead.Load() {
		select {}
	}
}

func (i *incarnation) get() *raft.Raft {
	if i == nil {
		return nil
	}
	r, _ := i.raft.Load().(*raft.Raft)
	return r
}

func nameOf(addr string) string { name, _, _ := strings.Cut(addr, ":"); return name }

// setField sets a raft.Config field if this version of raft has it.
func setField(conf *raft.Config, name string, value any) {
	if f := reflect.ValueOf(conf).Elem().FieldByName(name); f.IsValid() {
		f.Set(reflect.ValueOf(value).Convert(f.Type()))
	}
}

// boot starts a server. It returns at once; NewRaft runs in the server's own
// goroutine group.
func (n *node) boot() {
	c := n.c
	c.groups++
	inc := &incarnation{node: n, group: c.groups}
	inc.fsm = &fsm{inc: inc}
	n.inc = inc
	rt.Event(n.name + " boot " + n.addr)
	rt.Go(inc.group, func() {
		p := c.plan
		conf := raft.DefaultConfig()
		conf.HeartbeatTimeout = p.heartbeat
		conf.ElectionTimeout = p.heartbeat
		conf.LeaderLeaseTimeout = p.lease
		conf.CommitTimeout = p.commit
		conf.MaxAppendEntries = p.maxAppend
		conf.SnapshotInterval = p.snapInterval
		conf.SnapshotThreshold = p.snapThreshold
		conf.TrailingLogs = p.trailing
		conf.ShutdownOnRemove = false
		conf.LogOutput = c.logs
		if c.logs == io.Discard {
			setField(conf, "LogLevel", "OFF")
		}
		setField(conf, "PreVoteDisabled", p.noPreVote)
		setField(conf, "BatchApplyCh", p.batchApplyCh)

		st := &store{disk: n.disk, inc: inc}
		logs := raft.LogStore(st)
		if p.gapless {
			logs = gaplessStore{st}
		}
		if p.logCache > 0 {
			logs, _ = raft.NewLogCache(p.logCache, logs)
		}
		f := raft.FSM(inc.fsm)
		if p.batchFSM {
			f = batchFSM{inc.fsm}
		}
		inc.lis = c.net.listen(inc, n.addr)
		tr := &transport{raft.NewNetworkTransport(inc.lis, 3, p.rpcTimeout, c.logs), p}
		r, err := newRaft(inc, conf, f, logs, st, tr)
		if err != nil {
			rt.Event(fmt.Sprintf("%s cannot start: %v", n.name, err))
			if c.check.diskErrors.Load() == 0 {
				c.check.report("progress", "cannot-start: "+generic(err.Error()), "%s cannot start: %v", n.name, err)
			}
			return
		}
		n.started = true
		inc.raft.Store(r)
		for v := range r.LeaderCh() {
			if v {
				inc.app.Store(2)
			} else {
				inc.app.Store(1)
			}
		}
	})
}

// transport is raft's own network transport, minus the optional parts that a
// plan leaves out. Other transports lack them too.
type transport struct {
	*raft.NetworkTransport
	plan *plan
}

func (t *transport) SetHeartbeatHandler(f func(raft.RPC)) {
	if !t.plan.noFastPath {
		t.NetworkTransport.SetHeartbeatHandler(f)
	}
}

// crash stops a server at once. With reset its connections break; otherwise,
// as in a power cut, its peers are left waiting.
func (n *node) crash(reset bool) {
	if n.inc == nil {
		return
	}
	rt.Event(fmt.Sprintf("%s crash reset=%v", n.name, reset))
	n.inc.dead.Store(true)
	rt.Kill(n.inc.group)
	if n.inc.lis != nil {
		n.inc.lis.Close()
	}
	n.inc = nil
	if reset {
		n.c.net.resetPeer(n.name)
	}
}

func (n *node) restart() {
	if n.inc == nil {
		n.c.net.resetPeer(n.name)
		n.boot()
	}
}

// panicked handles a panic inside raft: the process is gone. That is a failure
// of its own unless a simulated disk error came first, since raft panics on
// purpose when it cannot save its state.
func (c *cluster) panicked(group int, v any, stack string) {
	text := fmt.Sprint(v)
	if strings.Contains(text, "harness") || strings.Contains(text, "detrt") {
		panic(text + stack)
	}
	rt.Event("PANIC " + text)
	if c.check.diskErrors.Load() == 0 {
		c.check.report("progress", "panic: "+generic(text), "raft panicked: %v", v)
	}
	if verbose {
		fmt.Println(stack)
	}
	for _, n := range c.nodes {
		if n.inc != nil && n.inc.group == group {
			n.inc.dead.Store(true)
			n.inc.lis.Close()
			n.inc = nil
			// A supervisor starts the process again.
			rt.Go(0, func() { time.Sleep(c.plan.heartbeat); n.restart() })
		}
	}
}

// generic replaces numbers and server names, so that the same failure has the
// same text in every run.
func generic(s string) string {
	var b strings.Builder
	digits := false
	for _, r := range s {
		if r >= '0' && r <= '9' {
			if !digits {
				b.WriteByte('N')
			}
			digits = true
			continue
		}
		digits = false
		b.WriteRune(r)
	}
	out := b.String()
	if len(out) > 100 {
		out = out[:100]
	}
	return out
}

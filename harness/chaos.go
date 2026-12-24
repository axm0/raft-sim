package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/raft"
	"raftsim/rt"
)

// exp draws an exponential delay with the given mean.
func exp(r *rt.Rand, mean time.Duration) time.Duration {
	return time.Duration(r.ExpFloat64() * float64(mean))
}

// request is a call into raft that has not returned yet.
type request struct {
	op   string
	inc  *incarnation
	sent time.Duration
}

// requests tracks calls into raft, because each must get an answer in time.
type requests struct {
	mu   sync.Mutex
	next int
	open map[int]request
}

// call runs f inside n's goroutine group and tracks it until it returns.
func (q *requests) call(n *node, op string, f func(*raft.Raft) error, done func(error)) bool {
	inc := n.inc
	r := inc.get()
	if r == nil {
		return false
	}
	q.mu.Lock()
	q.next++
	id := q.next
	q.open[id] = request{op, inc, n.c.elapsed()}
	q.mu.Unlock()
	rt.Go(inc.group, func() {
		err := f(r)
		q.mu.Lock()
		delete(q.open, id)
		q.mu.Unlock()
		if done != nil {
			done(err)
		}
	})
	return true
}

// overdue returns the operation of a request to a live server that is older
// than limit, or "".
func (q *requests) overdue(now, limit time.Duration) string {
	q.mu.Lock()
	defer q.mu.Unlock()
	for id := 1; id <= q.next; id++ {
		if x, ok := q.open[id]; ok && x.inc.node.inc == x.inc && now-x.sent > limit {
			return x.op
		}
	}
	return ""
}

// leader returns a server that believes it leads, or nil.
func (c *cluster) leader(r *rt.Rand) *node {
	var found []*node
	for _, n := range c.nodes {
		if x := n.inc.get(); x != nil && x.State() == raft.Leader {
			found = append(found, n)
		}
	}
	if len(found) == 0 {
		return nil
	}
	return found[r.IntN(len(found))]
}

var opOrder = []string{"apply", "barrier", "verify", "snapshot", "transfer", "transfer-to", "restore", "reload", "read-config", "membership"}

// client sends random operations until the faults end.
func (c *cluster) client(id int, q *requests) {
	r := rt.NewRand(c.plan.seed, 100+uint64(id))
	for seq := 0; ; seq++ {
		time.Sleep(exp(r, c.plan.opEvery))
		if c.quiet.Load() || c.check.failed() {
			return
		}
		n := c.leader(r)
		if n == nil || chance(r, 0.05) {
			n = c.nodes[r.IntN(len(c.nodes))]
		}
		op := draw(r, c.plan.ops, opOrder)
		c.issue(r, q, n, op, []byte(fmt.Sprintf("c%d-%d", id, seq)))
	}
}

// issue starts one operation on n.
func (c *cluster) issue(r *rt.Rand, q *requests, n *node, op string, data []byte) {
	target := c.nodes[r.IntN(len(c.nodes))]
	word := r.Uint64()
	run := func(name string, f func(*raft.Raft) error) {
		if q.call(n, name, f, nil) && op != "apply" {
			rt.Event("op " + name + " on " + n.name)
		}
	}
	switch op {
	case "apply":
		run(op, func(x *raft.Raft) error {
			f := apply(x, data, c.plan.rpcTimeout)
			err := f.Error()
			if err == nil {
				c.check.acked(f.Index(), data)
			}
			return err
		})
	case "barrier":
		run(op, func(x *raft.Raft) error { return x.Barrier(c.plan.rpcTimeout).Error() })
	case "verify":
		run(op, func(x *raft.Raft) error { return x.VerifyLeader().Error() })
	case "snapshot":
		run(op, func(x *raft.Raft) error { return x.Snapshot().Error() })
	case "read-config":
		run(op, func(x *raft.Raft) error { _, _, err := members(n, x); return err })
	case "transfer":
		run(op, transfer)
	case "transfer-to":
		run(op, func(x *raft.Raft) error { return transferTo(x, target) })
	case "reload":
		run(op, func(x *raft.Raft) error { return reload(x, c.plan, word) })
	case "restore":
		run(op, func(x *raft.Raft) error {
			b, _ := json.Marshal(state{Hash: word, User: true})
			return restore(x, int64(len(b)), strings.NewReader(string(b)))
		})
	case "membership":
		kind := membershipOps[int(word%uint64(len(membershipOps)))]
		run(kind, func(x *raft.Raft) error { return membership(x, kind, target).Error() })
	}
}

// Operations that only some versions have are found by name.

func optional(x *raft.Raft, name string, args ...reflect.Value) error {
	m := reflect.ValueOf(x).MethodByName(name)
	if !m.IsValid() {
		return nil
	}
	switch out := m.Call(args)[0].Interface().(type) {
	case raft.Future:
		return out.Error()
	case error:
		return out
	}
	return nil
}

func transfer(x *raft.Raft) error { return optional(x, "LeadershipTransfer") }

func transferTo(x *raft.Raft, n *node) error {
	m := reflect.ValueOf(x).MethodByName("LeadershipTransferToServer")
	if !m.IsValid() {
		return nil
	}
	return optional(x, "LeadershipTransferToServer",
		reflect.ValueOf(n.name).Convert(m.Type().In(0)), reflect.ValueOf(n.addr).Convert(m.Type().In(1)))
}

func reload(x *raft.Raft, p *plan, word uint64) error {
	m := reflect.ValueOf(x).MethodByName("ReloadConfig")
	if !m.IsValid() {
		return nil
	}
	rc := reflect.New(m.Type().In(0)).Elem()
	fields := map[string]any{
		"TrailingLogs": word % 20, "SnapshotThreshold": 2 + word>>8%20, "SnapshotInterval": p.snapInterval,
		"HeartbeatTimeout": p.heartbeat, "ElectionTimeout": p.heartbeat,
	}
	for name, v := range fields {
		if f := rc.FieldByName(name); f.IsValid() {
			f.Set(reflect.ValueOf(v).Convert(f.Type()))
		}
	}
	return optional(x, "ReloadConfig", rc)
}

var faultOrder = []string{"heal", "split", "isolate", "one-way", "cut-link", "slow-link", "reset", "crash", "shutdown", "readdress"}

// nemesis injects faults until the plan's time is up.
func (c *cluster) nemesis(q *requests) {
	r := rt.NewRand(c.plan.seed, 2)
	for {
		time.Sleep(exp(r, c.plan.faultEvery))
		if c.elapsed() > c.plan.chaos || c.check.failed() {
			return
		}
		c.fault(r, q, draw(r, c.plan.faults, faultOrder))
	}
}

func (c *cluster) cutBetween(a, b []*node) {
	for _, x := range a {
		for _, y := range b {
			if x != y {
				c.net.setCut(link{x.name, y.name}, true)
				c.net.setCut(link{y.name, x.name}, true)
			}
		}
	}
}

func (c *cluster) fault(r *rt.Rand, q *requests, kind string) {
	n := c.nodes[r.IntN(len(c.nodes))]
	if l := c.leader(r); l != nil && chance(r, 0.4) {
		n = l // faults that hit the leader matter most
	}
	other := c.nodes[r.IntN(len(c.nodes))]
	rt.Event("fault " + kind + " " + n.name + " " + other.name)
	switch kind {
	case "heal":
		c.net.repair()
		for _, x := range c.nodes {
			if chance(r, 0.7) {
				x.restart()
			}
		}
	case "split":
		var a, b []*node
		for _, x := range c.nodes {
			if chance(r, 0.5) {
				a = append(a, x)
			} else {
				b = append(b, x)
			}
		}
		c.cutBetween(a, b)
	case "isolate":
		c.cutBetween([]*node{n}, c.nodes)
	case "one-way":
		for _, x := range c.nodes {
			if x != n {
				c.net.setCut(link{x.name, n.name}, true)
			}
		}
	case "cut-link":
		c.cutBetween([]*node{n}, []*node{other})
	case "slow-link":
		d := time.Duration(r.Float64() * 2 * float64(c.plan.heartbeat))
		c.net.setSlow(link{n.name, other.name}, d)
	case "reset":
		c.net.resetPeer(n.name)
	case "crash":
		n.crash(chance(r, 0.5))
		if chance(r, 0.5) {
			time.Sleep(exp(r, c.plan.heartbeat))
			n.restart()
		}
	case "shutdown":
		q.call(n, "shutdown", func(x *raft.Raft) error { return x.Shutdown().Error() }, func(error) { n.crash(true) })
	case "readdress":
		// One at a time: if two servers move before the cluster has learned
		// either address, nobody can reach a quorum and raft is not to blame.
		if !hasServerIDs || !n.member || c.moving != nil && c.moving != n {
			return
		}
		c.moving = n
		n.crash(true)
		n.move()
		n.restart()
		rt.Go(0, func() { c.announce(r, q, n) })
	}
}

// announce keeps telling the cluster the new address of n until it commits.
func (c *cluster) announce(r *rt.Rand, q *requests, n *node) {
	moves := n.moves
	err := c.onLeader(r, q, c.plan.chaos, "add-voter", func(_ *node, x *raft.Raft) error {
		return membership(x, "add-voter", n).Error()
	})
	if err == nil && n.moves == moves && c.moving == n {
		c.moving = nil
	}
}

// move gives a stopped server a new address, as a container restart might.
func (n *node) move() {
	n.moves++
	n.addr = fmt.Sprintf("%s:%d", n.name, 1+n.moves)
}

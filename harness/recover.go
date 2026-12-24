package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/hashicorp/raft"
	"raftsim/rt"
)

// Progress bounds, in heartbeat timeouts. All are generous: a healthy cluster
// needs a few.
const (
	recoverBound = 60
	stableFor    = 20
	leaseBound   = 5 // in leader lease timeouts
)

var errNoLeader = errors.New("no leader")

// settle ends all faults and then checks that the cluster makes progress. It
// stops at the first violation.
func (c *cluster) settle(q *requests) {
	r := rt.NewRand(c.plan.seed, 3)
	c.quiet.Store(true)
	rt.Event("faults end")
	rt.Calm()
	c.net.heal()
	for _, n := range c.nodes {
		n.disk.calm()
		n.restart()
	}
	bound := recoverBound * c.plan.heartbeat
	steps := []func() bool{
		func() bool { return c.write(r, q, bound, "after faults") },
		func() bool { return c.readdress(r, q, bound) },
		func() bool { return c.converge(r, q, bound, "after faults") },
		func() bool { return c.transferStep(r, q, bound) },
		func() bool { return c.membershipStep(r, q, bound) },
		func() bool { return c.stable(r) },
		func() bool { return c.told(r) },
		func() bool { return c.leaseStep(r, bound) },
		func() bool { return c.write(r, q, bound, "after isolation") },
		func() bool { return c.answered(q, bound) },
		func() bool { return c.shutdownStep(q, bound) },
	}
	for _, step := range steps {
		if c.check.failed() || !step() {
			return
		}
	}
}

// poll retries f until it returns nil or the bound passes, and then returns
// its last error.
func (c *cluster) poll(bound time.Duration, f func() error) error {
	deadline := c.elapsed() + bound
	for {
		err := f()
		if err == nil || c.elapsed() > deadline || c.check.failed() {
			return err
		}
		time.Sleep(c.plan.heartbeat / 10)
	}
}

// stuck reports a missed bound. If a server keeps installing snapshots without
// getting any further, that is the failure, whichever step ran into it.
func (c *cluster) stuck(what string, err error) bool {
	if err == nil {
		return true
	}
	detail := what + ": " + generic(err.Error())
	for _, n := range c.nodes {
		if n.inc != nil && n.inc.loads.Load() >= 5 {
			detail = "snapshot loop: " + n.disk.atSnapshot()
			break
		}
	}
	c.check.report("progress", detail, "%s: %v", what, err)
	return false
}

// ask runs f on n and waits for the answer.
func (c *cluster) ask(q *requests, n *node, op string, wait time.Duration, f func(*raft.Raft) error) error {
	got := make(chan error, 1)
	if !q.call(n, op, f, func(err error) { got <- err }) {
		return errors.New("server is down")
	}
	select {
	case err := <-got:
		return err
	case <-time.After(wait):
		return errors.New("no answer to " + op)
	}
}

// write checks that some leader commits a new command in time.
func (c *cluster) write(r *rt.Rand, q *requests, bound time.Duration, when string) bool {
	seq := 0
	return c.stuck("no commit "+when, c.poll(bound, func() error {
		l := c.leader(r)
		if l == nil {
			return errNoLeader
		}
		seq++
		data := []byte(fmt.Sprintf("%s-%d", when, seq))
		return c.ask(q, l, "apply", 5*c.plan.heartbeat, func(x *raft.Raft) error {
			f := apply(x, data, c.plan.heartbeat)
			err := f.Error()
			if err == nil {
				c.check.acked(f.Index(), data)
			}
			return err
		})
	}))
}

// onLeader retries an administrative operation until it succeeds.
func (c *cluster) onLeader(r *rt.Rand, q *requests, bound time.Duration, op string, f func(*node, *raft.Raft) error) error {
	return c.poll(bound, func() error {
		l := c.leader(r)
		if l == nil {
			return errNoLeader
		}
		return c.ask(q, l, op, 10*c.plan.heartbeat, func(x *raft.Raft) error { return f(l, x) })
	})
}

// readdress tells the cluster the present address of servers that moved, as an
// operator would.
func (c *cluster) readdress(r *rt.Rand, q *requests, bound time.Duration) bool {
	for _, n := range c.nodes {
		if n.moves == 0 {
			continue
		}
		err := c.onLeader(r, q, bound, "add-voter", func(l *node, x *raft.Raft) error {
			_, all, err := members(l, x)
			if err != nil || !all[n.name] {
				return err
			}
			return membership(x, "add-voter", n).Error()
		})
		if !c.stuck("cannot update an address", err) {
			return false
		}
	}
	return true
}

// converge checks that every member of the cluster catches up with a leader.
func (c *cluster) converge(r *rt.Rand, q *requests, bound time.Duration, when string) bool {
	return c.stuck("replicas behind "+when, c.poll(bound, func() error {
		l := c.leader(r)
		if l == nil {
			return errNoLeader
		}
		var all map[string]bool
		err := c.ask(q, l, "read-config", 5*c.plan.heartbeat, func(x *raft.Raft) (err error) {
			_, all, err = members(l, x)
			return err
		})
		if err != nil {
			return err
		}
		want := l.inc.fsm.get()
		for _, n := range c.nodes {
			if all[n.name] && (n.inc == nil || n.inc.fsm.get().Index < want.Index) {
				return errors.New("a member lags")
			}
		}
		return nil
	}))
}

// transferStep checks that a leadership transfer ends, one way or the other,
// and leaves a cluster that accepts writes.
func (c *cluster) transferStep(r *rt.Rand, q *requests, bound time.Duration) bool {
	l := c.leader(r)
	if l == nil {
		return true
	}
	err := c.ask(q, l, "transfer", bound, transfer)
	if err != nil && err.Error() == "no answer to transfer" {
		return c.stuck("transfer", err)
	}
	return c.write(r, q, bound, "after transfer")
}

// membershipStep checks that a server can be removed and added back.
func (c *cluster) membershipStep(r *rt.Rand, q *requests, bound time.Duration) bool {
	l := c.leader(r)
	if l == nil {
		return true
	}
	n := c.nodes[r.IntN(len(c.nodes))]
	if n == l {
		return true
	}
	for _, op := range []string{"add-voter", "remove", "add-voter"} {
		err := c.onLeader(r, q, bound, op, func(l *node, x *raft.Raft) error {
			_, all, err := members(l, x)
			if err != nil || l == n || all[n.name] == (op == "add-voter") {
				return err
			}
			return membership(x, op, n).Error()
		})
		if !c.stuck("cannot "+op, err) {
			return false
		}
	}
	return c.converge(r, q, bound, "after membership change")
}

// stable checks that a healthy cluster keeps its leader and term.
func (c *cluster) stable(r *rt.Rand) bool {
	c.poll(5*c.plan.heartbeat, func() error {
		if c.leader(r) == nil {
			return errNoLeader
		}
		return nil
	})
	time.Sleep(5 * c.plan.heartbeat)
	was := c.leader(r)
	if was == nil {
		return c.stuck("unstable", errNoLeader)
	}
	_, term := role(was.inc.get())
	time.Sleep(stableFor * c.plan.heartbeat)
	if leader, now := role(was.inc.get()); !leader || now != term {
		return c.stuck("unstable", errors.New("leader changed without a fault"))
	}
	return true
}

// told checks that LeaderCh gave every server its present role.
func (c *cluster) told(*rt.Rand) bool {
	for _, n := range c.nodes {
		x := n.inc.get()
		if x == nil {
			continue
		}
		if leader, _ := role(x); leader != (n.inc.app.Load() == 2) {
			return c.stuck("LeaderCh", fmt.Errorf("role leader=%v was never delivered", leader))
		}
	}
	return true
}

// leaseStep cuts the leader off from every other voter and checks that it
// steps down, as the documentation of LeaderLeaseTimeout promises.
func (c *cluster) leaseStep(r *rt.Rand, bound time.Duration) bool {
	l := c.leader(r)
	if l == nil {
		return true
	}
	voters, _, err := members(l, l.inc.get())
	if err != nil || len(voters) < 3 {
		return true
	}
	var rest []*node
	for _, n := range c.nodes {
		if voters[n.name] {
			rest = append(rest, n)
		}
	}
	c.cutBetween([]*node{l}, rest)
	time.Sleep(leaseBound * c.plan.lease)
	defer c.net.repair()
	if leader, _ := role(l.inc.get()); leader {
		return c.stuck("lease", errors.New("a leader without a quorum did not step down"))
	}
	return true
}

// answered checks that no request is still open long after the faults ended.
func (c *cluster) answered(q *requests, bound time.Duration) bool {
	time.Sleep(bound / 4)
	if op := q.overdue(c.elapsed(), bound/4); op != "" {
		return c.stuck("request never answered", errors.New(op))
	}
	return true
}

func (c *cluster) shutdownStep(q *requests, bound time.Duration) bool {
	for _, n := range c.nodes {
		if n.inc.get() == nil {
			continue
		}
		err := c.ask(q, n, "shutdown", bound, func(x *raft.Raft) error { return x.Shutdown().Error() })
		if !c.stuck("shutdown", err) {
			return false
		}
	}
	return true
}

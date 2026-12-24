package main

import (
	"time"

	"raftsim/rt"
)

// plan is everything a seed decides before the run starts: cluster shape,
// raft settings, workload and fault rates. Each seed switches whole classes of
// faults and operations off, so that rare combinations are not drowned out by
// common ones ("swarm testing").
type plan struct {
	seed    uint64
	servers int // first members; one more server starts outside the cluster

	heartbeat     time.Duration // also the election timeout
	lease         time.Duration
	commit        time.Duration
	rpcTimeout    time.Duration
	snapInterval  time.Duration
	snapThreshold uint64
	trailing      uint64
	maxAppend     int
	noPreVote     bool
	batchApplyCh  bool
	batchFSM      bool
	noPipeline    bool
	noFastPath    bool
	gapless       bool
	logCache      int

	diskLatency time.Duration
	diskErrors  float64
	applyDelay  time.Duration
	netTail     float64
	netWorst    time.Duration

	chaos      time.Duration
	clients    int
	opEvery    time.Duration
	faultEvery time.Duration
	ops        map[string]int
	faults     map[string]int

	switchEvery float64
	stallEvery  float64
	stallMax    time.Duration
	slowEvery   float64
	slowPause   time.Duration
	slowFor     time.Duration
}

func pick[T any](r *rt.Rand, xs ...T) T { return xs[r.IntN(len(xs))] }

func chance(r *rt.Rand, p float64) bool { return r.Float64() < p }

func newPlan(seed uint64) *plan {
	r := rt.NewRand(seed, 1)
	hb := pick(r, time.Duration(100), 200, 300) * time.Millisecond
	p := &plan{
		seed:          seed,
		servers:       pick(r, 3, 3, 3, 4, 5),
		heartbeat:     hb,
		lease:         hb * pick(r, time.Duration(2), 4, 4) / 4,
		commit:        pick(r, time.Duration(5), 20) * time.Millisecond,
		rpcTimeout:    hb * pick(r, time.Duration(1), 3, 10),
		snapInterval:  hb * pick(r, time.Duration(1), 8, 40) / 4,
		snapThreshold: pick(r, uint64(4), 16, 1000),
		trailing:      pick(r, uint64(0), 1, 1, 4, 4, 16, 16, 1000),
		maxAppend:     pick(r, 1, 4, 64),
		noPreVote:     chance(r, 0.5),
		batchApplyCh:  chance(r, 0.3),
		batchFSM:      chance(r, 0.3),
		gapless:       features["MonotonicLogStore"] && chance(r, 0.1),
		noPipeline:    chance(r, 0.5),
		noFastPath:    chance(r, 0.25),
		logCache:      pick(r, 0, 0, 8, 64),
		diskLatency:   pick(r, time.Duration(0), 1, 5) * time.Millisecond,
		applyDelay:    pick(r, time.Duration(0), 0, 1) * time.Millisecond,
		netTail:       pick(r, 0, 0.01, 0.1),
		netWorst:      hb * pick(r, time.Duration(1), 3) / 2,
		chaos:         hb * 100,
		clients:       pick(r, 1, 3),
		opEvery:       pick(r, time.Duration(5), 5, 20, 60) * time.Millisecond,
		faultEvery:    hb * pick(r, time.Duration(2), 5, 12),
		switchEvery:   pick(r, 5.0, 30, 200),
		stallEvery:    pick(r, 0.0, 300, 300, 3000),
		stallMax:      hb * pick(r, time.Duration(1), 4) / 4,
		slowEvery:     pick(r, 0.0, 300, 1000, 1000),
		slowPause:     hb / pick(r, time.Duration(5), 20),
		slowFor:       hb * pick(r, time.Duration(1), 4, 4),
	}
	if chance(r, 0.15) {
		p.diskErrors = 0.003
	}
	p.ops = map[string]int{"apply": 40}
	for _, op := range []string{"barrier", "verify", "snapshot", "transfer", "transfer-to", "restore", "reload", "read-config"} {
		if chance(r, 0.4) {
			p.ops[op] = 3
		}
	}
	if chance(r, 0.3) {
		p.ops["membership"] = 4
	}
	p.faults = map[string]int{}
	for _, f := range []string{"split", "isolate", "one-way", "cut-link", "slow-link", "reset", "crash", "shutdown", "readdress"} {
		if chance(r, 0.5) {
			p.faults[f] = 1
		}
	}
	if p.ops["membership"] > 0 {
		delete(p.faults, "readdress") // together they can leave no reachable quorum
	}
	p.faults["heal"] = 1 + len(p.faults)/2
	return p
}

// tags names the features this seed uses, for analysis.
func (p *plan) tags() []string {
	var t []string
	add := func(on bool, name string) {
		if on {
			t = append(t, name)
		}
	}
	add(!p.noPipeline, "pipeline")
	add(!p.noFastPath, "fast-path")
	add(!p.noPreVote, "pre-vote")
	add(p.snapThreshold < 1000 || p.ops["snapshot"]+p.ops["reload"] > 0, "snapshots")
	add(p.diskErrors > 0, "disk-errors")
	add(p.gapless, "gapless")
	add(p.ops["transfer"]+p.ops["transfer-to"] > 0, "transfer")
	add(p.ops["membership"] > 0, "membership")
	add(p.ops["restore"] > 0, "restore")
	add(p.faults["readdress"] > 0, "readdress")
	return t
}

// calm turns every fault off, to smoke-test a build.
func (p *plan) calm() {
	p.faults = map[string]int{"heal": 1}
	p.ops = map[string]int{"apply": 1}
	p.diskErrors, p.netTail, p.stallEvery, p.slowEvery = 0, 0, 0, 0
}

// draw picks a key with probability proportional to its weight. Keys are tried
// in the order given, never in map order.
func draw(r *rt.Rand, weights map[string]int, order []string) string {
	total := 0
	for _, k := range order {
		total += weights[k]
	}
	n := r.IntN(total)
	for _, k := range order {
		if n -= weights[k]; n < 0 {
			return k
		}
	}
	panic("unreachable")
}

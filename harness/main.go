// Command harness runs one hashicorp/raft cluster per seed under random faults
// and prints one JSON line per seed.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"syscall"
	"time"

	"raftsim/rt"
)

var verbose bool

// outcome is the result of one seed.
type outcome struct {
	Seed      uint64     `json:"seed"`
	Violation *violation `json:"violation,omitempty"`
	Tags      []string   `json:"tags,omitempty"`
	Hash      string     `json:"hash,omitempty"`
	Steps     uint64     `json:"steps,omitempty"`
	VirtualMS int64      `json:"virtual_ms"`
	CPUMS     float64    `json:"cpu_ms"` // process CPU time up to this seed
	Stuck     bool       `json:"stuck,omitempty"`
}

func cpu() float64 {
	var u syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &u)
	return float64(u.Utime.Nano()+u.Stime.Nano()) / 1e6
}

func runSeed(seed uint64, faults bool, trace, logs io.Writer) outcome {
	p := newPlan(seed)
	if !faults {
		p.calm()
	}
	c := &cluster{plan: p, logs: logs}
	c.check = newChecker(c)
	opt := rt.Options{Seed: seed, SwitchEvery: p.switchEvery, StallEvery: p.stallEvery, StallMax: p.stallMax,
		SlowEvery: p.slowEvery, SlowPause: p.slowPause, SlowFor: p.slowFor, OnPanic: c.panicked}
	if trace != nil {
		opt.Trace = func(line string) { fmt.Fprintln(trace, line) }
	}
	var virtual time.Duration
	res := rt.Run(opt, func() {
		c.run()
		virtual = c.elapsed()
	})
	o := outcome{Seed: seed, Violation: c.check.first, Tags: p.tags(), Steps: res.Steps, VirtualMS: virtual.Milliseconds(), Stuck: res.Stuck, CPUMS: cpu()}
	if rt.Deterministic {
		o.Hash = fmt.Sprintf("%016x", res.Hash)
	}
	return o
}

// run is the life of one cluster: start, chaos, recovery.
func (c *cluster) run() {
	p := c.plan
	c.start = time.Now()
	c.net = newNetwork(rt.NewRand(p.seed, 10))
	c.net.tail, c.net.worst = p.netTail, p.netWorst
	for i := 0; i <= p.servers; i++ {
		n := &node{c: c, name: fmt.Sprintf("n%d", i+1), member: i < p.servers}
		n.addr = n.name + ":1"
		n.disk = newDisk(rt.NewRand(p.seed, 20+uint64(i)))
		n.disk.latency, n.disk.errRate, n.disk.gapless = p.diskLatency, p.diskErrors, p.gapless
		c.nodes = append(c.nodes, n)
	}
	for _, n := range c.nodes {
		n.boot()
	}
	q := &requests{open: map[int]request{}}
	rt.Go(0, func() {
		for {
			for _, n := range c.nodes {
				if inc := n.inc; inc.get() != nil {
					c.check.sample(inc, inc.get())
				}
			}
			time.Sleep(p.heartbeat / 20)
		}
	})
	for i := range p.clients {
		rt.Go(0, func() { c.client(i, q) })
	}
	c.nemesis(q)
	c.settle(q)
}

func main() {
	from := flag.Uint64("from", 1, "first seed")
	count := flag.Uint64("count", 1, "number of seeds")
	faults := flag.Bool("faults", true, "inject faults")
	trace := flag.Bool("trace", false, "print every scheduling decision")
	events := flag.Bool("events", false, "print events only")
	raftLog := flag.Bool("log", false, "include raft's own log")
	stacks := flag.Bool("stacks", false, "print all goroutine stacks after each seed")
	flag.Parse()
	verbose = *trace || *events
	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	for seed := *from; seed < *from+*count; seed++ {
		var tr io.Writer
		if verbose {
			tr = out
		}
		if *events {
			tr = &onlyEvents{out}
		}
		logs := io.Discard
		if *raftLog {
			logs = &raftLines{out}
		}
		o := runSeed(seed, *faults, tr, logs)
		if *stacks {
			buf := make([]byte, 1<<24)
			out.Write(buf[:runtime.Stack(buf, true)])
		}
		b, _ := json.Marshal(o)
		out.Write(append(b, '\n'))
		out.Flush()
	}
}

// onlyEvents drops the scheduler's own lines.
type onlyEvents struct{ w io.Writer }

func (e *onlyEvents) Write(p []byte) (int, error) {
	if f := strings.Fields(string(p)); len(f) == 4 && f[1] == "run" {
		return len(p), nil
	}
	return e.w.Write(p)
}

// raftLines drops the wall-clock stamp that raft's logger puts first.
type raftLines struct{ w io.Writer }

func (l *raftLines) Write(p []byte) (int, error) {
	line := string(p)
	if _, rest, ok := strings.Cut(line, " "); ok {
		line = rest
	}
	fmt.Fprint(l.w, "    raft ", line)
	return len(p), nil
}

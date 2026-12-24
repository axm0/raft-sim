// Package detrt is a small deterministic runtime for Go code.
//
// Every goroutine of the program under test becomes a coroutine. Exactly one
// runs at a time, and a seeded random generator decides which one runs next, so
// a seed fixes the whole interleaving. Time is virtual: it moves only when the
// scheduler moves it. Package rewrite turns ordinary Go source into calls to
// this package.
package detrt

import (
	"container/heap"
	"fmt"
	"iter"
	"math/rand/v2"
	"runtime/debug"
	"time"
)

// Options control how the scheduler explores interleavings.
type Options struct {
	Seed uint64
	// SwitchEvery is the mean number of scheduling points between forced
	// switches to another runnable goroutine. Zero disables them.
	SwitchEvery float64
	// StallEvery is the mean number of scheduling points between stalls, where
	// one goroutine is paused for a random virtual time while the rest go on.
	StallEvery float64
	// StallMax bounds one stall.
	StallMax time.Duration
	// SlowEvery is the mean number of scheduling points between slow spells. In
	// one, a single goroutine pauses for up to SlowPause at each of its
	// scheduling points, for SlowFor of virtual time.
	SlowEvery          float64
	SlowPause, SlowFor time.Duration
	// OnPanic is called when a goroutine of a non-zero group panics.
	OnPanic func(group int, value any, stack string)
	// Trace, when set, receives one line per scheduling decision.
	Trace func(line string)
}

// stepCost is the virtual time one scheduling point takes. It is not zero, so
// that a busy loop cannot stop the clock.
const stepCost = 200 * time.Nanosecond

type gor struct {
	id     int
	group  int
	dead   bool
	next   func() (struct{}, bool)
	yield  func(struct{}) bool
	queued bool
}

type sched struct {
	opt     Options
	rng     *rand.Rand
	now     time.Duration
	runq    []*gor
	all     []*gor
	cur     *gor
	timers  timerHeap
	seq     uint64
	steps   uint64
	hash    uint64
	noYield int
	toFlip  uint64
	toStall uint64
	toSlow  uint64
	slow    *gor
	slowEnd time.Duration
	stop    bool
	chans   uint64
}

// s is the running simulation. A process runs one simulation at a time. Before
// the first one starts, an idle one serves package initialisers.
var s = &sched{rng: rand.New(rand.NewPCG(1, 1)), noYield: 1}

// Epoch is the wall-clock time at which every simulation starts.
var Epoch = time.Unix(1_700_000_000, 0).UTC()

// Result describes a finished simulation.
type Result struct {
	Hash     uint64 // hash of every scheduling decision and event
	Steps    uint64
	Virtual  time.Duration
	Deadlock bool // nothing could run before the main function returned
}

// Run executes main and everything it starts under one seed.
func Run(opt Options, main func()) Result {
	s = &sched{opt: opt, rng: rand.New(rand.NewPCG(opt.Seed, 0x9e3779b97f4a7c15)), hash: 14695981039346656037}
	s.toFlip = s.gap(opt.SwitchEvery)
	s.toStall = s.gap(opt.StallEvery)
	s.toSlow = s.gap(opt.SlowEvery)
	done := false
	spawn(0, func() { main(); done = true; s.stop = true })
	s.loop()
	return Result{Hash: s.hash, Steps: s.steps, Virtual: s.now, Deadlock: !done}
}

func (s *sched) loop() {
	for !s.stop {
		for len(s.timers) > 0 && s.timers[0].when <= s.now {
			heap.Pop(&s.timers).(*timer).fire()
		}
		if len(s.runq) == 0 {
			if len(s.timers) == 0 {
				return
			}
			s.now = s.timers[0].when
			continue
		}
		i := s.rng.IntN(len(s.runq))
		g := s.runq[i]
		last := len(s.runq) - 1
		s.runq[i] = s.runq[last]
		s.runq = s.runq[:last]
		g.queued = false
		if g.dead {
			continue
		}
		s.cur = g
		s.mix(uint64(g.id), uint64(s.now))
		if s.opt.Trace != nil {
			s.opt.Trace(fmt.Sprintf("%d run g%d group%d", s.now, g.id, g.group))
		}
		g.next()
		s.cur = nil
	}
}

func (s *sched) mix(vs ...uint64) {
	for _, v := range vs {
		s.hash = (s.hash ^ v) * 1099511628211
		s.hash ^= s.hash >> 29
	}
}

// gap draws the number of scheduling points until the next forced event.
func (s *sched) gap(mean float64) uint64 {
	if mean <= 0 {
		return 1 << 62
	}
	return 1 + uint64(s.rng.ExpFloat64()*mean)
}

func spawn(group int, f func()) {
	g := &gor{id: len(s.all), group: group}
	s.all = append(s.all, g)
	g.next, _ = iter.Pull(func(yield func(struct{}) bool) {
		g.yield = yield
		defer func() {
			if v := recover(); v != nil {
				stack := string(debug.Stack())
				if g.group == 0 || s.opt.OnPanic == nil {
					panic(fmt.Sprintf("panic in simulation goroutine: %v\n%s", v, stack))
				}
				g.dead = true
				s.opt.OnPanic(g.group, v, stack)
			}
		}()
		f()
	})
	s.ready(g)
}

func (s *sched) ready(g *gor) {
	if g.dead || g.queued {
		return
	}
	g.queued = true
	s.runq = append(s.runq, g)
}

// park blocks the current goroutine until something calls ready on it.
func (s *sched) park() {
	if s.noYield > 0 {
		panic("detrt: blocking operation inside an atomic section")
	}
	s.cur.yield(struct{}{})
}

// Go starts f as a goroutine in the group of its creator.
func Go(f func()) {
	Yield()
	spawn(s.cur.group, f)
}

// GoGroup starts f in the given group. Groups are the unit of Kill; group 0 is
// the test harness itself.
func GoGroup(group int, f func()) { spawn(group, f) }

// Kill stops every goroutine of a group for good, as a power cut would.
func Kill(group int) {
	for _, g := range s.all {
		if g.group == group {
			g.dead = true
		}
	}
}

// Yield is a scheduling point.
func Yield() {
	if s.noYield > 0 {
		return
	}
	s.steps++
	s.now += stepCost
	s.toFlip--
	s.toStall--
	s.toSlow--
	if s.toSlow == 0 {
		s.toSlow = s.gap(s.opt.SlowEvery)
		if s.cur.group != 0 {
			s.slow, s.slowEnd = s.cur, s.now+s.opt.SlowFor
		}
	}
	if s.cur == s.slow {
		if s.now < s.slowEnd {
			Sleep(time.Duration(s.rng.Float64() * float64(s.opt.SlowPause)))
			return
		}
		s.slow = nil
	}
	if s.toStall == 0 {
		s.toStall = s.gap(s.opt.StallEvery)
		if s.cur.group != 0 {
			d := time.Duration(s.rng.Float64() * s.rng.Float64() * float64(s.opt.StallMax))
			Sleep(d)
			return
		}
	}
	if s.toFlip == 0 {
		s.toFlip = s.gap(s.opt.SwitchEvery)
		if len(s.runq) > 0 || (len(s.timers) > 0 && s.timers[0].when <= s.now) {
			s.ready(s.cur)
			s.park()
		}
	}
}

// Atomic runs f with no scheduling point inside. f must not block.
func Atomic(f func()) {
	s.noYield++
	defer func() { s.noYield-- }()
	f()
}

// Enter and Exit bracket an atomic section by hand.
func Enter() { s.noYield++ }
func Exit()  { s.noYield-- }

// Event adds text to the trace hash, and to the trace when one is kept.
func Event(text string) {
	for i := 0; i < len(text); i++ {
		s.hash = (s.hash ^ uint64(text[i])) * 1099511628211
	}
	s.mix(uint64(s.now))
	if s.opt.Trace != nil {
		s.opt.Trace(fmt.Sprintf("%d %s", s.now, text))
	}
}

// Rand returns the generator that drives the simulation.
func Rand() *rand.Rand { return s.rng }

// Elapsed is the virtual time since the start of the simulation.
func Elapsed() time.Duration { return s.now }

// Calm ends stalls and slow spells for the rest of the run. Switching goes on.
func Calm() {
	s.opt.StallEvery, s.toStall = 0, 1<<62
	s.opt.SlowEvery, s.toSlow = 0, 1<<62
	s.slow = nil
}

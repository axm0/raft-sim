//go:build sim

package rt

import "raftsim/detrt"

// Deterministic reports whether a seed fixes the whole run.
const Deterministic = true

func Run(o Options, main func()) Result {
	r := detrt.Run(detrt.Options{Seed: o.Seed, SwitchEvery: o.SwitchEvery, StallEvery: o.StallEvery,
		StallMax:  o.StallMax,
		SlowEvery: o.SlowEvery, SlowPause: o.SlowPause, SlowFor: o.SlowFor, OnPanic: o.OnPanic, Trace: o.Trace}, main)
	return Result{Hash: r.Hash, Steps: r.Steps, Virtual: r.Virtual, Stuck: r.Deadlock}
}

func Go(group int, f func()) { detrt.GoGroup(group, f) }
func Kill(group int)         { detrt.Kill(group) }
func Calm()                  { detrt.Calm() }
func Atomic(f func())        { detrt.Atomic(f) }
func Event(text string)      { detrt.Event(text) }

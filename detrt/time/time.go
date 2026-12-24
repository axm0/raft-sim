// Package time replaces the standard package in rewritten code. Clocks and
// timers are virtual; pure types and helpers are the real ones.
package time

import (
	"time"

	"raftsim/detrt"
)

type (
	Duration = time.Duration
	Time     = time.Time
	Month    = time.Month
	Location = time.Location
	Timer    = detrt.Timer
	Ticker   = detrt.Ticker
)

const (
	Nanosecond  = time.Nanosecond
	Microsecond = time.Microsecond
	Millisecond = time.Millisecond
	Second      = time.Second
	Minute      = time.Minute
	Hour        = time.Hour
	RFC3339     = time.RFC3339
	RFC3339Nano = time.RFC3339Nano
)

var UTC = time.UTC

func Now() Time                                { return detrt.Now() }
func Since(t Time) Duration                    { return detrt.Now().Sub(t) }
func Until(t Time) Duration                    { return t.Sub(detrt.Now()) }
func Sleep(d Duration)                         { detrt.Sleep(d) }
func NewTimer(d Duration) *Timer               { return detrt.NewTimer(d) }
func NewTicker(d Duration) *Ticker             { return detrt.NewTicker(d) }
func After(d Duration) *detrt.Chan[Time]       { return detrt.NewTimer(d).C }
func AfterFunc(d Duration, f func()) *Timer    { return detrt.AfterFunc(d, f) }
func Unix(sec, nsec int64) Time                { return time.Unix(sec, nsec) }
func ParseDuration(v string) (Duration, error) { return time.ParseDuration(v) }

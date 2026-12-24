# raft-sim

**Question.** [HashiCorp Raft](https://github.com/hashicorp/raft) is the library
that Consul, Nomad and Vault use to keep several servers in agreement. In 2026 a
commercial testing service [found three serious bugs in
it](https://antithesis.com/blog/2026/finding-bugs-in-raft-implementations/). Can a
free simulator on one laptop find those bugs, and does it also find real bugs it
was never adjusted for?

<!-- RESULT -->

## How it works

Bugs in Raft need bad luck: a message arrives late while a disk is slow and a
server restarts. A normal test cannot repeat that luck. This one can.

- **One seed fixes everything.** Raft's source is downloaded and rewritten so that
  each goroutine, channel, lock, atomic, timer and random number goes through a
  small scheduler (`detrt/`). It runs one goroutine at a time and picks the next
  from a seeded random generator. Time is virtual, so a minute of cluster time
  takes a fraction of a second. The same seed gives the same run, step by step.
- **Each seed is one cluster under attack.** Three to five servers talk over a
  simulated network and write to simulated disks. The seed picks the settings, the
  client requests, and the faults: crashes, partitions, slow links, disk errors,
  paused goroutines, membership changes, and so on (`harness/`).
- **Checkers watch all servers at once** (`harness/check.go`). They fail a run when
  - two servers lead in one term (*election safety*),
  - two logs disagree about an entry (*log matching*),
  - a new leader lacks a committed entry (*leader completeness*),
  - two servers apply different commands, or one goes back (*state-machine safety*),
  - or, once all faults have ended, the cluster does not recover within 60
    heartbeat timeouts (*progress*, `harness/recover.go`).

**The baseline** is the same harness, faults, checkers and CPU budget, but with
Go's own scheduler in charge. It runs inside `testing/synctest`, so it has virtual
time too and is about as fast. What it lacks is control over the order of
goroutines, and replay.

## Rules fixed in advance

[PLAN.md](PLAN.md) was committed before any search. The fault mix was adjusted on
issues 695, 696 and 697 only. Then the code was frozen (`git tag freeze`) and run
on the bugs in [HELDOUT.md](HELDOUT.md), which lists every candidate from the
project's history and why some were left out.

A bug counts as found only if one kind of failure shows up in the version before
the fix, never in the fixed version under the same budget, often enough that chance
is a poor explanation (Fisher's exact test, p < 0.001), and its first seed replays to
the same trace.

<!-- TABLE -->

## Try it

You need Go 1.26 or later and git. The first run downloads raft.

```sh
go build -o bin/raftsim ./cmd/raftsim

# Replay one seed. It prints every event up to the failure.
./bin/raftsim replay -set 696 -seed 35

# The same seed with the proposed fix, and with raft's own log.
./bin/raftsim replay -set 696 -seed 35 -side after -log

# Search any version for five CPU-minutes.
./bin/raftsim build -rev v1.7.3
```

<!-- REPLAY -->

To repeat the whole experiment (several hours on five cores):

```sh
go test ./...
./bin/raftsim search -set heldout -tool sim,native -out results/heldout -workers 5
./bin/raftsim report -set heldout -tool sim,native -out results/heldout
./bin/raftsim verify -set heldout -out results/heldout
```

`results/` holds the outcome of every seed, so `report` works without a new search.

## Limits

<!-- LIMITS -->

## What existed before

- [go-dst-kit](https://github.com/prince776/go-dst-kit) runs hashicorp/raft in a
  deterministic simulator and had already hit issues 695 and 696, and several other
  open bugs. It says it did not find 697 by search.
- [faultline](https://github.com/hmdsefi/faultline) is a general simulator for Go
  with a ready harness for etcd's raft. Its FAQ lists hashicorp/raft among the
  harnesses it does not have. Its scheduler does not treat `sync/atomic` operations
  as points where goroutines can switch, and issue 695 is a race between them.
- [mangosim](https://github.com/escoza/mangosim) and
  [seedfall](https://github.com/kunalgoesbyken/seedfall) have run on
  hashicorp/raft too. mangosim found issues 754 and 767.

So a simulator that finds bugs in this library is not new. The part I did not find
elsewhere is the measurement: a frozen simulator, a list of historical bugs fixed
in advance, both sides of every fix, and a baseline with the same budget.

## Licence

MPL-2.0, like hashicorp/raft. Raft's source is not in this repository. The build
step downloads it, rewrites a private copy under `.work/`, and adds one small file
(`harness/probe.go.txt`) that reads a server's role and term.

# raft-sim

raft-sim runs [HashiCorp Raft](https://github.com/hashicorp/raft), the consensus library
in Consul, Nomad and Vault, inside a simulator where one seed fixes every goroutine
switch, message delay and crash, so a failure can be replayed. `./demo.sh` shows
that on a known bug (output shortened):

```text
1. Seed 45, on raft before the fix
   33.3 s: FAILURE, no commit after faults: leadership transfer in progress
   steps 809684, hash dcb78e26dac1b90d
2. The same seed again, in a new process
   steps 809684, hash dcb78e26dac1b90d
3. The same seed with the proposed fix (hashicorp/raft pull request 708)
   no failure
```

The hash covers the whole path of a run. `results/` has one for each of the simulator's 270,000 seeds,
and CI replays eight of them, one for each bug it found, on Linux x86-64, Linux ARM64 and macOS.

On 34 older bugs that it was not tuned on, all known and fixed, the simulator found 6 and a baseline
using Go's own scheduler found 5, so controlling the schedule gave no clear gain in bugs found.

## Score

I tuned it on [three bugs found by Antithesis](https://antithesis.com/blog/2026/finding-bugs-in-raft-implementations/)
and it finds two. Then I froze it and tried the 34 older bugs. **Both targets I had set in advance
were missed.**

| | simulator | baseline: Go's own scheduler |
|---|---|---|
| Tuned bugs found (695, 696, 697) | 2 of 3 | 1 of 3 |
| Held-out bugs found | **6 of 34** (18%, 95% interval 8% to 34%) | **5 of 34** (15%, 6% to 30%) |
| without the 8 bugs that a part of the harness was made for | 3 of 26 (12%, 4% to 29%) | 2 of 26 (8%, 2% to 24%) |
| without 2 bugs that my own rule should have left out ([Limits](#limits)) | 5 of 32 (16%, 7% to 32%) | 4 of 32 (13%, 5% to 28%) |
| Same test with nothing to find (control) | 0 of 34 | 0 of 34 |
| Same seed gives the same run | yes | no |

- Pass mark for "finds bugs it was not tuned on": lower end of the interval at least
  25%. **Failed** (8%).
- Pass mark for "the scheduler helps": interval of the difference above zero.
  **Failed** (+0 to +9 points).

**Why write this if Go's scheduler finds nearly as many bugs?** For replay: the baseline can hit a
failure but cannot replay it, and here one seed brings it back step by step. It also reaches one
kind of failure that the baseline almost never does: before the fix `d68b78b`, two logs disagreed in
105 of 2,500 seeds, against 1. That is mostly one race, and I counted it only after seeing the
[results](#results). To find bugs without replay, the baseline does about as well.

## How it works

Bugs in Raft need bad luck: a message arrives late while a disk is slow and a
server restarts. A normal test cannot repeat that luck. This one can.

```mermaid
flowchart TB
    seed(["Seed"])
    src["Raft's source<br/>at one commit"]
    plan["Plan<br/>settings, requests, faults<br/>(harness/plan.go)"]
    sched["Scheduler and<br/>virtual clock<br/>(detrt/)"]
    raft["Raft servers<br/>rewritten to run<br/>on the scheduler"]
    world["Simulated network<br/>and disks<br/>(harness/net.go, disk.go)"]
    check["Checkers<br/>safety and progress<br/>(harness/check.go, recover.go)"]
    out["Failure or none,<br/>and a trace hash"]
    seed --> sched
    seed --> plan
    src -- "rewrite/" --> raft
    sched -- "picks who runs next" --> raft
    plan -- "requests,<br/>crashes" --> raft
    plan -- "cuts, delays,<br/>disk errors" --> world
    raft <-- "messages,<br/>log writes" --> world
    raft -- "applied commands" --> check
    world -- "log writes" --> check
    check --> out
    out -. "replay: same seed,<br/>same hash" .-> seed
```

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
  - raft panics, unless a simulated disk error came first (raft panics on purpose then),
  - or, once all faults have ended, the cluster does not recover within 60
    heartbeat timeouts, a request never gets an answer, or a leader that is cut off
    from its majority does not step down (*progress*, `harness/recover.go`).

**The baseline** is the same harness, checkers, number of seeds, and network, disk and
crash faults, but with Go's own scheduler in charge. It has no paused or slowed
goroutines, because those need control of the scheduler. It runs inside `testing/synctest`, so it has virtual
time too and is about as fast (0.14 CPU-seconds per seed, against 0.11). What it lacks
is control over the order of goroutines, those pauses, and replay.

## The failure in the demo

The demo needs macOS or Linux, Go 1.26 or later, and git. The first run downloads and compiles
raft, which takes a minute or two. After that it takes about a second.

This is [issue 696](https://github.com/hashicorp/raft/issues/696). A leader starts to hand
its role to another server and loses the role before that ends. The goroutine that does the
hand-over stays blocked, so the "transfer in progress" flag stays set. When the same server
leads again, it refuses every write, although all faults are over. The hash covers every
scheduling decision and every event, so an equal hash means that the replay took the same path.

One seed that passes does not prove a fix. For that, look at the 2,500 seeds in the
[results](#results): 80 fail before this fix and none after it.

## Rules fixed in advance

[PLAN.md](PLAN.md) was committed before any tuning. It was changed during tuning, and
every change is listed there with its reason. The fault mix was adjusted on
issues 695, 696 and 697 only. Then the code was frozen (`git tag freeze`) and run
on the bugs in [HELDOUT.md](HELDOUT.md), which lists every candidate from the
project's history and why some were left out.

A bug counts as found only if one kind of failure shows up in the version before
the fix, never in the fixed version under the same budget, often enough that chance
is a poor explanation (Fisher's exact test, p < 0.001 over all seeds, and stricter
within groups of seeds), and its first seed replays to
the same trace.

## Results

500 seeds in each of 5 repetitions, for each version and tool: 370,000 seeds, plus
170,000 for the control. "Failing" counts seeds with the failure in the last column.

| bug | what was wrong | simulator: failing before, after | seeds to first (median) | baseline | failure |
|---|---|---|---|---|---|
| 695 (tuned) | Heartbeats race with the main loop | **17, 0** of 2,500 | 113 | 3, 0: too few † | log matching |
| 696 (tuned) | Stuck leadership transfer blocks writes | **80, 0** of 2,500 | 23 | **79, 0** (33) | no commit after faults |
| 697 (tuned) | Snapshot install keeps conflicting entries | 9, 0: too few, needs 10 | 179 | 6, 0: too few | endless snapshot loop |
| `7f565bb` ‡ | Last log index goes stale | **353, 0** of 2,500 | 9 | **258, 0** of 1,759 (5) | panic: log not found |
| `fe8cdcd` | Commits and restores out of order | **174, 0** of 2,500 | 7 | **78, 0** (32) | commands out of order |
| `a65e906` * | User restore strands older commits | **467, 0** of 2,500 | 4 | **506, 0** (2) | request never answered |
| `6e41709` * | Leader lease counts servers without a vote | **39, 0** of 2,500 | 26 | **49, 0** (29) | leader does not step down |
| `e8ce96e` * | Candidate drops a transfer request | **12, 0** of 2,500 | 110 | **10, 0** (362) | request never answered |
| `d68b78b` | Gaps in the leadership transfer | **13, 0** of 317 | 114 | 8, 0: too few † | log matching |

Rows with fewer than 2,500 seeds hold only in a group of seeds that leaves out one
feature (PLAN.md, item 1). Over all 2,500 seeds, log matching for `d68b78b` went from 105
to 2, not to 0.

`d68b78b` is the only held-out bug that the simulator found and the baseline did not, and it was
found through the race of issue 695, which I had tuned on. I followed one of the 13 seeds, 97,
step by step. A heartbeat on another goroutine takes the lead and the old term away from a
server. Its main goroutine then still writes 51 waiting client entries, under the new
leader's term.

The fix has two halves. Only one matters here: after a transfer, the leader refuses writes
until it stops leading, and that closes most of the window for the race. With only that half,
2 of 2,500 seeds still fail this way; with only the other half, 113 do.

† The baseline's best evidence was another kind of failure; see RESULTS.md.
\* A part of the harness was made with this bug in mind; see HELDOUT.md. The other 28
held-out bugs were missed by both tools. [RESULTS.md](RESULTS.md) has every row.

‡ Should not have been on the list; see [Limits](#limits).

**Why so many misses?** One reason is the rule, and one is the library. Many versions
have other bugs that fail in the same way, and the harness causes some failures itself
([Limits](#limits)). So a failure that a fix makes much rarer still turns up after it, and
the rule then says "missed". For `6b4e320`, for example, 38 of 2,500 seeds accepted a
write after the faults and then had no leader while the other servers caught up. After
the fix, 2 did. (This page used to say that 38 and 2 seeds "ended without a leader". That
was wrong: over every kind of failure without a leader, it is 194 and 148.) Counting
such significant drops, which I did only after seeing the results, adds 8 bugs for the
simulator and 11 for the baseline; in the control it adds 1 and 0. It does not make the
simulator look better than the baseline.

**One kind of failure does depend on the scheduler.** Before the fix `d68b78b`, two logs
disagreed in 105 of 2,500 seeds in the simulator and in 1 with the baseline. For issue 695
it was 17 and 0. I counted this only after seeing the results, and it is mostly one race,
that of issue 695.

Failures on the version of raft I tuned on, among them a crash when a server shuts down
during a restore, are in [FINDINGS.md](FINDINGS.md).

## Try it

```sh
go build -o bin/raftsim ./cmd/raftsim

# Replay one seed. It prints about 12,000 events; the last lines are the failure.
./bin/raftsim replay -set 696 -seed 45 | tail -n 3

# The same seed with the proposed fix, and with raft's own log.
./bin/raftsim replay -set 696 -seed 45 -side after -log | tail -n 3
```

To replay any other bug, give its id and seed: 695 seed 256, 696 seed 45, `7f565bb`
seed 9, `fe8cdcd` seed 21, `a65e906` seed 1, `6e41709` seed 179, `e8ce96e` seed 449,
`d68b78b` seed 97. All eight gave the same trace hash when run again (`raftsim
verify`). The baseline cannot replay, since Go's own scheduler is not repeatable.

Repeating the whole experiment takes about four hours with five processes. The simulator,
harness and checks are the same as at the tag `freeze`. Later commits change only the
report, how `verify` treats missing results, the documents, the tests, path quoting in the
build, how the build downloads raft, and a `go.mod` that keeps `harness/` out of `go test`,
and add the demo, the CI workflow and the small program in `findings/`.
The tests need up to about 2.8 GB of memory:

```sh
go test ./...
# A new folder, because search skips results that already exist.
./bin/raftsim search -set tuned -tool sim,native -out mine/tuned
./bin/raftsim search -set heldout -tool sim,native -out mine/heldout
./bin/raftsim search -set heldout -tool sim,native -out mine/heldout -control
./bin/raftsim report -set heldout -tool sim,native -out mine/heldout
./bin/raftsim verify -set heldout -out mine/heldout
```

`results/` holds the outcome of every seed, so `report` works without a new search.

## Limits

- **I had read the history.** I chose the held-out bugs from the commit log before the
  harness was finished, so its faults and checks are not blind to them. Eight bugs with a
  direct link are marked. I also ran one held-out version with faults before the freeze
  by mistake, without looking at the outcome (PLAN.md, item 15).
- **Two of the 34 should not be on the list.** `7f565bb` and `163a55f` each correct an earlier
  commit of the same pull request (113 and 102), so neither bug was ever in a merged version.
  HashiCorp's review caught the first one. HELDOUT.md leaves out two other commits for this
  reason, and I missed these. PLAN.md says that no bug leaves the set after its results are
  seen, so the counts keep them. Without them it is 5 of 32 for the simulator and 4 of 32 for
  the baseline, and both pass marks still fail.
- **"Missed" means missed within 2,500 seeds**, by a strict rule. It does not mean that a
  bug cannot be reached.
- **A found bug is matched by its failure, not by its cause.** In the seeds compared,
  the failure stops with the fix, but I did not trace every one of them to the changed lines.
- **Some failures come from the harness, not from raft.** If a server is still shutting
  down when the faults end, the harness never starts it again, and the run usually fails
  with "a member lags" (`raftsim replay -set 695 -seed 181`). A server was left down like this
  in 1,402 of 33,215 runs that failed to make progress, not counting runs that failed only
  in the final shutdown. When I leave those 1,402 out and judge again, the simulator finds the
  same bugs, 2 of 3 and 6 of 34. The softer count of significant drops goes from 8 to 9. I
  could not do this for the baseline, because its runs cannot be repeated.

  Some seeds also ask for more writes than the simulated disks can take. With all faults off,
  49 of 2,000 seeds on upstream `dd4346d` still fail. For example:
  `$(./bin/raftsim build -rev dd4346d) -from 3 -faults=false`. All 49 pass when each client writes
  every 60 ms on average and not every 5 ms (a one-line change in `harness/plan.go`, not in
  this repository). Both sides of a fix run the same harness.
- **The fixes for 695, 696 and 697 are open pull requests** (753, 708, 735). They are not
  official.
- **The network, disks and state machine are models.** Real files, TCP and TLS are not
  tested. Disk writes are all or nothing.
- **Exact replay is checked on a few platforms, not guaranteed on all.** The results come
  from Go 1.27 on Apple silicon. I ran some of their seeds again elsewhere, and each one gave
  the same hash and the same failure, or none:

  | platform | Go | seeds run again |
  |---|---|---|
  | a second Apple silicon Mac | 1.27.5 | 3,000 |
  | Linux on x86-64 | 1.27.5 | 31,000, from all 37 bugs |
  | Linux on x86-64 | 1.26.0 | 1,500 |
  | Linux on ARM64, emulated with QEMU | 1.27.5 | 500 |

  The eight found bugs also replay on each of them. Another Go version or processor could still
  differ. Go's `math.Log`, which sets some rare long delays, is one risk: its last bit is not
  always the same on ARM and x86. In my test that was lost when the delay was rounded to
  nanoseconds. CI replays the eight bugs on Linux x86-64, Linux ARM64 and macOS, and fails if a
  hash changes.
- **Only synchronisation is a switch point.** Goroutines can switch at channels, locks,
  atomics, timers and goroutine starts, not between ordinary reads and writes, so data
  races on plain fields are out of reach. Raft and the harness are rewritten; raft's
  dependencies are not.
- **Each run stops at its first failure**, so a common bug can hide a rarer one.
- **Older versions of raft** are compiled with today's Go, with small adaptations.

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
  hashicorp/raft too. mangosim also reproduces issue 695, and found 754 and 767.

I read these projects but did not run faultline on hashicorp/raft, so I cannot say how
well it would do. I wrote a separate runtime because of the atomics, and because
versions back to 2015 have to be rewritten without changes by hand.

So a simulator that finds bugs in this library is not new. go-dst-kit and
mangosim also publish how often they catch planted bugs. The part I did not find
elsewhere is the measurement on real ones: a frozen simulator, a list of historical bugs fixed
in advance, both sides of every fix, and a baseline with the same budget.

## Licence

MPL-2.0, like hashicorp/raft. Raft's source is not in this repository. The build
step downloads it, rewrites a private copy under `.work/`, and adds one small file
(`harness/probe.go.txt`) that reads a server's role and term.

### Compare individual simulator trials

Run `go run ./cmd/raftsim pairs -set heldout -out results/heldout` to join
the before and after trials by seed. The report separates signatures that
disappear on a clean trial from signatures replaced by another failure.
A changed signature also counts as an arrival on its own row. Lost pairs
are excluded. Zero in the example-seed column means there was no such case.

For example, `30f065a` had two election-safety failures before the change.
Both seeds produced a different failure afterwards. Replay one with
`go run ./cmd/raftsim replay -set 30f065a -seed 1000203` and again with
`-side after`. A source change can alter the schedule, so this diagnostic
does not change the original detection count or establish causality.

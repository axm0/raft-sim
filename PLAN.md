# Plan

Written before any tuning and before any held-out version was run. Later changes
are added at the bottom with a date and a reason; nothing above is edited.

## Question

Can a free, deterministic simulator that fits on a laptop find real bugs in
hashicorp/raft that it was **not** tuned on, and does controlling the goroutine
schedule help compared with injecting the same faults without that control?

## What was already run

One smoke test of the replay property: 400 seeds on upstream commit `dd4346d`,
three times. It showed that seeds replay. It also showed failures on that commit.
The fault mix at that point was a first guess and had not been adjusted.

## What is already known, so not a result here

`go-dst-kit` has a deterministic simulation of hashicorp/raft that already hits
issues 695 and 696. `mangosim` and `seedfall` have also run on it. `faultline`
covers etcd/raft. That a simulator can find bugs in hashicorp/raft is therefore
not new. Nobody I found has measured **recall**: of the real bugs fixed in this
library's history, how many does a frozen simulator detect, against a baseline?

## Rules

1. **Tuning set.** Only issues 695, 696 and 697, on `dd4346d`. Harness false
   alarms may be fixed using runs on `dd4346d` only. Older versions may be
   compiled and run with faults off, to check that the harness works on them.
2. **Fault vocabulary.** Faults and operations are chosen by class, not by bug:
   crashes, partitions, slow or broken connections, slow or failing disks, paused
   goroutines, and the public operations of `raft.Raft` that change state.
3. **Freeze.** The simulator, checks, fault mix and budget get the git tag
   `freeze` before a held-out version runs with faults. After the tag, only code
   that starts runs, or counts and prints results, may change.
4. **Held-out set.** At least 15 already fixed bugs from the project's history,
   listed in HELDOUT.md with every bug considered and the reason for each one left
   out, committed before the tag. Each runs on the commit before its fix and on
   the fix. No bug leaves the set after its results are seen. If a version cannot
   be built, the bug counts as not found.
   Caution: I read the history to make this list before the freeze, so the fault
   vocabulary is not blind to it. Rates and bounds were not adjusted to it.
5. **Budget.** 120 CPU-seconds per repetition, 5 repetitions with separate seeds,
   for each bug, side (before, after) and tool.
6. **Baseline.** The same harness, faults, workload and checks, compiled without
   the scheduler: goroutines run under the ordinary Go scheduler, inside a
   `testing/synctest` bubble, so the baseline also gets virtual time and is as
   fast as the simulator. It is tuned (GOMAXPROCS) on the same three bugs. It does
   not have to replay. This is a stronger baseline than wall-clock fault
   injection or the project's own fuzzy tests, which need seconds per run.

## What counts as a detection

A *signature* is the checker that failed plus its generic message (no server
names, indexes or terms). Checkers: election safety, log matching, leader
completeness, state-machine safety, and the progress bounds in
`harness/recover.go`.

A bug is **detected** by a tool when some signature

- fails on the commit before the fix,
- never fails on the fix, in all 5 repetitions with the same seeds,
- fails often enough that chance is a poor explanation: one-sided Fisher exact
  p < 0.001 on the pooled counts (10 against 0 when both sides ran equally many
  seeds), and
- for the simulator, the first failing seed replays to the same trace hash.

Time to detection in a repetition is the CPU time until the first seed with such
a signature; a repetition without one is censored at the budget.

Reported separately and **not** counted: signatures seen fewer times than that
before and never after ("weak"), and signatures that still occur after the fix but
significantly less often ("rate drop").

**Control.** The same comparison with the version before the fix on both sides,
with different seeds, shows how often this rule fires when there is nothing to
find.

## Thresholds

- **Kill test:** the same seed gives the same trace hash in separate processes.
  If not and it cannot be fixed, stop.
- **Tuning:** find at least 2 of 3, or stop.
- **Generalises:** pass if the lower end of the 95% Wilson interval of held-out
  recall is at least 25% (for 20 bugs, at least 9 found).
- **Scheduler helps:** pass if the 95% interval of simulator recall minus baseline
  recall, resampling bugs, is above zero.
- Either outcome is reported.

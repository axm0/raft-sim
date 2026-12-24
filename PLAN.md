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

---

## Changes before the freeze

All dated 2026-12-24. No held-out version had been run with faults.

1. **Groups of seeds.** Upstream has open bugs that fail in a few percent of all
   seeds and hide others behind the same message. So signatures are also compared
   after leaving out, on both sides, the seeds that use one of four features:
   pipelining, membership changes, leadership transfer, snapshots; and the first
   three together. The planned test on all seeds stays as it is, at 0.001 (10 against
   0). The five extra comparisons share another 0.001, so each needs 0.0002 (13 against
   0). Results also say how many detections hold on all seeds. At first I divided 0.001
   by six for all of them. I went back to the planned bound for all seeds after a trial
   run in which issue 695 failed 11 times against 0; the control shows what the rule
   costs in false detections.
2. **One message for snapshot loops.** A server that keeps installing snapshots is
   reported as that, whichever step noticed it, with the state of its log at the
   snapshot's index. Needed to tell issue 697 from issue 741.
3. **Slow goroutines.** Besides single pauses, one goroutine may now run slowly for
   a while. Added for issue 695. The baseline cannot do this, because it needs
   control of the scheduler.
4. **Other tuning on 695 and 697:** raft's heartbeat fast path is on in 75% of
   seeds instead of 50%, and snapshots may come more often than once per heartbeat
   timeout.
5. **Version after the fix for issue 695.** It was pull request 701, which has been
   closed. Trial runs still failed on it: a leader that a heartbeat has just deposed
   can write waiting entries under the new term. It is now pull request 753.
6. **Restarts.** A server that panics is started again after one heartbeat timeout,
   as a supervisor would do.
7. **Two checks were removed again.** I had added "a server without a vote leads" and
   "a transfer fails five times" right after reading held-out fixes for just those
   bugs. The parts of the harness that still have such a link are marked in
   HELDOUT.md, and recall is also given without those bugs.
8. **Budget in seeds, not CPU time.** Each repetition now runs 500 seeds instead of
   120 CPU-seconds. The laptop was shared with other heavy jobs (load above 150 on 16
   cores), and CPU time per seed moves with the load. Both sides of a bug and both
   tools now try exactly as many seeds, so results do not depend on how busy the
   machine is, and can be repeated exactly by the simulator. CPU time is still
   recorded and reported, since a seed may cost the two tools different amounts.
9. **One core per process, five processes at most, low priority.** This also fixes the
   baseline at `GOMAXPROCS=1`, which had been the one setting to tune. On an early
   timing check of 20 seeds it was the cheapest per seed (2.7 CPU-seconds, against 3.6
   and 3.1 with two and four threads).
10. **Hangs.** A process that passes its wall-clock limit of 5 minutes has its current
    seed run again alone before the seed is written down as a hang. No seed in the
    trial runs (28,495) had hit the older limit of 100 seconds or crashed. All progress
    bounds are in virtual time, so a slow machine cannot break them.
11. **Leadership is judged by writes.** Election safety used to sample each server's role
    and term. On pull request 753 that gave false alarms, because it changes the
    term just before the role. Now a server leads a term if it writes an entry of its
    own for that term while it is leader.
12. **More tuning on 695 and 697:** longer leader leases, more frequent client requests,
    pauses and slow spells, fewer extreme settings of `TrailingLogs`, and 100 instead of
    60 heartbeat timeouts of faults per seed.
13. **Load check.** 400 seeds that had run while the machine was overloaded, among them
    the slowest of each repetition, were run again. All 400 gave the same trace hash and
    the same verdict.
14. **A fairer baseline.** `testing/synctest` stops virtual time while a goroutine waits for
    a `sync.Mutex`, so when raft held a lock during a slow disk write the baseline's
    process died and lost the seed. The baseline now builds raft with locks that
    synctest understands (`nrt/sync`).
15. **A slip.** While checking item 14, I ran 120 baseline seeds with faults on `4727bb8`, the
    fixed side of a held-out bug. I looked only at the number of seeds finished and the
    CPU time, and deleted the output unread. Nothing was changed after it.

## Tuning result, and the freeze

With the settings above, 5 repetitions of 500 seeds (30,000 seeds over both sides
and both tools, none lost):

- 695: found by the simulator (17 of 2,500 seeds before, 0 after); not by the baseline.
- 696: found by both (80 and 79 before, 0 after).
- 697: missed by both, though only just by the simulator (9 before, 0 after; the rule
  needs 10). A trial with slightly different weights had 13 against 0. The settings
  were not changed again to rescue it.

That is 2 of 3, so the work goes on. Replay was checked again on this version: 200
seeds in three setups (one process; one process with a different garbage-collector
setting; ten processes, last seeds first) gave the same hash, step count and verdict
for every seed, and the full scheduling traces of three seeds were identical.

The tag `freeze` marks this commit. The held-out run uses the same budget. The
control runs the version before each fix against itself, with other seeds.

## After the freeze

Held-out search and control: 510,000 seeds, none lost, at most five processes. Against
the thresholds above:

- Generalises: **failed**. 6 of 34, lower end of the interval 8%, needed 25%.
- Scheduler helps: **failed**. 6 against 5, interval of the difference +0 to +9 points.
- Control: 0 of 34 for both tools.

Since the tag, the report changed: it now also counts and lists rate drops, and labels a
bug "rate drop" rather than "weak" when both apply. Neither changes what counts as
found. Both were added after seeing the results. `harness/go.mod` was also added, so that
`go test ./...` skips that folder; the build replaces it, so the harness is the same.

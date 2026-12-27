# raft-sim

Replay a distributed systems failure with a single seed. This simulator runs
[HashiCorp Raft](https://github.com/hashicorp/raft) with a deterministic Go
scheduler, virtual time, simulated disks and a simulated network.

The demo reproduces [Raft issue 696](https://github.com/hashicorp/raft/issues/696).
A leader loses its role during a leadership transfer. When it becomes leader
again, it still thinks the transfer is in progress and refuses every write,
even after the network recovers.

## Try it

Run on Linux or macOS with Git and Go 1.26 or later. The first run downloads
and compiles Raft.

```sh
./demo.sh
```

The first two runs should fail at the same step with the same trace hash.
The third uses the proposed fix. Here's the shortened output.

```text
1. Seed 45, on raft before the fix
   33.3 s: FAILURE, no commit after faults: leadership transfer in progress
   steps 809684, hash dcb78e26dac1b90d
2. The same seed again, in a new process
   steps 809684, hash dcb78e26dac1b90d
3. The same seed with the proposed fix (hashicorp/raft pull request 708)
   no failure
```

## How replay works

1. [Rewrite Raft's Go source](rewrite/) so goroutines, locks, timers and
   channels use the [seeded scheduler](detrt/).
2. [Run a cluster](harness/) of three to five servers. The seed controls
   requests, crashes, network partitions and disk errors as well as which
   goroutine runs next.
3. Check safety and progress. Hash the scheduling decisions and events so
   another run can verify the entire trace.

## Results

On historical bugs held out from tuning, the simulator found **6 of 34**.
The same harness using Go's own scheduler found **5 of 34**. The simulator
missed its planned detection threshold. The difference didn't
establish a general advantage for the custom scheduler.

Replay is where the two differ. All eight failures found across the tuning
and held-out sets reproduced with the same trace hash. With Go's normal
scheduler the seed alone can't reproduce the timing.

[Compare before and after trials](REPORT.md#compare-individual-simulator-trials)
by seed with the saved results. This separates failures that disappeared
from those that changed into a different failure.

```sh
go run ./cmd/raftsim pairs -set heldout -out results/heldout
```

## Limits

I knew the project history when I built the harness. Two cases were fixed
during review and never reached a merged version. Excluding them gives
5 of 32 versus 4 of 32. A code change can also change the schedule, so a
passing replay alone can't establish that a fix works in every execution.

- [Full report](REPORT.md) includes the architecture diagram, reproduction
  commands, statistical intervals, related work and [limitations](REPORT.md#limits).
- [Experiment plan](PLAN.md) · [Held-out cases](HELDOUT.md) · [Results](RESULTS.md) · [Findings](FINDINGS.md)
- [MPL-2.0 license](LICENSE)

# Failures on current upstream

On upstream `dd4346d`, about 30% of seeds fail. From logs and stacks of a few seeds
each, most of these failures look like issues that are already open (472, 612, 635,
695, 696, 697, 741, 767). I matched them by hand and did not check every seed.
Some come from the harness itself, which can leave a server down or overload the simulated
disks; see [Limits](README.md#limits) in the README.
Two results are neither.

## Shutdown during a user restore crashes the process

`Raft.Restore` waits for the state machine to load the snapshot. If `Shutdown` is
called meanwhile, the wait ends with `ErrRaftShutdown`, and `restoreUserSnapshot`
treats every error as fatal:

```go
if err := fsm.Error(); err != nil {
	panic(fmt.Errorf("failed to restore snapshot: %v", err))
}
```

So the whole process dies, where `Restore` could return `ErrRaftShutdown` as it does
a few lines earlier.

- Simulator: 10 of 2,500 seeds. `./bin/raftsim replay -set 695 -seed 254`
- Without the simulator, on unmodified raft: `cd findings/restore-shutdown && go run .`

I found no issue for it and opened pull request
[777](https://github.com/hashicorp/raft/pull/777), then closed it: open pull request
[752](https://github.com/hashicorp/raft/pull/752), written for a different deadlock,
already returns `ErrRaftShutdown` here. With 752 applied, the program above prints
`restore: raft is already shutdown` instead of crashing (checked on 2026-12-24).

## Pull request 701 did not close issue 695

Pull request 701 (closed without merging) made changes of role and term exclusive. A
leader can still check that it leads, be deposed by a heartbeat on another
goroutine, and then write waiting client entries under the new term. In trial runs
before the freeze, log matching failed about as often with it as without (4 of
1,593 seeds and 3 of 1,599). Pull request 753 handles such heartbeats on the main
goroutine. With it, none of 2,500 seeds failed that way. The trial runs with 701 are
not in `results/`; the runs with 753 are.

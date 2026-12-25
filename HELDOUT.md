# Held-out bugs

Chosen from the commit history alone. None of these versions had been built or
run when this list was first committed. The one change since then is noted below.

## How the list was made

1. Take every non-merge commit on `main` from May 2015 (`8224bee`, the first
   version with peers as strings, which the harness needs) that touches the
   library's core files. That is 293 commits.
2. Read the title of each, and the diff of each one that could be a fix.
3. Keep it if it changes what the library does, and the old behaviour could break
   safety or progress for a user of the public API. Doubtful cases stay in, even
   if I expect the simulator to miss them.

"Before" is the parent of the fix, except for `585ec5b`, where three commits in a
row make up one fix, and
`4900743`, the merge of a branch whose first commit (`538e56c`) was checked in with
conflict markers and cannot be compiled. Bugs that were fixed only in a branch are not in the list.

## The set (34)

The column "harness part" is a warning. I read this history before I finished the
harness, and in these eight cases the harness has a fault or a bound that goes
straight to the bug. The results give recall with and without them. "Could show
as" is a guess made in advance. A detection does not have to match it.

| fix | date | before | bug | harness part | could show as |
|---|---|---|---|---|---|
| `8023e5e` | 2015-12 | `d136cd1` | Follower that is far behind catches up only with long back-offs (#73) |  | replicas behind |
| `4727bb8` | 2016-01 | `c5adfbb` | Leader that removes itself does not step down |  | progress after a removal |
| `6c6653e` | 2016-01 | `047f060` | Leader that removes itself forgets its peers before the commit |  | progress after a removal |
| `32051c1` | 2016-01 | `b95f335` | Server refuses to vote while it remembers a leader (#74) |  | no leader |
| `30f065a` | 2016-03 | `db07cbd` | Granting a vote does not reset the election timer |  | unstable, no leader |
| `441bd09` | 2016-03 | `d9a0fd2` | Vote compares last index even when the last term is newer |  | leader completeness, no leader |
| `4900743` | 2016-03 | `2e665d4` | Last log index and term are read as two separate values (#84) |  | any safety check |
| `163a55f` | 2016-03 | `259e54d` | Commit index is off by one in clusters of even size |  | leader completeness, divergence, or no commit |
| `0f31a01` | 2016-04 | `bf026d7` | AppendEntries truncates entries that do not conflict |  | leader completeness, divergence |
| `7f565bb` | 2016-04 | `0f31a01` | Last log index is not updated when only some entries are new |  | any safety check |
| `7d92a46` | 2016-04 | `bf026d7` | Replication loop to a removed peer ignores the stop signal |  | shutdown or progress |
| `fe8cdcd` | 2016-09 | `41b9e23` | State machine can apply commits and restores out of order |  | order, rollback, divergence |
| `a65e906` | 2016-10 | `7c09f49` | User restore leaves older commits waiting | restore operation | request never answered |
| `93d0256` | 2017-05 | `fbba609` | Rejected InstallSnapshot leaves its data in the stream (#212) |  | replicas behind |
| `6e41709` | 2019-07 | `904f3b9` | Leader lease counts servers without a vote (#308) | lease bound | lease |
| `7b09f38` | 2019-09 | `c53e736` | Snapshot asks the log store to delete a negative range (#358) |  | a damaged log |
| `9e800fe` | 2020-01 | `d90d6d6` | LeaderCh can miss the latest change | LeaderCh bound | LeaderCh |
| `2e99741` | 2020-02 | `9a647f6` | Futures never answer when the server shuts down (#268) | answer bound | request never answered |
| `e51cd9f` | 2020-04 | `982c9a0` | Leadership transfer can pick a server without a vote |  | progress after a transfer |
| `e8ce96e` | 2020-07 | `ae3f4f2` | Candidate accepts a leadership transfer request and never answers it | answer bound | request never answered |
| `b7cd2b3` | 2020-09 | `bda5e42` | Leader keeps using the old address of a peer that moved | address change fault | cannot update an address, replicas behind |
| `f810f43` | 2021-04 | `2e7a35f` | LogCache keeps entries that the disk refused (#460) | disk errors with a cache | any safety check |
| `e55a8bf` | 2021-10 | `1a62103` | Removed server still becomes a candidate |  | unstable |
| `656e6c0` | 2022-01 | `aa1afe5` | Server without a vote can become a candidate |  | unstable |
| `d68b78b` | 2022-02 | `09ad89e` | Gaps in the leadership transfer hand-over |  | progress after a transfer |
| `38cb186` | 2022-03 | `1979b11` | Server outside the cluster takes part in elections |  | unstable |
| `585ec5b` | 2022-03 | `38cb186` | Heartbeat back-off grows past the heartbeat timeout |  | unstable, no leader |
| `f2fdbd6` | 2022-03 | `38cb186` | Failed leadership transfer leaves its flag set |  | no commit after a transfer |
| `6b4e320` | 2022-10 | `24e68f8` | Vote request from an unknown server is treated as from a non-voter (#526) |  | no leader |
| `f10b599` | 2023-03 | `ec7349b` | Old entries stay after a snapshot restore with a gapless log store | gapless store | replicas behind, panic |
| `49bd61b` | 2023-09 | `a3a1c10` | Leadership transfer flag is read and written without a lock (#570) |  | any |
| `62eaa1c` | 2023-12 | `1462fd5` | Transfer fails when writes arrive during it (#581) |  | progress after a transfer |
| `497108f` | 2024-08 | `831ddf8` | Pre-vote from the present leader is rejected (#605) |  | no leader |
| `42d3446` | 2024-08 | `185ae2e` | Granting a pre-vote counts as contact with a leader (#609) |  | no leader |

Noted on 2026-12-25, after the results: `7f565bb` and `163a55f` correct an earlier commit of
the same pull request (113 and 102). By the rule used below for `8ba6aca` and `dd08310` they
should have been left out. They stay, because no bug leaves the set after its results are seen.

## Considered and left out

| commit | date | what it does | why it is out |
|---|---|---|---|
| `379e28e` | 2015-06 | Returns the error of a failed RPC | Only the error text was lost |
| `cda1ee8` | 2015-07 | Seeds election timeouts from the system | The simulator replaces the random source |
| `1e2ed4a` | 2015-08 | Skips a snapshot when there is nothing new | The old snapshot was empty and harmless |
| `047f060` | 2016-01 | Returns a clearer error | Names only |
| `7e38006` | 2016-01 | Sets last contact when a leader steps down | Changes a reported number only |
| `d9a0fd2`, `d6d1d58` | 2016-03 | Closes the transport on shutdown, once | A server's sockets go with its process here |
| `2c24fd1` | 2016-04 | Gives peer changes their own channel | Restructuring; no wrong behaviour stated |
| `687db02` and the series after it | 2016-06 to 08 | New membership design, server IDs | A redesign of the API, not one fix |
| `8ba6aca` | 2016-09 | Panics when a restore fails | Added and changed inside one pull request |
| `ec99ca3` | 2017-06 | Same change as `93d0256` | Duplicate |
| `c7b9534` | 2017-08 | Stops rewriting the server's own address | Undoes a feature of the commits before it |
| `89d7e1d` | 2018-05 | Clears finished verify requests | Memory growth; no checker looks at memory |
| `18dc677` | 2019-06 | Closes snapshot files sooner | Files are not simulated |
| `023df9c` | 2019-06 | Leaves the group commit loop early | Speed only |
| `51329a7` | 2020-01 | Reads the configuration without the main loop | Speed only |
| `81419f0`, `bebe474` | 2020-05 | Logs the right candidate | Log text only |
| `e59f65d` | 2021-04 | Returns an error for a corrupt peer list | Needs corrupt input, which is not simulated |
| `1a62103` | 2021-08 | Locks the peer address in the heartbeat loop | A torn read of a string cannot happen in the simulator |
| `1979b11` | 2022-03 | Refuses to bootstrap a server without a vote | Misuse of the API |
| `dd08310` | 2023-03 | Keeps old logs at startup | Corrects `f10b599` inside the same pull request |
| `6afcd70` | 2023-09 | Shutdown no longer waits for `NotifyCh` | The harness does not use `NotifyCh` |
| `c6584b3` | 2024-04 | Locks the transport's address | A data race on a string, as above |
| `c100078`, `f639636` | 2017, 2019 | Aligns 64-bit counters | 32-bit machines only |
| `b7bed10`, `c06c784` and others before 2015-05 | 2013, 2014 | Early fixes | Older than the first version the harness can use |
| fixes in `inmem_*`, `file_snapshot`, `tcp_transport`, `discard_snapshot` | all | Test transport, file handling, TCP | The harness replaces these parts |
| logging, metrics, documentation, linting | all | | Do not change behaviour |

Fixes for issues that are still open are not here either, because they are not in
`main`.

# All results

Made by `raftsim report` from the files in `results/`. "Weak" means the failure
was seen before the fix and never after, but too rarely to rule out chance. "Rate
drop" means it became significantly rarer without going away. Neither counts as
found. A repetition without a hit counts as 500 seeds in the medians.

## Held-out bugs

| bug | tool | result | failing before | failing after | signature | group of seeds | reps that hit | median seeds to first | median CPU s to first | first seed |
|---|---|---|---|---|---|---|---|---|---|---|
| 8023e5e | sim | missed (rate drop) | 104/2500 | 25/2500 | progress: replicas behind after faults: a member lags | all seeds | 5/5 | 5 | 0 | 4 |
| 8023e5e | native | missed (rate drop) | 87/2500 | 20/2500 | progress: replicas behind after faults: a member lags | all seeds | 5/5 | 34 | 4 | 19 |
| 4727bb8 | sim | missed (rate drop) | 85/2500 | 19/2500 | state-machine-safety: divergence | all seeds | 5/5 | 17 | 2 | 40 |
| 4727bb8 | native | missed (rate drop) | 57/2500 | 10/2500 | state-machine-safety: divergence | all seeds | 5/5 | 50 | 6 | 120 |
| 6c6653e | sim | missed (weak) | 1/317 | 0/317 | progress: no commit after faults: node is not the leader | no snapshots | 1/5 | 500 | 41 | 3000067 |
| 6c6653e | native | missed (weak) | 3/317 | 0/317 | progress: no commit after faults: no answer to apply | no snapshots | 3/5 | 334 | 38 | 1000030 |
| 32051c1 | sim | missed (weak) | 1/1259 | 0/1259 | progress: snapshot loop: log entry conflicts | no pipeline | 1/5 | 500 | 42 | 4000036 |
| 32051c1 | native | missed (weak) | 2/2500 | 0/2500 | log-matching | all seeds | 2/5 | 500 | 51 | 296 |
| 30f065a | sim | missed (weak) | 2/2500 | 0/2500 | election-safety | all seeds | 2/5 | 500 | 36 | 1000203 |
| 30f065a | native | missed (weak) | 1/2500 | 0/2500 | progress: LeaderCh: role leader=false was never delivered | all seeds | 1/5 | 500 | 51 | 4000474 |
| 441bd09 | sim | missed | 0/2500 | 0/2500 | | | | | | |
| 441bd09 | native | missed (weak) | 3/1759 | 0/1759 | state-machine-safety: divergence | no membership | 3/5 | 476 | 46 | 476 |
| 4900743 | sim | missed (weak) | 2/1759 | 0/1759 | state-machine-safety: divergence | no membership | 1/5 | 500 | 40 | 55 |
| 4900743 | native | missed (weak) | 3/2500 | 0/2500 | progress: no commit after faults: timed out enqueuing operation | all seeds | 3/5 | 184 | 20 | 2000080 |
| 163a55f | sim | missed (weak) | 1/317 | 0/317 | progress: snapshot loop: log entry missing | no snapshots | 1/5 | 500 | 44 | 232 |
| 163a55f | native | missed (rate drop) | 39/2500 | 12/2500 | state-machine-safety: divergence | all seeds | 5/5 | 45 | 4 | 135 |
| 0f31a01 | sim | missed (weak) | 2/908 | 0/908 | progress: snapshot loop: log entry conflicts | no transfer | 2/5 | 500 | 45 | 2000323 |
| 0f31a01 | native | missed (weak) | 3/1759 | 0/1759 | state-machine-safety: divergence | no membership | 2/5 | 500 | 53 | 476 |
| 7f565bb | sim | **found** | 353/2500 | 0/2500 | progress: panic: log not found | all seeds | 5/5 | 9 | 1 | 9 |
| 7f565bb | native | **found** | 258/1759 | 0/1759 | progress: panic: log not found | no membership | 5/5 | 5 | 0 | 13 |
| 7d92a46 | sim | missed (rate drop) | 330/2500 | 203/2500 | state-machine-safety: rollback | all seeds | 5/5 | 7 | 1 | 13 |
| 7d92a46 | native | missed (rate drop) | 311/2500 | 204/2500 | state-machine-safety: rollback | all seeds | 5/5 | 7 | 1 | 7 |
| fe8cdcd | sim | **found** | 174/2500 | 0/2500 | state-machine-safety: order | all seeds | 5/5 | 7 | 1 | 21 |
| fe8cdcd | native | **found** | 78/2500 | 0/2500 | state-machine-safety: order | all seeds | 5/5 | 32 | 5 | 21 |
| a65e906 | sim | **found** | 467/2500 | 0/2500 | progress: request never answered: apply | all seeds | 5/5 | 4 | 0 | 1 |
| a65e906 | native | **found** | 506/2500 | 0/2500 | progress: request never answered: apply | all seeds | 5/5 | 2 | 0 | 1 |
| 93d0256 | sim | missed (weak) | 1/2500 | 0/2500 | election-safety | all seeds | 1/5 | 500 | 46 | 3000405 |
| 93d0256 | native | missed (weak) | 2/1259 | 0/1259 | progress: no commit after faults: node is not the leader | no pipeline | 2/5 | 500 | 58 | 3000277 |
| 6e41709 | sim | **found** | 39/2500 | 0/2500 | progress: lease: a leader without a quorum did not step down | all seeds | 5/5 | 26 | 2 | 179 |
| 6e41709 | native | **found** | 49/2500 | 0/2500 | progress: lease: a leader without a quorum did not step down | all seeds | 5/5 | 29 | 4 | 164 |
| 7b09f38 | sim | missed (weak) | 1/2500 | 0/2500 | progress: request never answered: add-voter | all seeds | 1/5 | 500 | 54 | 4000300 |
| 7b09f38 | native | missed (weak) | 4/1259 | 0/1259 | progress: no commit after transfer: leadership transfer in progress | no pipeline | 3/5 | 434 | 58 | 1000392 |
| 9e800fe | sim | missed | 0/2500 | 0/2500 | | | | | | |
| 9e800fe | native | missed (weak) | 5/2500 | 0/2500 | progress: request never answered: transfer | all seeds | 4/5 | 290 | 44 | 224 |
| 2e99741 | sim | missed (weak) | 1/2500 | 0/2500 | progress: request never answered: apply | all seeds | 1/5 | 500 | 48 | 1000487 |
| 2e99741 | native | missed (weak) | 3/325 | 0/325 | progress: snapshot loop: log entry conflicts | none of them | 3/5 | 238 | 29 | 1000238 |
| e51cd9f | sim | missed (weak) | 4/2500 | 0/2500 | progress: cannot remove: Need at least one voter in configuration: {[{Nonvoter nN nN:N}]} | all seeds | 3/5 | 210 | 22 | 174 |
| e51cd9f | native | missed (weak) | 4/1759 | 0/1759 | progress: panic: failed to restore snapshot: raft is already shutdown | no membership | 3/5 | 433 | 53 | 2000271 |
| e8ce96e | sim | **found** | 12/2500 | 0/2500 | progress: request never answered: transfer | all seeds | 5/5 | 110 | 12 | 449 |
| e8ce96e | native | **found** | 10/2500 | 0/2500 | progress: request never answered: transfer | all seeds | 3/5 | 362 | 44 | 2000362 |
| b7cd2b3 | sim | missed (rate drop) | 124/1759 | 36/1759 | progress: replicas behind after faults: a member lags | no membership | 5/5 | 15 | 1 | 6 |
| b7cd2b3 | native | missed (rate drop) | 128/2500 | 47/2500 | progress: replicas behind after faults: a member lags | all seeds | 5/5 | 7 | 1 | 29 |
| f810f43 | sim | missed (weak) | 2/317 | 0/317 | progress: no commit after faults: no leader | no snapshots | 2/5 | 500 | 55 | 2000351 |
| f810f43 | native | missed (rate drop) | 21/2500 | 1/2500 | leader-completeness | all seeds | 5/5 | 66 | 9 | 60 |
| e55a8bf | sim | missed (weak) | 1/2500 | 0/2500 | progress: cannot add-voter: leadership transfer in progress | all seeds | 1/5 | 500 | 62 | 3000405 |
| e55a8bf | native | missed (weak) | 2/2500 | 0/2500 | progress: no commit after faults: timed out enqueuing operation | all seeds | 2/5 | 500 | 75 | 2000069 |
| 656e6c0 | sim | missed (weak) | 1/908 | 0/908 | election-safety | no transfer | 1/5 | 500 | 62 | 1000374 |
| 656e6c0 | native | missed (weak) | 5/1259 | 0/1259 | progress: snapshot loop: log entry conflicts | no pipeline | 4/5 | 315 | 55 | 224 |
| d68b78b | sim | **found** | 13/317 | 0/317 | log-matching | no snapshots | 5/5 | 114 | 14 | 97 |
| d68b78b | native | missed (rate drop) | 98/2500 | 39/2500 | state-machine-safety: divergence | all seeds | 5/5 | 24 | 4 | 14 |
| 38cb186 | sim | missed (weak) | 1/1759 | 0/1759 | progress: no commit after faults: no leader | no membership | 1/5 | 500 | 72 | 2000182 |
| 38cb186 | native | missed (weak) | 2/325 | 0/325 | progress: snapshot loop: log entry conflicts | none of them | 2/5 | 500 | 82 | 1000162 |
| 585ec5b | sim | missed (weak) | 4/908 | 0/908 | progress: snapshot loop: log entry conflicts | no transfer | 3/5 | 244 | 37 | 226 |
| 585ec5b | native | missed (weak) | 1/2500 | 0/2500 | progress: replicas behind after membership change: no leader | all seeds | 1/5 | 500 | 89 | 2000369 |
| f2fdbd6 | sim | missed (rate drop) | 401/2500 | 84/2500 | progress: no commit after faults: leadership transfer in progress | all seeds | 5/5 | 6 | 1 | 5 |
| f2fdbd6 | native | missed (rate drop) | 316/2500 | 69/2500 | progress: no commit after faults: leadership transfer in progress | all seeds | 5/5 | 6 | 1 | 6 |
| 6b4e320 | sim | missed (rate drop) | 38/2500 | 2/2500 | progress: replicas behind after faults: no leader | all seeds | 5/5 | 43 | 4 | 109 |
| 6b4e320 | native | missed (rate drop) | 43/2500 | 5/2500 | progress: replicas behind after faults: no leader | all seeds | 5/5 | 43 | 5 | 2 |
| f10b599 | sim | missed (rate drop) | 153/2500 | 58/2500 | progress: snapshot loop: log entry missing | all seeds | 5/5 | 4 | 0 | 23 |
| f10b599 | native | missed (rate drop) | 129/2500 | 43/2500 | progress: snapshot loop: log entry missing | all seeds | 5/5 | 10 | 1 | 1 |
| 49bd61b | sim | missed (weak) | 2/282 | 0/282 | progress: no commit after faults: no answer to apply | no snapshots | 2/5 | 500 | 55 | 1000092 |
| 49bd61b | native | missed (weak) | 2/2500 | 0/2500 | progress: panic: failed to restore snapshot: raft is already shutdown | all seeds | 2/5 | 500 | 76 | 1000367 |
| 62eaa1c | sim | missed (rate drop) | 117/2500 | 10/2500 | log-matching | all seeds | 5/5 | 23 | 3 | 22 |
| 62eaa1c | native | missed (rate drop) | 84/2500 | 36/2500 | state-machine-safety: divergence | all seeds | 5/5 | 22 | 3 | 25 |
| 497108f | sim | missed (weak) | 1/2500 | 0/2500 | progress: request never answered: shutdown | all seeds | 1/5 | 500 | 74 | 2000030 |
| 497108f | native | missed (weak) | 2/282 | 0/282 | progress: panic: log not found | no snapshots | 2/5 | 500 | 92 | 250 |
| 42d3446 | sim | missed (weak) | 4/282 | 0/282 | progress: no commit after transfer: leadership transfer in progress | no snapshots | 3/5 | 203 | 32 | 203 |
| 42d3446 | native | missed (weak) | 2/1228 | 0/1228 | progress: no commit after isolation: leadership transfer in progress | no pipeline | 2/5 | 500 | 83 | 1000278 |

sim: found 6 of 34 (18%, 95% interval 8% to 34%); 5 of them without leaving out any seeds
sim: 3 of the 26 bugs that no part of the harness was made for (95% interval 4% to 29%)
sim: not counted, but some failure became significantly rarer for 8 more: 8023e5e 4727bb8 7d92a46 b7cd2b3 f2fdbd6 6b4e320 f10b599 62eaa1c
native: found 5 of 34 (15%, 95% interval 6% to 30%); 4 of them without leaving out any seeds
native: 2 of the 26 bugs that no part of the harness was made for (95% interval 2% to 24%)
native: not counted, but some failure became significantly rarer for 11 more: 8023e5e 4727bb8 163a55f 7d92a46 b7cd2b3 f810f43 d68b78b f2fdbd6 6b4e320 f10b599 62eaa1c
only sim: 1; only native: 0; recall difference 95% interval +0 to +9 points

## Tuned bugs

| bug | tool | result | failing before | failing after | signature | group of seeds | reps that hit | median seeds to first | median CPU s to first | first seed |
|---|---|---|---|---|---|---|---|---|---|---|
| 695 | sim | **found** | 17/2500 | 0/2500 | log-matching | all seeds | 5/5 | 113 | 19 | 256 |
| 695 | native | missed (weak) | 3/1748 | 0/1748 | leader-completeness | no membership | 3/5 | 424 | 71 | 298 |
| 696 | sim | **found** | 80/2500 | 0/2500 | progress: no commit after faults: leadership transfer in progress | all seeds | 5/5 | 23 | 3 | 45 |
| 696 | native | **found** | 79/2500 | 0/2500 | progress: no commit after faults: leadership transfer in progress | all seeds | 5/5 | 33 | 5 | 45 |
| 697 | sim | missed (rate drop) | 32/938 | 4/938 | progress: snapshot loop: log entry missing | no transfer | 5/5 | 36 | 5 | 126 |
| 697 | native | missed (weak) | 6/2500 | 0/2500 | progress: snapshot loop: log entry conflicts | all seeds | 3/5 | 236 | 52 | 1000236 |

sim: found 2 of 3 (67%, 95% interval 21% to 94%); 2 of them without leaving out any seeds
sim: 2 of the 3 bugs that no part of the harness was made for (95% interval 21% to 94%)
sim: not counted, but some failure became significantly rarer for 1 more: 697
native: found 1 of 3 (33%, 95% interval 6% to 79%); 1 of them without leaving out any seeds
native: 1 of the 3 bugs that no part of the harness was made for (95% interval 6% to 79%)
native: not counted, but some failure became significantly rarer for 0 more: 
only sim: 1; only native: 0; recall difference 95% interval +0 to +100 points

## Control: the version before each fix against itself, with other seeds

| bug | tool | result | failing before | failing after | signature | group of seeds | reps that hit | median seeds to first | median CPU s to first | first seed |
|---|---|---|---|---|---|---|---|---|---|---|
| 8023e5e | sim | missed (weak) | 3/1259 | 0/1251 | progress: snapshot loop: log entry conflicts | no pipeline | 2/5 | 500 | 37 | 1000308 |
| 8023e5e | native | missed (weak) | 1/2500 | 0/2500 | progress: LeaderCh: role leader=false was never delivered | all seeds | 1/5 | 500 | 49 | 4000380 |
| 4727bb8 | sim | missed (weak) | 3/2500 | 0/2500 | progress: snapshot loop: log entry agrees | all seeds | 3/5 | 391 | 34 | 1000254 |
| 4727bb8 | native | missed (weak) | 4/2500 | 0/2500 | progress: unstable: leader changed without a fault | all seeds | 4/5 | 320 | 38 | 213 |
| 6c6653e | sim | missed (weak) | 3/2500 | 0/2500 | progress: snapshot loop: log entry agrees | all seeds | 3/5 | 391 | 32 | 1000254 |
| 6c6653e | native | missed (weak) | 3/2500 | 0/2500 | progress: unstable: leader changed without a fault | all seeds | 2/5 | 500 | 50 | 1000381 |
| 32051c1 | sim | missed (weak) | 3/2500 | 0/2500 | progress: snapshot loop: log entry agrees | all seeds | 3/5 | 391 | 30 | 1000254 |
| 32051c1 | native | missed (weak) | 3/2500 | 0/2500 | progress: no commit after faults: timed out enqueuing operation | all seeds | 2/5 | 500 | 51 | 2000080 |
| 30f065a | sim | missed (weak) | 1/2500 | 0/2500 | progress: unstable: no leader | all seeds | 1/5 | 500 | 40 | 1000137 |
| 30f065a | native | missed (weak) | 1/2500 | 0/2500 | election-safety | all seeds | 1/5 | 500 | 51 | 3000119 |
| 441bd09 | sim | missed (weak) | 2/317 | 0/318 | log-matching | no snapshots | 2/5 | 500 | 42 | 2000106 |
| 441bd09 | native | missed (weak) | 3/1759 | 0/1716 | state-machine-safety: divergence | no membership | 3/5 | 476 | 46 | 476 |
| 4900743 | sim | missed (weak) | 2/317 | 0/318 | log-matching | no snapshots | 2/5 | 500 | 40 | 2000106 |
| 4900743 | native | missed (weak) | 3/2500 | 0/2500 | progress: no commit after faults: timed out enqueuing operation | all seeds | 3/5 | 184 | 20 | 2000080 |
| 163a55f | sim | missed (weak) | 2/2500 | 0/2500 | progress: unstable: leader changed without a fault | all seeds | 1/5 | 500 | 44 | 2000052 |
| 163a55f | native | missed (weak) | 2/2500 | 0/2500 | progress: snapshot loop: log entry conflicts | all seeds | 2/5 | 500 | 54 | 2000001 |
| 0f31a01 | sim | missed (weak) | 4/2500 | 0/2500 | progress: snapshot loop: log entry conflicts | all seeds | 2/5 | 500 | 45 | 2000248 |
| 0f31a01 | native | missed (weak) | 3/317 | 0/318 | progress: no commit after faults: no answer to apply | no snapshots | 3/5 | 334 | 39 | 232 |
| 7f565bb | sim | missed (weak) | 2/317 | 0/318 | election-safety | no snapshots | 2/5 | 500 | 44 | 458 |
| 7f565bb | native | missed (weak) | 4/2500 | 0/2500 | progress: no commit after faults: timed out enqueuing operation | all seeds | 2/5 | 500 | 55 | 232 |
| 7d92a46 | sim | missed (weak) | 4/2500 | 0/2500 | progress: snapshot loop: log entry conflicts | all seeds | 2/5 | 500 | 49 | 2000248 |
| 7d92a46 | native | missed (weak) | 4/1259 | 0/1251 | progress: no commit after faults: timed out enqueuing operation | no pipeline | 3/5 | 383 | 47 | 383 |
| fe8cdcd | sim | missed (weak) | 4/908 | 0/939 | progress: panic: log not found | no transfer | 3/5 | 422 | 40 | 59 |
| fe8cdcd | native | missed (weak) | 6/2500 | 0/2500 | progress: snapshot loop: log entry agrees | all seeds | 2/5 | 500 | 69 | 2000301 |
| a65e906 | sim | missed (weak) | 3/317 | 0/318 | progress: panic: log not found | no snapshots | 2/5 | 500 | 71 | 198 |
| a65e906 | native | missed (weak) | 4/1759 | 0/1716 | progress: snapshot loop: log entry conflicts | no membership | 2/5 | 500 | 78 | 198 |
| 93d0256 | sim | missed (weak) | 2/908 | 0/939 | progress: no commit after faults: node is not the leader | no transfer | 2/5 | 500 | 45 | 372 |
| 93d0256 | native | missed (weak) | 2/317 | 0/318 | progress: no commit after faults: no answer to apply | no snapshots | 2/5 | 500 | 54 | 1000110 |
| 6e41709 | sim | missed (rate drop) | 56/908 | 25/939 | state-machine-safety: rollback | no transfer | 5/5 | 22 | 2 | 37 |
| 6e41709 | native | missed (weak) | 4/1259 | 0/1251 | progress: request never answered: transfer | no pipeline | 3/5 | 308 | 48 | 1000308 |
| 7b09f38 | sim | missed (weak) | 4/2500 | 0/2500 | progress: LeaderCh: role leader=false was never delivered | all seeds | 2/5 | 500 | 54 | 1000321 |
| 7b09f38 | native | missed (weak) | 4/908 | 0/939 | progress: snapshot loop: log entry conflicts | no transfer | 3/5 | 494 | 64 | 1000367 |
| 9e800fe | sim | missed (weak) | 5/325 | 0/315 | progress: no commit after faults: no leader | none of them | 3/5 | 447 | 46 | 399 |
| 9e800fe | native | missed (weak) | 1/2500 | 0/2500 | progress: LeaderCh: role leader=false was never delivered | all seeds | 1/5 | 500 | 62 | 4000474 |
| 2e99741 | sim | missed (weak) | 5/325 | 0/315 | progress: no commit after faults: no leader | none of them | 3/5 | 447 | 46 | 399 |
| 2e99741 | native | missed (weak) | 3/317 | 0/318 | progress: no commit after faults: no answer to apply | no snapshots | 2/5 | 500 | 58 | 45 |
| e51cd9f | sim | missed (weak) | 4/2500 | 0/2500 | progress: cannot remove: Need at least one voter in configuration: {[{Nonvoter nN nN:N}]} | all seeds | 3/5 | 210 | 22 | 174 |
| e51cd9f | native | missed (weak) | 2/2500 | 0/2500 | progress: cannot remove: Need at least one voter in configuration: {[{Nonvoter nN nN:N}]} | all seeds | 2/5 | 500 | 62 | 1000390 |
| e8ce96e | sim | missed (weak) | 3/1259 | 0/1251 | progress: no commit after faults: no answer to apply | no pipeline | 2/5 | 500 | 49 | 1000253 |
| e8ce96e | native | missed (weak) | 2/317 | 0/318 | progress: panic: log not found | no snapshots | 2/5 | 500 | 54 | 1000294 |
| b7cd2b3 | sim | missed (weak) | 3/1259 | 0/1251 | progress: no commit after faults: no answer to apply | no pipeline | 2/5 | 500 | 54 | 1000253 |
| b7cd2b3 | native | missed (weak) | 2/2500 | 0/2500 | progress: no commit after faults: timed out enqueuing operation | all seeds | 2/5 | 500 | 65 | 3000040 |
| f810f43 | sim | missed (weak) | 3/1259 | 0/1251 | election-safety | no pipeline | 3/5 | 455 | 53 | 455 |
| f810f43 | native | missed (weak) | 3/317 | 0/318 | progress: panic: log not found | no snapshots | 2/5 | 500 | 62 | 97 |
| e55a8bf | sim | missed (weak) | 3/1259 | 0/1251 | progress: no commit after faults: no answer to apply | no pipeline | 2/5 | 500 | 62 | 148 |
| e55a8bf | native | missed (weak) | 4/1259 | 0/1251 | progress: no commit after transfer: leadership transfer in progress | no pipeline | 3/5 | 345 | 55 | 1000345 |
| 656e6c0 | sim | missed (weak) | 3/1259 | 0/1251 | progress: no commit after faults: no answer to apply | no pipeline | 2/5 | 500 | 62 | 148 |
| 656e6c0 | native | missed (weak) | 1/2500 | 0/2500 | leader-completeness | all seeds | 1/5 | 500 | 80 | 4000005 |
| d68b78b | sim | missed (weak) | 4/1259 | 0/1251 | progress: no commit after faults: no answer to apply | no pipeline | 2/5 | 500 | 59 | 148 |
| d68b78b | native | missed (weak) | 3/1259 | 0/1251 | progress: panic: failed to restore snapshot: raft is already shutdown | no pipeline | 3/5 | 493 | 75 | 1000387 |
| 38cb186 | sim | missed (weak) | 6/317 | 0/318 | progress: replicas behind after faults: a member lags | no snapshots | 4/5 | 281 | 44 | 29 |
| 38cb186 | native | missed (weak) | 3/317 | 0/318 | progress: panic: log not found | no snapshots | 2/5 | 500 | 82 | 97 |
| 585ec5b | sim | missed (weak) | 2/317 | 0/318 | progress: snapshot loop: log entry conflicts | no snapshots | 2/5 | 500 | 68 | 1000238 |
| 585ec5b | native | missed (weak) | 3/317 | 0/318 | progress: panic: log not found | no snapshots | 3/5 | 304 | 58 | 304 |
| f2fdbd6 | sim | missed (weak) | 2/317 | 0/318 | progress: snapshot loop: log entry conflicts | no snapshots | 2/5 | 500 | 52 | 1000238 |
| f2fdbd6 | native | missed (weak) | 1/2500 | 0/2500 | leader-completeness | all seeds | 1/5 | 500 | 84 | 3000357 |
| 6b4e320 | sim | missed (weak) | 5/1259 | 0/1251 | progress: no commit after isolation: leadership transfer in progress | no pipeline | 3/5 | 455 | 41 | 455 |
| 6b4e320 | native | missed (weak) | 2/2500 | 0/2500 | progress: shutdown: no answer to shutdown | all seeds | 2/5 | 500 | 59 | 410 |
| f10b599 | sim | missed (weak) | 1/2500 | 0/2500 | progress: no commit after faults: node is not the leader | all seeds | 1/5 | 500 | 49 | 4000206 |
| f10b599 | native | missed (weak) | 2/282 | 0/311 | progress: no commit after isolation: leadership transfer in progress | no snapshots | 2/5 | 500 | 64 | 2000159 |
| 49bd61b | sim | missed (weak) | 2/1748 | 0/1741 | progress: snapshot loop: log entry agrees | no membership | 2/5 | 500 | 55 | 1000002 |
| 49bd61b | native | missed (weak) | 2/1748 | 0/1741 | progress: snapshot loop: log entry conflicts | no membership | 2/5 | 500 | 78 | 319 |
| 62eaa1c | sim | missed (weak) | 3/2500 | 0/2500 | progress: snapshot loop: log entry agrees | all seeds | 1/5 | 500 | 58 | 4000008 |
| 62eaa1c | native | missed (weak) | 2/2500 | 0/2500 | progress: request never answered: shutdown | all seeds | 2/5 | 500 | 76 | 1000023 |
| 497108f | sim | missed (weak) | 1/2500 | 0/2500 | progress: no commit after faults: timed out enqueuing operation | all seeds | 1/5 | 500 | 75 | 3000118 |
| 497108f | native | missed (weak) | 4/1748 | 0/1741 | progress: panic: failed to restore snapshot: raft is already shutdown | no membership | 3/5 | 460 | 91 | 460 |
| 42d3446 | sim | missed (weak) | 3/1228 | 0/1243 | progress: no commit after isolation: leadership transfer in progress | no pipeline | 2/5 | 500 | 74 | 1000486 |
| 42d3446 | native | missed (weak) | 3/2500 | 0/2500 | progress: replicas behind after faults: no leader | all seeds | 3/5 | 449 | 87 | 1000449 |

sim: found 0 of 34 (0%, 95% interval 0% to 10%); 0 of them without leaving out any seeds
sim: 0 of the 26 bugs that no part of the harness was made for (95% interval 0% to 13%)
sim: not counted, but some failure became significantly rarer for 1 more: 6e41709
native: found 0 of 34 (0%, 95% interval 0% to 10%); 0 of them without leaving out any seeds
native: 0 of the 26 bugs that no part of the harness was made for (95% interval 0% to 13%)
native: not counted, but some failure became significantly rarer for 0 more: 
only sim: 0; only native: 0; recall difference 95% interval +0 to +0 points

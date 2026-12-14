# The rate of the spec sets

The rate BT5 asks for ([`composition.md`](composition.md) section 1, #1093), over the first three
feature spec sets: the shop (#1094, PR #1202), the rest rule (#1095, PR #1204) and the ground loot's
claims (#1096, PR #1238). The owner looks at PQ8's answer again on this number (D68 in
[`decisions.md`](decisions.md)); this page records it and changes no decision.

## The rate

| Per feature spec set | Mean of the three | Lowest | Highest |
| --- | --- | --- | --- |
| `TestSpec` functions | 14 | 12 | 17 |
| Days, lane start to merge | 0.031 (44 min) | 0.024 (35 min) | 0.043 (62 min) |

Together: **3 features, 42 `TestSpec` functions** (80 with the rows added to shared tables) **in
0.092 of a day** (132 min) of agent lanes. A day here is 24 hours of wall clock, not a working day,
and the time is agent time, not owner time (see "What the days count"). Each of the three PRs states
its own figure as "under one" day.

## Specs

| | Shop | Rest | Ground loot | Total |
| --- | --- | --- | --- | --- |
| `TestSpec` functions added | 12 | 17 | 13 | 42 |
| Rows added to shared tables | 38 | 0 | 0 | 38 |
| Lines added, test seam and other files included | 1096 | 675 | 525 | 2296 |

A spec is a `TestSpec...` function ([`agents/test-strategy.md`](agents/test-strategy.md), "The brain
spec suite"). Most are tables, so a function holds several cases: the count is of functions, not of
subtests. The shop's 38 rows are 7 shop states in each of 5 errand tables, and one deed ("visits a
merchant in sight") in each of 3 state tables. Function counts, on the merge commits `5054948`,
`49ae544` and `8e7b7e2`:

```sh
git diff <commit>^1 <commit> -- 'internal/botclient/spec_*_test.go' | rg -c '^\+func TestSpec'
```

## Time

All times are UTC. "Lane start" and "merge" are state changes of the lanes that built the sets, from
the state logs of the two lanewright runs (on the owner's machine, not in the repository); "PR
opened" is GitHub's.

| | Shop | Rest | Ground loot |
| --- | --- | --- | --- |
| Lane start | 12-12 23:05 | 12-12 23:41 | 12-13 19:58 |
| Merge | 12-12 23:40 | 12-13 00:17 | 12-13 21:00 |
| Review fix rounds | 1 | 0 | 0 |

| Span, minutes (days) | Shop | Rest | Ground loot | Sum |
| --- | --- | --- | --- | --- |
| Lane brief written to PR opened | 15.5 (0.011) | 19.2 (0.013) | 35.6 (0.025) | 70.3 (0.049) |
| Lane start to ready for review | 23.0 (0.016) | 27.0 (0.019) | 48.8 (0.034) | 98.8 (0.069) |
| Lane start to merge | 34.7 (0.024) | 35.9 (0.025) | 61.7 (0.043) | 132.2 (0.092) |

The first span is what the shop and rest PRs report as their "about 16" and "about 20" minutes.
The rate above takes the last one, the whole lane.

## What the days count

They count the wall clock of one agent lane for each set: preparing the lane's brief,
implementation, review and fix rounds, CI, waiting for the machine's shared test lock while other
lanes ran, and the merge gate. The three lanes ran one after another, so no minute is counted
twice in the sum.

They do **not** count:

- **owner time**: no source records it;
- the agents' active time or tokens: a lane has several agents, and the logs record state changes,
  not work;
- planning the runs and filing the issues;
- the groundwork the sets stand on: BT1's driver, builders and prefixes (#1083), and BT4's tables
  (#1087), which the shop adds rows to.

From the first lane's start to the third's merge the calendar shows about 22 hours, almost all of
it idle time between the two runs. It is not a measure of the work.

## What the three sets reach

The other BT5 numbers, as the three PRs state them. The rate is for sets of this depth.

| | Shop | Rest | Ground loot |
| --- | --- | --- | --- |
| Statement coverage, specs / white-box | `shop.go` 95.4 % / 96.6 % (specs with their table rows 96.2 %) | the rule's six functions 100 % / 93.1 % | item claims 100 % / 100 %; `loot.go` 74.3 % / 67.9 %; `lootslots.go` 48.1 % / 39.5 % |
| Hand mutations caught | 4 of 4 | 3 of 3 | 4 of 4, and 6 more |
| Seam list after the PR | 101 names in 10 files | 113 in 11 | 119 in 13 |
| CI, `internal/botclient` with `-race` | 140 s | 133 s | 309 s (`main` at its base: 359 s) |

Each PR reports that what its specs add is smaller than the runner's run-to-run noise; the three
times are not a comparison of the sets.

## The hunter's sets, for comparison

Not part of the rate. The hunter's sets (#1097, PR #1249) are 19 features in 57 `TestSpec` functions
and 36 table rows, 66 minutes from lane start to merge: 3 functions and about 3.5 minutes a feature.
They are not comparable with the three above. Several of the 19 are a single rule, and several sets
are far under their white-box tests (shots 25.1 % against 73.9 %, the servitor 45.3 % against
94.5 %, corpse casts 66.1 % against 95.5 %). Part of that is code the hunter does not play, and part
is real gaps. Both the specs and the time of a feature depend on what counts as one and on how deep
its set goes.

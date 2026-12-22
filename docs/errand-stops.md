# Where errands stop, from a home run

The table of ME3 ([`composition.md`](composition.md) section 8, #1135): the give-ups that ER1's
counters recorded in one home run, by errand, step and reason. It says which errand steps fail
live, which is what the errand helpers of NB6 have to be shaped by, and where the trainer (#1051)
and the two multisell errands (#776) stop.

## The run

| | |
| --- | --- |
| Build | `9b4abd0`, with the four rest switches of FE2 each on for about half the bots |
| Time | 2026-12-14, from 07:26:56; counts read at 11:30:08 (+02:00) |
| Bots | 1,000, all online at the end, 929 of them at level 40 or above; about 4,005 bot-hours |
| Source | the run's last dashboard snapshot, `metrics.errand_giveups_total` |
| Give-ups | 2,279 |

The accounts and levels in the tables are from the run's log: its `errand: gave up` lines up to
the time of the snapshot. They are 2,279 lines, and agree with the counters in every row.

## What is counted

One count is one call of `giveUp`
([`giveup.go`](../internal/botclient/giveup.go), which also names every step and reason).

- **No rate can be read.** Nothing counts the visits that started or succeeded, so a row has a
  count and the number of accounts that wrote it, and no share of attempts.
- **A give-up is not always the end of an errand.** The trainer errand, for one, drops the
  trainer or the spawn it failed at and goes on to another. When none is left to walk to, a walk
  that ended `unreachable` may be followed by a gatekeeper hop to a landing from which a walk
  reaches one (#1408): the try still counts as `trainer` / `walk` / `unreachable`, and the hop's
  own failures are `trip` rows. Both the table below and its counts predate the hop.
- **One failure can stand in two rows.** A supply trip that its gatekeeper trip fails records
  the `trip` row and a `supply` row.
- **`talk` is the whole approach to an NPC:** the walk to its spawn while it is out of sight,
  the walk to a stand point, the selection and the talk. `talk` / `unreachable` is a walk that
  did not arrive, not a talk that failed. The `walk` rows are the walks an errand makes outside
  that approach.
- **The shop's `no_link` is wider than its name:** the merchant's page opened and the visit found
  nothing to ask it for, because the page lacks the link or a list is no longer wanted by then.
- **A missing row is not a success.** It says that no give-up was recorded: the errand may not
  have started. `class`, `signs`, `shadow`, `exchange`, `olympiad`, `newbie`, `handover` and
  `fare` have no row.

## The table

The errands are in the order of their give-ups, the rows of an errand too.

| Errand | Step | Reason | Count | Accounts |
| --- | --- | --- | ---: | ---: |
| shop | talk | unreachable | 608 | 246 |
| shop | talk | clicks | 485 | 162 |
| shop | page | no_link | 361 | 245 |
| shop | request | unanswered | 39 | 32 |
| shop | link | unanswered | 10 | 9 |
| market | talk | lost | 146 | 120 |
| market | list | unanswered | 6 | 6 |
| trainer | walk | unreachable | 62 | 32 |
| trainer | start | timeout | 24 | 18 |
| trainer | talk | clicks | 24 | 15 |
| trainer | talk | timeout | 16 | 16 |
| trainer | walk | timeout | 9 | 9 |
| trainer | walk | not_at_spawn | 5 | 4 |
| trainer | page | no_link | 3 | 2 |
| trainer | list | timeout | 1 | 1 |
| trainer | request | timeout | 1 | 1 |
| scrollsale | post | timeout | 132 | 62 |
| warehouse | page | no_link | 116 | 91 |
| warehouse | talk | clicks | 6 | 5 |
| warehouse | start | no_npc | 2 | 2 |
| warehouse | talk | unreachable | 1 | 1 |
| trip | talk | unreachable | 71 | 51 |
| trip | request | unanswered | 30 | 30 |
| trip | talk | clicks | 5 | 5 |
| itemsale | post | timeout | 44 | 37 |
| itemsale | claim | timeout | 10 | 8 |
| itemsale | walk | unreachable | 3 | 3 |
| itemsale | request | refused | 1 | 1 |
| itemsale | request | unanswered | 1 | 1 |
| itemsale | request | unsettled | 1 | 1 |
| supply | walk | unreachable | 42 | 34 |
| supply | talk | no_route | 1 | 1 |
| craftgive | walk | lost | 4 | 4 |
| craftgive | walk | timeout | 3 | 3 |
| craftgive | request | refused | 3 | 3 |
| crafthandover | post | timeout | 2 | 2 |
| dyes | talk | clicks | 1 | 1 |

## By what failed

The same 2,279 give-ups, grouped by the helpers that NB6 names.

| What failed | Count | Share | Rows |
| --- | ---: | ---: | --- |
| The approach to an NPC | 1,201 | 52.7 % | `talk` with `unreachable` or `clicks`: shop 1,093, trip 76, trainer 24, warehouse 7, dyes 1 |
| A page without the link needed | 480 | 21.1 % | `page` / `no_link`: shop 361, warehouse 116, trainer 3 |
| The wait for another player, and the trade with one | 194 | 8.5 % | `post` 178 (scrollsale 132, itemsale 44, crafthandover 2), itemsale `claim` 10, `request` 6 (itemsale 3, craftgive 3) |
| A store gone before the bot reached it | 146 | 6.4 % | market `talk` / `lost` |
| A walk outside the NPC approach | 128 | 5.6 % | trainer `walk` 76, supply 42, craftgive 7, itemsale 3 |
| The wait for the server's answer | 87 | 3.8 % | shop `request` 39 and `link` 10, trip `request` 30, market `list` 6, trainer `list` and `request` 2 |
| Other | 43 | 1.9 % | trainer `start` 24 and `talk` / `timeout` 16, warehouse `no_npc` 2, supply `no_route` 1 |

- **Most give-ups are at the approach to an NPC.** Of its 1,201, the walk did not arrive in 680
  and the clicks ran out in 521. In no row of the approach was the NPC missing from its
  spawn; the only `not_at_spawn` rows are 5 of the trainer's own walk.
- **A page without its link** is 480, after the approach had worked.
- **Of the trades with a player**, 178 are a post that ran out with no trade while the bot had
  no request of its own out. 16 got as far as a claim or a request.

## The trainer (#1051)

145 lines from 62 accounts, at levels 42 to 61; none at 35 or below.

| Step | Reason | Count | Accounts | Levels | What follows |
| --- | --- | ---: | ---: | --- | --- |
| walk | unreachable | 62 | 32 | 42-60 | that spawn is left out, the errand goes on |
| talk | clicks | 24 | 15 | 47-60 | that trainer is left out |
| walk | not_at_spawn | 5 | 4 | 54-57 | that spawn is left out |
| page | no_link | 3 | 2 | 49-52 | that trainer is left out |
| start | timeout | 24 | 18 | 42-60 | no errand before the next level: "each trainer it tried failed it" |
| talk | timeout | 16 | 16 | 49-58 | no errand before the next level: "the trainer's page never opened" |
| walk | timeout | 9 | 9 | 50-61 | no errand before the next level: "its walk to a trainer's spawn got nowhere" |
| list | timeout | 1 | 1 | 59 | no errand before the next level: "the trainer's skill list or answers never came" |
| request | timeout | 1 | 1 | 56 | as above |

The five `timeout` rows are not a step's own wait: each is the trainer errand's bound of 5
minutes running out (`giveUpTrain`), recorded at the step the errand stood at then. The quoted
text is the `why` of its `trainer: giving up` line, of which the log has 51.

The case of #1051, Human Warriors and Knights of Gludio at levels 26 to 30, is not in this run:
at its end there is one Warrior, at level 37, and no Knight. So the run neither shows nor clears
it. Six of the lines are from four bots whose nearest town at the end was Gludio (at levels 51
to 57: `walk` / `unreachable`, `timeout` and `not_at_spawn`, `talk` / `clicks` and `timeout`);
a bot's town at the end is not proof of where its line was written.

## The shop and the warehouse (#1259)

The causes of the four rows, read from the server's dialogs, the datapack and a route probe on
the home run's geodata. The log names no NPC, so which share of a row each cause wrote is not
measured.

| Row | Cause |
| --- | --- |
| shop `talk` `clicks`, `unreachable` | Every NPC with a buylist counted as a merchant: castle chamberlains, mercenary managers and clan hall managers too. No route reached 61 of their 62 spawns, and their pages sell to the residence's owner alone. In the later `09dcc86` run, five accounts wrote 73 `clicks` each beside Dion castle. |
| shop `page` `no_link` | A manor manager's page (24 spawns, all reachable) links the manor alone; a few merchants' first page lacks Sell or a list's link; and a list no longer wanted when the page opened was counted and its merchant shunned, though nothing failed. |
| warehouse `page` `no_link` | 18 of the 50 spawned keepers are freightmen, whose pages link freight alone; two more have no page. |

The travel map now holds only the lists and keepers a page serves, and a visit that nothing is
wanted from ends with no give-up. Still expected: a chaotic bot's `-pk` page links nothing.
Not established: any `unreachable` left at an ordinary merchant or keeper.

## The multisell errands (#776)

**There are no rows: neither the shadow rental nor the list 1001 exchange started.** The
counters have no `shadow` or `exchange` key, the log has no such line, and the rules `shadow` and
`exchange` made no decision in the run (`metrics.rules`, both 0).

So they stop before the first step that ER1 records. `giveUp` does not see the conditions under
which a visit starts, and the run's files do not say which one held. What can be said:

- The persona's feature was not the gate. `FeatureMultisell` is a feature of the town errands
  part, and the personas of all six presets that played are built on `DefaultPersona`, which has
  every part.
- A supply trip can be set out to the town of a list's NPC (`multisellTown`), but a `supply` or
  `trip` row does not say where the trip was going. The counters therefore do not say whether
  any bot set out for such a town.

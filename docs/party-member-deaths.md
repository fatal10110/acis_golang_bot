# Members that lose their leader (#1732, new brain)

Night 8 (build `92e72e4`, 2027-01-01 21:00 to 01-02 07:31, 1,000 bots) is the first whose `bot: died`
lines name a join member's walk ([party-follow](new-brain/party-follow.md), "A member's death away
from its leader"): 5,120 deaths, 2,036 of members, `walk` `with` 887, `behind` 614, `joining` 476,
`returning` 59. `behind` means the member stood within `GatherRange` of its leader this life and is
farther now. Of the 614, 518 are more than 2,500 from the leader and 394 more than 6,000 (median
9,650); 335 have `walk_rule` `follow`, and 540 had joined more than 10 minutes before.

## How they lost the leader

From the leader's and the member's own lines before each death. One row a death, the first that
holds from the top; the windows are 10 minutes (5 for a dead leader). The last four columns are the
member's `walk_rule`.

| How | all | >2,500 | >6,000 | `follow` | `rest` | fight, loot | other |
| --- | --- | --- | --- | --- | --- | --- | --- |
| the leader left after a raise (rule `leave`) | 132 | 124 | 109 | 55 | 26 | 34 | 17 |
| the leader restarted in town | 33 | 31 | 25 | 15 | 5 | 8 | 5 |
| the member itself left by scroll after a raise | 39 | 34 | 17 | 27 | 7 | 1 | 4 |
| the member on its own errand (supply, shop, travel, hand-over) | 38 | 31 | 26 | 0 | 0 | 0 | 38 |
| the leader dead, not yet gone | 44 | 16 | 8 | 19 | 12 | 12 | 1 |
| no way (unreachable, cut off) | 6 | 6 | 6 | 5 | 1 | 0 | 0 |
| the leader picked another spot | 165 | 143 | 113 | 106 | 20 | 38 | 1 |
| none of these | 157 | 133 | 90 | 108 | 24 | 25 | 0 |

The log has no line for a leader's own walk or supply trip, so "picked another spot" is a pick, not a
seen departure, and "none" holds the rest.

Against the same event without a far member death (within 300 s of the event, the deaths those more
than 2,500 from the leader):

| Event | Events | followed by one | share |
| --- | --- | --- | --- |
| the leader left after a raise | 486 | 95 | 19.5 % |
| the leader died | 882 | 110 | 12.5 % |
| the leader restarted | 264 | 20 | 7.6 % |
| a member left after its own raise | 880 | 32 | 3.6 % |
| the leader picked another spot | 5,473 | 186 | 3.4 % |

The first rate is partly by definition (a far death needs a leader that went far). A control that is
not: leaders raised in their party, any member death within 300 s, by whether the leader then left.
It left: 165 of 438 (38 %), a `behind` death in 93. It stayed: 18 of 84 (21 %), a `behind` death in
6. A leader stays where fewer monsters are, so this too leans the same way.

The chain behind the first row: a raised leader with a pack on it reads its Scroll of Escape (#1701),
with one to three members beside it (422 of 467 leader scrolls). The members saw it teleport, but
their answers rank below the rules that fight and rest: the supply trip a teleported leader starts
runs only with no attacker, once in 10 minutes, and under rule `supply`, which is under `rest`,
`rebuff`, `loot` and `assist`; rule `follow` walks back through the same monsters. The scroll itself
works from a pack: 20 of 1,798 raised bots that left by scroll died within 25 s.

## The change

A join member whose bot leader teleports, in its sight, to the town the member's own Scroll of Escape
lands in, reads that scroll at once, under attack or not (death's rule `leave`, the one the raised
leader left by; `party/leftbehind.go`). It covers both town rows above, 165 of the 614 `behind`
deaths, 155 of the 518 far ones. It writes `bot: leaving after its leader`.

Not for a member on a gatekeeper trip, one with karma or in a combat zone, one already on its way out
after its own raise, one with no scroll, or one within 3,000 of the landing. A member of a player's
party is as before (#941). With the recall under way it holds the fight rules, as the raised bot does.
A scroll cut or gone nowhere, or the leader back in sight, ends it. A member with an attacker one is
the common case (half the members that died 25 to 200 s after a leader's scroll, near its place, had
one), so the condition is not the raised bot's pack.

No leader waits, so no party stands still: the leader's time at its spot is unchanged. The costs are
one scroll a member a departure, and that the member no longer starts the supply trip a teleported
leader gave it (it restocks by its own triggers beside the leader).

It cannot save a member that dies before its recall ends, the leader's 20 s cast and then its own.
Of the members' first deaths after a leader's scroll, 91 `behind` ones came 45 s or later after the
leader's line: the most the change can take from that row on a night like this one.

## Not changed

- **A leader that waits before it leaves for a spot.** A pick is followed by a far death in 3.4 % of
  cases, at the level of any five minutes of a party. A 1 min hold on each of 5,473 picks costs up to
  91 leader-hours a night for 186 deaths, and of the far deaths after a pick few lie between the old
  spot and the new one: the member is elsewhere already.
- **The walk of a joining member**: see [party-follow](new-brain/party-follow.md).

## What the next run tells

`bot: leaving after its leader` lines, and the member deaths within 300 s of them; `walk` `behind`
deaths after a leader's `bot: leaving after the raise` or `bot: restart`.

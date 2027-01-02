# The party's member side: follow, pull, assist, raise and the town (`internal/brain/party`)

Notes of the `party-follow` lane (part of #1162 and #1225, NB10, group 3). `follow.go`, `town.go`, `pull.go`
and `raise.go` of `internal/brain/party/` are the port of the present brain's `follow.go`,
`party_pull.go`, `party_town.go`, `raise.go` and the rule `ruleAssist` of `support.go`. The lane has **no
entry**: no `feature_party.go`, no spec registration (`party` does not join `brain.Tags()`, so no tag
becomes due and no `TestSpec...` is retagged or split; they stay on the present brain, tagged `party`).
Rule names and attribution are unchanged: `follow`, `pull`, `raise` and `assist` are `FeatureParty` rows
(`leader` is death's). The package starts no goroutine, sends no frame itself and reads no clock (the
clock is the `now` of each call).

## What is the same

Every condition of the rules is the present one, line by line: the slot (its angle and radius drawn once
per leader, the re-path alarm, the walk/run toggle, the stand-up first, `still`, the last report of a
leader out of sight), the pull (`pullLeader`, `atSlot`, `mayPull`, the gather hold), the defend plan
(`mateHit`, `defendLive`, `DefendTarget`), the raise (the means, the claims, the walk to a corpse out of
sight, `RaiseProposed`'s hold) and the town of a player's party member (`townOf`, the leash, `spawnWalk`,
`townStep`, the drop, the trip to the leader's town, the recall by scroll or `/unstuck`). The white-box
tests of the present brain (`follow_*_test.go`, `party_pull_test.go`, `party_raise_test.go`,
`party_player_town_test.go`) are ported to package tests driven by events and the clock over a real
walker, combat, orders, death, party buffer and trip (`follow_harness_test.go`).

## The bug fixed in both brains: #1225, first half

A member of a player's party out of town whose leader teleported away recalls after it
(`ChaseRecall`). The present rule read its scroll whenever the leader landed in *some* town. The member's
own scroll lands at the restart point of the region *it* stands in (the Turek spot is nearest Gludin, its
region restarts in Gludio), so it reads the scroll to follow only when its own escape town (`Trip.EscapeTown`) is the town
the leader landed in.

The issue wants the other case to take "the way it takes with no scroll", which is `/unstuck`. The server
(read, not guessed): `/unstuck` casts skill 2099 or 2100 (`unstuck.Decide`), the Scroll of Escape casts
2013; all three are `skillType RECALL` with no `recallType`, and the cast lands through
`recallLivePlayer` -> `restartpoint.Resolver.Recall` for the caster. So `/unstuck` lands in the member's
own restart town too, not in the leader's, and the first reading of this lane (neither recall on a
mismatch) was wrong in the field: a member out of town has `TownLeash` none (`LeashNone`: it is in no
town), so `TownTick` never plans `tripToLeaderTown` there, rule `follow` walks it to the leader's
reports, and it never takes the gatekeeper (the Turek probe: main recalls at +2 s and is at the
gatekeeper at +17 s; a head that never recalled left the member walking).

**Decision (as #1225 asks): gate only the scroll.** `ChaseRecall` answers the scroll only when the
member's own escape town is the town the leader landed in; on a mismatch it answers `/unstuck`
(`false, !Refused && !escape.Open`), and a leader that landed in no town stays `(false, false)`. The
member lands in its own town; there `TownLeash` is `LeashLeft`, `TownTick` plans the gatekeeper trip to
the leader's town (`tripToLeaderTown`), and rule `travel` takes it. Spec first on the present brain
(`spec_party_recall_town_test.go`: the two Gludin cases recall by `/unstuck` and, past the landing in
Gludio, click the gatekeeper under rule `travel`), the same fix there (`party_town.go`) and here
(`ChaseRecall`), proved on the new brain by `TestChaseRecallToItsOwnEscapeTown` (four cases on the Turek
spot) and, for what follows the landing, `TestTownTickTakesAGatekeeperToItsLeadersTown`. The present
white-box `TestPlayerPartyLeaderRecall*` put the leader's landing in the town nearest the bot, which was
the bug's setup; they land in `town` now and two cases assert the mismatch (`/unstuck`). The
`strandsAt` half is party-spots' (#1225 stays open).

Off answer: with no `Trip` the escape town is the nearest town (the trip's own fallback), none without a
travel map (then `TownOf` finds no landing town either).

## Hooks of the package

| Hook | Set by | Off |
| --- | --- | --- |
| `FollowHooks.BotsBehind(slot, lead, now)` | party-spots' gather (its `botsBehind`) | false: a pull is never held for a lagging bot member |

(`Hooks` also keeps the lead lane's `StoreOpen`, `WorkshopCall`, `ArenaTrip`, `Hunted`; `ArenaTrip` is read
here as well.)

`FollowDeps` (each nil is the feature off, the comment on the field gives the answer): `Walker`, `Combat`,
`Rest`, `PartyBuffer`, `Stand`, `Rand`, `Log`, `Build`, `Errand` (the kernel's errand fact), `Errands`
(its list), `Newbie` (the Newbie Guide's errand, by value), `Training`, `SupplyTrip`, `Gear`, `StoodAt`,
`Escape`. The party's own `Deps` already hold `Orders`, `Spots`, `Death`, `Trip`, `Pvp`.

## What the party sets (the entry's wire call)

| Package | Hook | From |
| --- | --- | --- |
| death | `PartyTrip`, `ChaseRecall`, `RecallAfterLeader`, `LeaderReported` | `PartyTrip`, `ChaseRecall`, `RecallAfterLeader`, `LeaderReported` |
| partybuffer | `PartyTrip`, `TownOf` | `PartyTrip`, `TownOf` |
| combat | `DefendTarget` | `DefendTarget` |
| orders | `DropPlans` | `DropPlans`, chained after partybuffer's `Drop` |
| training | `Held` | the entry's closure: `view.Leading(w) \|\| party.Carried() \|\| spots farming` (`Carried` answers false until party-spots; training.md) |
| every errand's `errand.Visitor` | `SetParty(party)` | `*Party` is an `errand.Party` (`TownLeash`, `SpawnWalk`); a nil `*Party` gives errand's nil answers |

## What the entry calls (rows, handlers, sends)

| Kernel name | Method | Note |
| --- | --- | --- |
| rows `follow`, `pull`, `raise`, `assist` | `Follow(now)`, `Pull(now)`, `Raise(now)`, `Assist(now)` | pacing stated on each: one frame per decision through the frame pacer |
| ahead of the rules (`playerTownTick`) | `TownTick(now) bool` | the bool is "the stays wait"; it sends nothing |
| handler of Attack and MagicSkillUse (`mateHit`) | `MateHit(attacker, target, now)` | the leader's own hit is partybuffer's `Event` |
| sent: ActWalkRun | `FollowSent(a, now)` | the run toggle's settle |
| sent: ActLeaveParty | `LeavePartySent()` | resets death's watch; `Orders.Sent` clears the withdrawal |
| sent: ActCast / ActUseItem | `RaiseSent(a, now)` | after `Combat.CastSent` / `ItemSent`; a scroll's read is held as a cast in flight |
| SystemMessage 1513 | `RaiseProposed(id, now)` | |
| wake sources | `FollowDue/FollowSpend`, `DefendDue/DefendSpend` | the present alarms "follow" and "defend" |
| `Stranded`, `Carried` | unchanged stubs | the strand is party-spots' |

## Choices

1. **`PartyTrip` and `TownOf` are here**, as party.md names them, although the plan files `partytravel.go`
   under party-spots: `PartyTrip` is `Trip.Follow() && Trip.Active()`, which death, partybuffer, follow,
   pull and raise all read. party-spots calls `p.PartyTrip()` and `p.TownOf()`; do not define them twice.
2. **`Stranded`/`Carried` stay stubs.** The strand state is party-spots'.
3. **The gather's lag half of the pull is a hook** (`BotsBehind`), its buffs half calls
   `PartyBuffer.SlotBuffsDue/BuffHold` directly with the clocks in follow's state.
4. **`errand.Visitor` gets a nil-safe `SetParty`** (additive, `errand/approach.go`): `Config.Party` is set
   at construction, before the party is wired; the party's wire sets it (`feature_party.go`).
5. **Town errands are dropped through `errand.Errand.Drop`**, for every errand of the kernel's list whose
   `Town()` is true, not by name. Every `Drop` guards its own state (the shop's runs even when idle, as the
   present `shop.teleported`; warehouse fails only a running request). The present brain ends the market
   visit the same way (`b.market.active()`, #1465, which tested an id nothing set before); the market errand
   (on the new brain now) reports `Town()`, its `Drop` ends the visit and its `Visits()` shows the awaited click.
   The valuables round's phase of the present `townErrandUp` is the valuables' `roundErrand`, whose `Town()` is true.
6. **`townStep`** reads the visits of the `Town()` errands (`Visit.InFlight`), the supply trip's escape
   hold (`SupplyTrip.Escaping`) and, while the supply trip runs, the gatekeeper's visit (`Trip.Errand`),
   the gear's step (`Gear.Until`), an open trade and a cast.
7. **`ownTrip`** is `Trip.Active() && !Trip.Follow()` less the supply trip, the arena trip
   (`Hooks.ArenaTrip`) and the trainer's hop (`Training.HopDriving`, new, nil-safe, in `training/hop.go`).
8. **The raise's cast bookkeeping.** An `ActCast` is `Combat.CastSent`'s; a scroll's `ActUseItem` with a
   skill is held through `Combat.HoldCast` (new): the same three fields and `HoldSkill`, without
   `CastSent`'s attempt on the corpse. The refusal 1513 ends it through `Combat.CastAnswered`.
9. **No `Rand` draws the middle**: a slot straight behind the leader at the shortest radius and the
   shortest delay.
10. **A brain with no walker** does not match `follow` at all (the present brain always has one).
11. **A far member plans less** (#1613): it keeps its slot and its route while the leader's shift is
    small against its way there, and keeps a capped route through the leader's stops
    ([walking](../walking.md#follower-and-moving-destinations-306)); the present brain does not.
12. **A leader on another floor is followed there** (#1672): a new slot, the walker's arrival and
    rule `pull`'s gate read the geodata layer as well as the map
    ([walking](../walking.md#follower-and-moving-destinations-306)); the present brain reads the map
    only.

## Exports added outside the lane's files (additive, nil-safe)

`combat/export_party.go`: `Combat.SupportAllowed` (the support gate for a corpse, `patients` skips the
dead) and `Combat.HoldCast`. `trip/trip.go`: `Trip.FollowTrip` (marks the trip `PlanPath` planned as the
member's, the present `tr.follow = true`). `errand/approach.go`: `Visitor.SetParty`. `training/hop.go`:
`Training.HopDriving`. No `botclient` export was needed (`surface_party_follow.go` is not added).

## The cut off member (#1678)

A member whose walk to its leader ended unreachable asks `spots.LeaveCutOff`: on ground from which
no gatekeeper and no spot is reachable it recalls (docs/walking.md, "Places no walk leaves"), and
once a recall took it nowhere it walks off by water (#1684). That walk keeps the turn of rule
`follow` wherever the leader is, and a follower takes no swim or drop that ends on such ground. The
present brain has neither.

## A member's death away from its leader (#1732)

A third of a night's deaths were join members, which hold no spot, and the record of the death named
neither the leader nor the walk. For a member with a `join` slot the new brain's `bot: died` line
adds (one line a death, `memberwalk.go`):

| Field | Holds |
| --- | --- |
| `join_leader` | the leader the slot names |
| `leader_dist`, `leader_pos_age` | how far off it was (-1 unknown) and how old that position is (`0s`: in sight) |
| `join_age`, `seated_age` | how long the slot has named it in this session (the slot itself may be older), and the bot has been in the party under it (empty: not seated) |
| `was_with_leader` | whether the bot stood within `GatherRange` of it, alive, at any time since the join |
| `walk` | `with` (within `GatherRange`), `behind` (was, this life), `returning` (not since its death), `joining` (never yet) |
| `walk_rule`, `walk_rule_ago` | the last rule of this life that says what the bot was on: none that answers a fight, a heal, a mate or a message (`death/trail.go`); on every bot's line since #1690, beside `errand` ([town bot deaths](../town-bot-deaths.md#not-named)) |

Nights 6 and 7 (runs 1d1635a and db26cd5; the tables are on #1732) put joining from elsewhere first
among the deaths far from the leader, and supported no change of the walk itself: refusing the walks
the route question (#1564) reads as crowded would cost hundreds of member-hours of party time for
a few dozen deaths, a gatekeeper does not make the walk safer, and a leader's wait answers few of
them. The next home run's lines say where on its way a member dies.

Night 8's lines give the members that were with their leader and lost it, a large part of them as
the leader recalled to town: such a member now recalls after it
([member deaths](../party-member-deaths.md)).

## What is left

The entry (`party-entry`), the strand and the spots' gather (`party-spots`: `Stranded`, `Carried`,
`BotsBehind`, `partyTripEvent`), the live scenarios on the new brain (`party-live`), and `#1225`'s
`strandsAt` half. The new-brain specs of `spec_party_follow_test.go`, `spec_raise*_test.go` and
`spec_errands_test.go`'s party calls are registered by the entry.

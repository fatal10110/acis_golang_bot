# The arena trip on the new brain

Notes of the `field-modes` lane (part of #1164 and #1092). `internal/brain/arena` is the port of
`internal/botclient/pvp_arena.go` (docs/pvp/finding.md "Sources", docs/pvp/guards.md "Arena edge", D38, D39):
every 90 minutes or so a pvp bot walks (or takes a gatekeeper) to the nearest arena, fights the players of its
tier inside while another is there, and leaves after five minutes alone or twenty in all. The rows are `arena`
(the trip), `arena leave` (the leave once the stay is over, ahead of `attacked`) and `arena fight`. The arena
ground (which arena holds a point, the edge guard, the five-deaths-in-an-hour window) was pvp's already
(`pvp/arena.go`, `karma.go`); this package is the trip. Rule names, attribution and every condition are the
present ones.

## The entry

`feature_arena.go`: the place `arena`, `FeatureArena`, the tag `arena`, a wire and no always part. It supplies
the three rows, the errand `arena` (`b.addErrand`) and the handler `arenaWarp` of the bot's own warp (the
derived `OwnWarp`; `events.go` lists it after `gatekeeperFlag`, which sets `Record.Gatekeeper` first, and before
`siegeWarp`; that order is a contract and the entry only registers the name). It has no sent hook: its one Esc
and its stop move are recorded by pvp's `guardSent`, which reads every frame that goes out. It sets
`pvp.Hooks.ArenaActive`, `ArenaEnd` and `ArenaDied` and `party.Hooks.ArenaTrip`.

## Choices

1. **The errand is counted, not named, and no town errand.** `Name() "arena"`, `Active` the trip, `Town() false`,
   `Visits() nil`, `Drop` none. The present `onErrand` and `townErrandUp` count the arena, but the party reads
   its town part through `ArenaTrip` (`party/town.go townErrandUp`: `Errand().Town || ArenaTrip()`), so the
   errand's `Town` stays false and the kernel's fact agrees with the status (`Errand` is "" for it, #1092 table
   c). The present `dropTownErrands` does not name the arena either (table e has no arena row), so `Drop` is
   nothing: the party's town drop calls it only for a town errand, and the trip's own end is `End`.
2. **The Esc is pvp's record.** `arenaLeave` asked the guard's `escFor` and `escLead`. pvp's `GuardSent` records
   every `ActTargetCancel` that goes out, whichever rule wrote it, so `Pvp.EscHonoured(now)` (new, in
   `pvp/fieldexports.go`, nil-safe: off, no) answers "would an Esc still be honoured and none went out for this
   cast". With it the leave sends one Esc per cast, as before. The guard's own Esc and the leave's share the
   record.
3. **`ArenaAt`, `ZoneEdge`, `ArenaEdge`** are exports of pvp's arena ground (`Pvp.ArenaAt(pt) (arena, edge)`,
   the function `pvp.ZoneEdge` and the constant), so the trip does not hold a second copy of the polygon
   reading. Without a pvp the bot is in no arena and a trip that started would end at its first walk.
4. **The constants are copies** of `pvp_arena.go`'s (`arenaEvery` 90 minutes, `arenaJitter` 15, `arenaAlone` 5,
   `arenaStay` 20, `arenaArrive` 100, `arenaLanding` 3500), as the other packages keep theirs; no `surface_*`
   export was needed (the brief expected one; only functions need a name from kept code: `ClassTier`, which
   `surface_olympiad.go` has).
5. **The trip clock draws from the brain's source** (`Deps.Rand`, `b.rng`, pvp's own), `Int64N(2*jitter+1) -
   jitter` as `arenaArm`; the order of the draws is the present one (`TestSpecArenaFirstTripWaitsForItsDelay`
   sets `BrainConfig.ArenaFirst`, which draws none). A nil source draws no jitter.
6. **The bot is free when** `Spots.Farm()` holds or farms beside a spot and has arrived, it is in no bot party
   (`view.InBotParty`), carried by none (`Party.Carried`), out of combat, without karma, on no supply or
   gatekeeper trip and in no duel (`Pvp.Duel(now).Phase == DuelIdle`): the present `arenaReady`.
7. **The planners are the trip's.** `planArena` is `Trip.PlanPath` with the arena's landing radius, with
   `Trip.Onward` restored by `pick` when the deepest arena cannot be planned, the fare and the way back
   `Trip.TownFare` and `Trip.WayBack` (the present `townFare` and `wayBack`), the nearest town
   `Status.NearestTown`, and the travel rule `Trip.Rule` (the present `ruleTravel`). `onFoot` and `locatePlace`
   are the supply trip's second copies (`supplytrip/rule.go`); #1469 owns folding them.
8. **A spec's tag.** `TestSpecArenaOutOfReachIsNoTrip` was tagged `arena, walk`; `walk` is a package of the kernel,
   not a feature, so the tag could never be covered. It is retagged `arena` (the `Features:` line only, no
   assertion), as the supply trip's four walk specs were.

## Pacing

Every walk is the walker's, under the frame pacer; a gatekeeper trip is the travel rule's (its bypasses pass the
bypass gate and `Travel.Gap`). The only frames of the trip's own are the Esc of a cast in flight (one per cast)
and the leave's stop move (one per leave, `Combat.Disengage`), both inside the frame pacer. The fight is
`Combat.Fight`. No sender is new.

## Rewrite rate

Present `pvp_arena.go` 436 lines; new `arena.go` 658 lines (the nil-safe methods, the planning helpers the
present brain reaches in `Brain` and the errand), `doc.go` 19, the entry 54, `pvp/fieldexports.go` 42.

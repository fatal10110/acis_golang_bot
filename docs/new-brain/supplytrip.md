# The supply trip and the town preparation (`internal/brain/supplytrip`)

Notes of the supplytrip lane (part of #1160). The package is the port of `supplytrip.go` (592
lines) and `townprep.go` (74) of the present brain, with the entry `feature_supplytrip.go`: the
rows "escape" and "supply", the errand "supply", the handler "supplyWarp", the sent hook
"supplyTripSent", the start, and the hooks of the packages below that it owns. Rule names and
frame attribution are the present brain's.

## What it holds

| For | Exports |
| --- | --- |
| rule "escape" | `EscapeRule`, `Escaping` (combat's `Hooks.Escaping`: it clears `escapeAt` and turns the trip into a walk when the recall's hold ended, as the present one) |
| rule "supply" | `Rule`: the trigger read (`due`, `triggers`), the scroll's read, the walk home, the gatekeeper trip through `Trip.Rule` (`gateHome`), `towardGoal`, `planTown`, `shunTown`, `onFoot` |
| the sent hook | `Sent` (stamps `escapeAt` when a Scroll of Escape goes out while a trip is active; it does not change `Active`) |
| the warp handler | `Warped(e, now, gk)`: the trip's end on the bot's own loading-screen teleport (`e.Fast` is none; the path's onward count is read from the trip), then `Arrival` for a landing |
| the preparation gate | `Arm` (start unless a spot is held, death's `Hooks.Revived`, `Arrival`), `Start`, `Arrival`, `Preparing` (spots' hook; disarms lazily), `PrepArmed` (usemeter's and status's: a status must not open the gate), `ToSpot` (orders') |
| the hooks of the trip below | `TripCause`, `Walks`, `SetGoal`, `SetWalk` (the trip's `SupplyCause`, `SupplyWalk`, `SetGoal`, `SetWalk`); `Active` (death's `TripActive`) |
| the shop's | `LoadSendsHome` (D71 row 19), `Active` (the shop's `SupplyActive`, #1451) |
| the errand | `Errand(now)`: name "supply", `Town() == true`, no visits, `Drop` ends the trip and the gatekeeper trip it carries (`Trip.End(now, 0)`, no give-up) |

Every exported method is nil-safe and called on nil in `nil_test.go` (reflection over the method
set, as the shop's).

## Pacing

The package sends nothing of its own except two frames, both through the kernel's send and the
frame pacer. The Scroll of Escape's `UseItem` has no server gate but the item's own
(`network/item_use_gate.go`): it goes out once, and no other before the recall ends or
`escapeRetry` (30 s) passes (`Escaping`: rule "escape" holds every later rule meanwhile, since the
server queues a move or a cast sent mid-cast and runs it after the teleport, `tryLiveMoveTo`); an
item cast also waits behind a cast and a stand-up (`itemAICastBusy`: `storeStandSettle`). The
stand-up is the kit's toggle with its settle window. Walks are the walker's (`GoTo`: one segment
per position tick through the pacer); a gatekeeper trip is the trip's (`Trip.Rule`: the bypass
gate, `Travel.Gap`). Damage does not break the recall (`InterruptOnDamage` stops magic casts only),
so the read waits only for no attacker (`view.SafeToEscape`).

## The hooks (what the features above give)

Each has its off answer in `supplytrip.Hooks`: `DemandFound` (market; false), `BuyCalled` (market:
a customer sale names the bot; false), `DemandTripped` (market's event; nothing), `GearPaid`
(gear's `gearTown` paid flag; false), `FarmOver` (townhops; false), `HuntOver` (workshop, D71 row
25; false), `Stash` and `StashOpen` (warehouse's `stashRows` and `stashOpen`; false). The trip's own
goal town hooks (`GearTown`, `SaleTown`, `BuyTown`) stay the trip's, set by gear, project and
market.

The arrival is one derived event, `facts.TownArrived` (`Deps.Arrived`): the half-speed stash
(`stashDue`), the recipe project (`proj.due`), the customer chain (`chain.due`), the hand-over
(`hand.post`) and the second set's fetch (`gear.fetchDue`, `fetchLooked`) are its handlers, with
the names `stashArrival`, `projectArrival`, `chainArrival`, `gearArrival`, `handoverArrival`
reserved in `derivedKinds` (a name with no handler is dropped, as `booksBought`). The persona's
`Supply.InTown` call stays in the package, after the event.

## Differences from the present brain and from section 5

- **The party's pieces are not hooks.** Section 5 counts `slotMember`, `leaderTeleported`,
  `nearSlotLeader`, `inBotParty`, `leading` and `partyTrip` as calls up into the party. They come
  from below: the slot, `InBotParty` and `Leading` are `view`, the leader watch is
  `Death.Watch()`, `partyTrip` is `Trip.Follow() && Trip.Active()` and the leader's place is the
  world's. The party lane has nothing to set for the supply trip. `inTown` (the enchant's `townOf`
  fact) reads `view.TownOf`, the one zone-then-circle test (#1469).
- **`towardGoal` is the package's,** not gear's: it reads only the goal, the trip and the walker.
  The goal town of each cause is the trip's hook.
- **`storeState.stoodAt`** is the kernel's `stoodAt` (`Deps.StoodAt`, refined by the store when
  it is on), not a hook.
- **Without the gatekeeper trip** (`Trip` nil) the supply trip sets its own walk flag and finds its
  start town through `Status.NearestTown`; it plans no gatekeeper trip.
- **`due` reads the time it is given:** `buyCalled` read the clock itself in the present brain.
- **Order of the warp handlers.** `supplyWarp` runs before `tripWarp` (it ends the trip the
  gatekeeper flag came from; `Trip.Warped` keeps the onward count either way), so it also runs
  before `shopWarp`: the present order was `shop.teleported`, then the supply trip's arrival.
  Both leave the shop due now and keep its round count (brain-orders.md), so they are free.
  The list asserted in `events_test.go` changed with it.
- **`Start` arms unless a spot is held.** The present start armed first and the standing order's
  `goToSpot` cleared it (`ToSpot`); the new start runs after orders' and arms only for a bot
  with no spot held. The first status snapshot (the kernel's forced publish, before this start)
  shows no "preparing" until the first decision, the status hand-off's accepted difference.
- **`ToSpot` is chained:** the entry saves the hook it finds and calls it after clearing the gate;
  townhops chains the same way.
- **Loot's `preparing`** (section 5, row loot -> supplytrip): the new loot package has no counterpart
  hook; nothing here sets one.
- **The errand's `Town()` is true and the veto stays.** The present `townErrandUp` is
  `... || supplyTrip.active() ... && !trip.v.active()`: a supply trip's own gatekeeper trip hides
  it from the town hold. `errandFact` keeps that, so it did not change (see `errand.md`, "The veto
  of Town").

## Specs

`TestSpecSupply*`, `TestSpecTownPrep*`, `TestSpecErrandStatusSupply`,
`TestSpecOrderGatekeeperFlagBeforeTripEnd`, `TestSpecShopDueLoad`, `TestSpecSupplyCause`,
`TestSpecSupplyCauseShots` and `TestSpecSupplyCauseReagents` are registered
(`spec_brains_supplytrip_test.go`) and pass unchanged. Four carried the tag `walk`
(`SupplyNoTeleport`, `SupplySafeWait`, `SupplyGatekeeper`, `SupplyWalk`): the walker is the
kernel's, so the tag was dropped from their comment (docs/new-brain.md section 2 says the tag names
a package, not a feature); the bodies are unchanged. Still unregistered for a missing tag:
`SupplyCauseSpell` (townhops, workshop), `SupplyCauseOfFeature` (gear, warehouse, ...),
`EscapeTownGearTrip` (gear), `ErrandPartyInvitationSupply` (party, partyrooms),
`ErrandTradeRequestSupply` (trade), `SwitchFeatureOff`.

## Rewrite rate

Present: `supplytrip.go` 592 and `townprep.go` 74 (666 lines with the comments). New: `rule.go` 372,
`due.go` 228, `prep.go` 129, `supplytrip.go` 326 (1,055 lines: the comments are carried over, the
`Hooks` block and the errand are new) and `feature_supplytrip.go` 101, the tests 350 lines in
`supplytrip/` and 118 in `feature_supplytrip_test.go`, and a 32-line registration file. About 3
hours of work.

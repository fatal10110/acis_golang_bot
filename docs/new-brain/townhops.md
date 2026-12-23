# The town hops on the new brain

`internal/brain/townhops/` is the port of `internal/botclient/town.go` (#1161): the town hop, the
town bot's rotation between town spells and farming spells (#618), and the town centre of the idle
drift. The entry is `internal/brain/feature_townhops.go`, place `townhops`, feature
`FeatureTownHops`, tag `townhops`. It has no rule, handler, sent hook or errand: the hop's frames
are rule `travel`'s (trip), which is why the feature's packet and pacing story is the trip's (the
frame pacer and the bypass gate). It starts no goroutine; the brain's owns the value.

## What is the same

Every rule of `town.go`: `rotate` (the first call starts a town spell, a town spell over starts the
farming spell, a farming spell over with the bot in town starts the next town spell, gives up the
spot and zeroes the hop's due time), `farmNow`, `farmOver`, `spell` (exclusive of the upper bound,
`lo` with no draw when `hi <= lo`, so the shared generator's draws are the present brain's) and
`planHop` (same preconditions, same nearest-gatekeeper pick with a strict `<` so the first gatekeeper
wins a tie, the same `hopFarms` filter and `rng.IntN` over the destinations even for one). The
persona (`TownPolicy`, `TownPersona`) and `TravelMap.HopDests` stay in `botclient`, which is the
persona's and the map's. The twelve specs tagged `townhops` are registered for the new brain
(`spec_brains_townhops_test.go`) and pass unchanged; none was retagged or split.

## The state: `hopAt` moves here

`travelTrip.hopAt` is not the trip's any more ("hopAt is its own", #1417): `TownHops` holds `hopAt`
and the rotation (`farm`, `until`). The only writers are `PlanHop` and `Rotate`, as in the present
brain.

## Hooks it sets

| Package | Hook | What it reads |
| --- | --- | --- |
| trip | `PlanHop` | `TownHops.PlanHop`; it ends in `Trip.Begin`, which makes the visit and the talk step |
| spots | `Rotate` | `TownHops.Rotate`, with its three side effects (the advance, `Spots.Leave()` on the farm-over-in-town branch, `hopAt` zeroed) |
| rest | `FarmSpell` | the rotation's flag, pure |
| idle | `Town` | the town centre (`idleCenter`): `hops() && (no spot registry || town spell)`, then the status's `NearestTown` |
| status | `TownSpell` | `rotates() && !farm`, pure: not `Rotate`, which advances |
| orders | `ToSpot` | `FarmNow`, chained behind the hook set before it (the supply trip's, which clears the preparation gate: the present `goToSpot` clears it first, then calls `farmNow`) |

`ToSpot` is shared: the entry saves `prev := h.ToSpot`, sets a function that calls `prev` (when set)
and then `FarmNow`, and never overwrites. `chainToSpot` is tested with and without a previous hook.

## Facts it exports to the features above and beside it

- `TownSpell()` is the pure `rotates() && !farm`: the party's `partyCall` ("town spell",
  `partycall.go:18`) peeks it when that feature lands.
- `FarmOver(now)` is the supply trip's rotation cause. The supply trip sits below this feature, so
  this entry sets `supplytrip.Hooks.FarmOver`. The supply trip package is not on main when this
  lands (#1439): the 3-line wire is not here, and whichever of the two PRs lands second adds it to
  `wireTownHops` with its test (`peek[*supplytrip.SupplyTrip](b, "supplytrip").Hooks().FarmOver =
  th.FarmOver`).

## Decisions

- **`inTown`** has no home on the new brain (`party_town.go`'s `townOf` is the party's, enchant's
  `inTown` is enchant's, both unported). The package holds the small body privately: a town zone of
  the travel map (`Zones().Towns`, `HoldsXY`, horizontal) that holds a town of the map, else a town
  within `StoreTownRadius`. It is not `view.InTown`, which is banded by height. The two tests are
  equal to the present `townOf` (nearest within a radius is the same as any within it).
- **Gatekeepers** are the standard ones only (`Gatekeepers()`, then `Gate(gi)`): the dungeon gates
  are never a hop's source.
- **`PlanHop` keeps `Has(FeatureGatekeeperTrip)`**. The hook is called only from the trip's rule, so
  the check is redundant there; it stays for parity and costs nothing.
- **`Town` off answer**: with a persona that has `Town.HopMax == 0` the idle hook returns no centre
  and the drift stays around the anchor, as `idleCenter` does.

## Tests

`TestNilReceivers` calls each exported method on a nil `*TownHops`. The package tests port
`town_test.go`, `town_rota_test.go` and `town_reach_test.go` on the real trip, spots and status
values and an injected clock (`TestPlanHop`, `TestPlanHopSpell`, `TestPlanHopFromVillageMerchant`,
`TestTown`, `TestRotation`, `TestRotationSpellsHold`, `TestFarmNow`, `TestInTown`, and a test of the
generator's draws). `TestTownHopsEntry` holds the six hooks on and off.

## Rewrite rate

Present: the ported part of `town.go` is about 190 lines (`townRota`, `idleCenter`, `townLife`,
`rotates`, `hops`, `rotate`, `farmNow`, `farmOver`, `spell`, `hopSpell`, `planHop`). New:
`townhops.go` 249, `doc.go` 17 and the entry 67 (333 lines), tests 628 (package) and 140 (entry).
About 1.75 times the lines for the same behavior, the extra being `inTown` (which the present brain
shares with the party and enchant), nil-safety and the doc.

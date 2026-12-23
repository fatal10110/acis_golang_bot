# The gear model, the sets and the plan (`internal/brain/gear`)

Notes of the first gear lane (#1161, #1332, `gear-core`). The package is the port of the present
brain's `gear_model.go`, `gear_sets.go`, `gear_second.go`, `gear_plan_cache.go`, `pvp_gear.go`, the
slot, score, beats and plan parts of `gear.go` and the price functions of `market_listing.go`
(`piecePrice`, `pieceCost`, `pieceSpend`, `planPieces`, `shopPlan`, `shopGoal`). It has **no entry**
(no `feature_gear.go`, no spec registration, so no tag becomes due): the errand, the any-town trip, the
second set's withdrawal and the registration are the `gear` lane's, and they are files of this package,
so they use what is here without an export. Rule names and attribution are unchanged (this lane has no
rule). The package starts no goroutine, sends no frame and reads no clock.

## What the package answers

| For | Exports |
| --- | --- |
| what the bot wears | `Worn` (the earring and ring of a full pair a new one replaces: `paired`), `Grade` |
| what beats it | `Beats`, `Upgrade(it, w)`, `WearsNext`, `WearsKept`, `BeatsWorn`, `NextWeapon`, `KeptWeapon(w)`, `FallsBack`, `KeepsForSet`, `SpareSetPiece`, `SetBonus(w)` |
| the plan | `Plan`, `Goal`, `Jump`, `Wants`, `Spend`, `Price`, `PiecePrice`, `PlanPieces`, `ShopPlan`, `ShopGoal`, `Planning`, `LastPlan`, `Plans` |
| the errand's input | `Refuse`, `Refused` |
| the wiring | `Hooks`, `Wire(shop, loot, shots)` |

Every exported method is nil-safe and has a test that calls it on nil (`nil_test.go`).

## The cut between `gear-core` and `gear`

Here: the model, the sets, the second set (`rowSets`, `secondBuy`, `setsUnknown`, `storedPieces`,
`spareSetPiece`), the plan cache, the slots and the beats, the PvP side, the prices, and the plan
functions of `gear.go:1016-1283` (`gearWants`, `price`, `spend`, `planGear`, `freshPlan`, `gearGoal`,
`nextGrade`, `jumpGoal`, `worthBefore`) with `upgrade`/`wearsNext`.

`gear`: `ruleGear` and `gearState`'s errand fields (`obj`, `until`, `room`, `retried`, `off`, `looped`,
`tookOff`, `warnLoop`, `heldBack`, `sent`, `gearStamp`), the any-town trip (`gear_town.go`), `setFetchRows`
and `queueSetFetch` (they cross into the warehouse), the entry, the hooks of the town side (supplytrip's
`GearPaid`, status' `PaidTowns`, trip's `GearTown`) and every gear-tagged spec registration.

Two functions of other present files that are gear's by what they read and sit here because the layer
order puts them below their callers:

- `keptWeapon` (`shadow.go`, multisell's file) reads only `upgrade` and `pieceScore`, and `beatsAsBy`
  calls it: it is `Gear.KeptWeapon`, which multisell calls down.
- `nextWeapon` (`arrows.go`) is `Gear.NextWeapon`, the shop's `Hooks.NextWeapon`.

`bagFills` and `jewelryCap` (`lootslots.go`) are here too: loot's `BeatsWorn` is "gear's `beats` and
not `bagFills`" (docs/new-brain.md section 5). Loot's own `spareJewelry` stays loot's problem; gear needs
it for the shop's junk test, so it is here as well (`spareJewelry`).

`armorGain` (the one with the set model, `setValuer`) is not ported: nothing calls it but `bestSet`'s
callers, which use `armorGainBy` directly. The errand lane adds it if `ruleGear` needs it.

## Choices

- **The slot.** The shop is below gear, so the slot cannot live here. `botclient/surface_gear.go` exports
  `GearSlot` (an alias of `gearSlot`), `Slot*`, `SlotCount`, `Part*`, `SlotOf` and `SetSlots`; `Worn` is
  indexed with them (`w[botclient.SlotBody]`), so no `Worn.At`. `shop/budget.go` drops its copy of the
  table and aliases the same names (its `TestSlotOf` holds the delegation). Also exported:
  `armorSet.Pieces/Skill/ShieldSkill` (the type stays unexported; the package reads a set into its own
  `armorSet` through them: `setOf`, `isSet` replaces `TravelMap.IsSet`, which takes the unexported
  `setPlan`), `ExpertiseLevels` and `KillAttack`.
- **The build key.** The model's key is `facts.BuildKey` built from `Self.ClassID`, `Self.Level`,
  `Persona.Role` and `Persona.ServitorLines`, as the present `presentValuer` builds `buildKey`; the build's
  kit (`Gear`, `Heals`, `Rotation`, `Melee`) comes from `Deps.Build`. The key needs no compile, so the model's
  cache check costs what it did.
- **The rates.** `withRates`, `rateCache` and `rateSources` are not ported: `botclient.Reported` (the combat
  lane's export) is the same function with its own cache, and `Gear` owns one.
- **`refused`.** The errand writes it, but the beats, the pools, the plan and its cache read it. It lives on
  `Gear` (`Refuse`, `Refused`), not in the errand's state, so the plan cache sees it.
- **The price hooks.** A hook that answers a snapshot (`Listings`, `ExchangeRefused`, `Warehouse`,
  `MemberInputs`) is compared by value in the plan cache; a hook asked per template would hide a change.
  `Listings`' prices are the whole listing cache (shots and materials too, the map the shots' `MarketPrices`
  reads): the plan reads a shot's price through `Shots.Backed` -> `Sourced`, and `TestPlanCache` has a row for a
  change in a non-gear price alone. `Warehouse` is not a hook of a feature above: the warehouse is a package
  below gear, so gear's entry fills it from the warehouse's status (or it becomes a `Deps` field).
  Off: `Listings` nil is no market (no priced listing, no store-only piece: `ShopPlan` is `Plan`; `PlanPieces` is `ShopGear`
  plus the dual and luxury lists' pieces, which are appended whatever the hooks say and dropped later as
  unpriced), `ExchangeOffer` nil is no exchange offer, `ViaExchange` nil is false, `Warehouse` nil
  is the zero status, which is unknown (no set piece stored, the second set held while one may be stored),
  `MemberInputs` and `OwnHold` nil are the persona's own keep hook and no member inputs (the clan sets both).
- **The shot side.** `shotIn`, `shotValues` and `carriedOnly` call `Shots.Backed`, `WeaponOf`, `Kinds`,
  `ShotsFor`, `Table`, `Sourced` and `CarriedOnly`. With the shots feature off every weapon is unbacked, so the
  weapon is valued uncharged and no factor applies: the score is the model's or the StatWeights' alone. The
  present `shotKindsOf()[0]` would index a nil slice with shots off; `shotIn` answers `NoShot` first.
- **Two `WearsNext`s.** Present `wearsNext` is `upgrade`; the shop's junk test is `upgrade` and not
  `spareJewelry` (the shop's `Hooks.WearsNext` comment says it). They are `WearsNext` (loot's hook, and what
  store and workshop read) and `WearsKept` (the shop's). `Wire` sets each where it belongs.
- **The PvP side** is `pvpSide`, made from `Pvp.MixVersion`, `MixRows`, `MixShares` and `PvPRows`; `classTier`
  is a copy of pvp's unexported one (nine lines, `datapack.ClassParent`). With `PvPPolicy.GearWeight` at 0, or
  the pvp package off (no mix to weigh), the side is nil and no PvP value is blended in.
- **The setSpot** is the spot `Spots.Farm()` reports held or beside (`farming()` is `held || beside`), else
  the last one farmed.
- **`planning`.** `Planning` and `LastPlan` are what multisell's `plannedExchange` and `gearExchange` read
  while the plan's inputs ask the keep set (a clan hold, a keep hook that calls back into gear). A hook that
  calls `Plan` while it runs would recurse; the guard is the same flag the present brain has, and
  `TestPlanningFlag` holds it.

## `Wire`

`Wire(shop, loot, shots)` sets the hooks gear owns in full: shop's `GearGoal`, `JumpGoal`, `Spend`,
`NextWeapon`, `WearsNext` (= `WearsKept`), `FallsBack` and `KeepsForSet`; loot's `BeatsWorn`, `WearsNext` and
`KeepsForSet`; shots' `FallsBack`. They are read at call time. The entry calls it with `peek` values after
building the gear with `valueOf`. Not set here: supplytrip's `GearPaid`, status' `PaidTowns`, trip's
`GearTown` (the town side, the `gear` lane), and shop's `ShadowNext`, `Valuable`, `PlannedDye`,
`ExchangeKeeps`, `MerchantGoal` (other features').

D71 row 17 (`shop | market | shopGoal`) is now `shop | gear`: `Wire` sets the shop's `ShopGoal` to
`Gear.ShopGoal`, so the market's wire must not set it.

## Hand-off to the `gear` lane

- The register of the wants (`Provider.Wants`) uses `Wants()` with an explicit `Layer` between the exchange
  and the dyes (shop.md, "The tier order").
- `setFetchRows` reads `rowSets`, `storedPieces`, `wearPool`, `bestSet`, `setValuer` and `fitsUnderSlow`
  (`view.WeightBand(load, max) < view.SlowBand`), all in this package.
- `ruleGear` reads `beatsBy`, `wearSet`, `upgrade`, `bowWaits` (`view.BowWaits`), `grade`, `WeaponRank` and the
  `refused` map through `Refuse`.
- The errand's `gearStamp` reads `setSpot()`.
- What the lanes after `gear` read down into this package, unexported here, so the `gear` lane (which owns
  these files next) exports it before `dyes-enchant` and `multisell` start: enchant ranks by `pieceScore`
  (`botclient/enchant.go`); dyes value draws by `valuer` (`dyes.go`, `dyeDraws`: the model for dyes);
  multisell weighs a shadow weapon by `beatsAs` (dropped here without a port: it is `beatsAsBy` with `setValuer`,
  for a gear item of its own, `shadow.go`), `pieceScore` and `shotValues`.

## Tests

Table-driven, the fixtures a datapack through `botclient.NewTravelMap` (no export of the present tests):
`TestBeats` (kind, score, refusal, `Equip`), `TestBeatsWithoutTheModel`, `TestWeaponGrade`, `TestBeatsWorn`,
`TestPlanBuysTheBetterPiece`, `TestPlanOff`, `TestNoMarket` (the price hook's off answer and a market),
`TestExchangePrice`, `TestPlanCache` (one row per input of the cache: inventory, skills, refusals, the policy,
the travel map, the level, the load, the clan, the listings, the exchange's refusals, the warehouse, the keep
hook, the member inputs, a caller writing the plan), `TestPlanningFlag`, `TestPlanBuysTheSet`,
`TestKeepsForSet`, `TestRowSets`, `TestSecondSetBuy`, `TestStoredPieces`, `TestSetsUnknown`, `TestSpotMobs`,
`TestValuerLasts`, `TestGradeAhead`, `TestPvPSide` (weight 0, pvp off, pvp on and the blend), `TestJump`,
`TestWorthBefore`, `TestWire` and `TestNilReceivers`; and, in `beats_cases_test.go` and `second_cases_test.go`, the ported
branches with the most cases: `TestWornPairs`, `TestJewelryBeats` (`BeatsWorn`, `WearsKept` against `WearsNext`),
`TestTwoHanded`, `TestTwoHandedShield`, `TestShotIn`, `TestShotValues` and `TestFallsBackWithShots` (a real `shots.Shots`,
a shadow weapon), `TestSetSpotPick`, `TestSetValuer`, `TestSpareSetPiece`, `TestJumpArmor` and `TestHealerRole`. The
spot a held visit leaves (`setSpot` reading `Spots.Farm()`) needs the spots rule to run, so those tests set `Gear.spot`,
what the held branch stores; the held branch itself is the spec's. The present white-box tests (`gear_*_test.go`) stay with
the present brain; the specs (`TestSpecGear...`) are registered by the entry's lane and play on both.

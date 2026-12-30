# The gear errand, the gear model, the sets and the plan (`internal/brain/gear`)

The second half of this file, "The errand lane", is the notes of the `gear` lane (the errand, the
any-town trip, the second set's fetch, the entry). The first half is the notes of the first gear
lane, which they follow.

Notes of the first gear lane (#1161, #1332, `gear-core`). The package is the port of the present
brain's `gear_model.go`, `gear_sets.go`, `gear_second.go`, `gear_plan_cache.go`, `pvp_gear.go`, the
slot, score, beats and plan parts of `gear.go` and the price functions of `market_listing.go`
(`piecePrice`, `pieceCost`, `pieceSpend`, `planPieces`, `shopPlan`, `shopGoal`). That lane had **no entry** (no `feature_gear.go`, no spec registration, so no tag became due): the errand,
the any-town trip, the second set's withdrawal and the registration are the `gear` lane's, in the second half
of this file, and they are files of this package, so they use what is here without an export. Rule names and attribution are unchanged (this lane has no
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

**Under a worn shadow weapon the carried shots do not rank the permanent weapons** (#1677, new brain
only). A permanent weapon weighs against the kept one (`beatsAsBy`), `keptWeapon` ranks the carried
ones and `freshPlan` orders the goal without the carried shots; a shadow weapon weighed for a rental
still counts them. A weapon no shot source has shots for is charged once the carried stock reaches
its trip target, which is higher for more shots a swing or a faster one: a stock between two targets
charged the weaker weapon alone, so the plan wanted it over the better one the bot kept, and the
better one again as the stock moved.
**Nor do they rank a weapon to buy of other shots than the wielded one's** (#1682, `ownShots`, new
brain only): with no weapon or one of another grade wielded, such a candidate is weighed uncharged
unless a source has its shots, so two of them rank by what they are, not by where the stock stands
between their targets. A carried weapon still counts its shots (the errand's switch at the target),
and so does one firing the wielded weapon's shots and a shadow weapon to rent.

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
- **Weapons and shields are valued uncalibrated (`armsValuer`, #1687), not as the present brain does.**
  `pieceScoreBy` takes `uncalibrated(presentValuer())` for the weapon slot and the shield: no calibration by
  the reported stats, no `buffRates`, norms of its own (below). With the calibrated model two bows' order follows
  the limit of the kill (HP or MP), a buff moves it, and the take-off guard does not hold against that: its
  stamp is freed by every shot spent. Armor stays calibrated (the present verdicts, the spot, `setSwapBand`).
- **The arms norms are not the wielded weapon's (`armsNorms`).** PvP is blended by the ratio of the value norm
  to the PvP norm (`delta`), so norms of the wielded arms put two weapons in one order with the first wielded
  and in the other with the second: a bot with `PvPPolicy.GearWeight` above 0 swapped them again. Both norms
  are the best over the weapons the bot has, worn or carried, with no shield, remade as they come and go. The
  value norm is the size of that value, also below 0 (unbuffed, no weapon's fight may pay off), so the PvE
  side stays a fraction beside the PvP one.
- **The rates.** `withRates`, `rateCache` and `rateSources` are not ported: `botclient.Reported` (the combat
  lane's export) is the same function with its own cache, and `Gear` owns one.
- **`refused`.** The errand writes it, but the beats, the pools, the plan and its cache read it. It lives on
  `Gear` (`Refuse`, `Refused`), not in the errand's state, so the plan cache sees it.
- **One computation asks each thing once** (#1613, `planmemo.go`). No event is applied while a plan is computed,
  so for the plan's own asks, for the length of one `freshPlan` (`planMemo`, made by `planGear`, dropped with it, nil outside) the set worn
  over an arrangement (`wearSet`, asked by every armor piece), the weapon a worn shadow weapon stands for
  (`keptWeapon`) and the shots' answers for a weapon template (`Shots.Backed`, `Fires`, `ShotsFor`) are kept, and
  the final sort scores each piece once, not at every comparison. The plan is the same, and so is the cache's key:
  this makes a computation cheaper, not rarer. A new read of the plan that depends on more than what it is keyed by
  does not belong in the memo.
  The memo is not shared with the keep hook (`hold` sets it aside while the hook runs). The hook comes back into
  gear through features that answer differently while they ask: the workshop's keep hook asks multisell's
  `Planned`, a Crystal C batch asks multisell's `KeepsFallback`, and under that no exchange is planned, so the
  batch's sword is not `NoWear` and the kept weapon is another one. `TestPlanUnderTheKeepHook`
  (`internal/brain/crafting`, the real gear, multisell and crafting) holds the plan to it.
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
`NextWeapon`, `WearsNext` (= `WearsKept`), `FallsBack` and `KeepsForSet`; loot's `BeatsWorn`, `WearsNext`,
`FallsBack` and `KeepsForSet`; shots' `FallsBack`. The store's and trade's entries hand `FallsBack` to their `Deps` themselves (#1685). The store's entry also hands `KeepsFallback`, and the workshop calls it on its `Deps.Gear` (#1699, below). They are read at call time. The entry calls it with `peek` values after
building the gear with `valueOf`. Not set here: supplytrip's `GearPaid`, status' `PaidTowns`, trip's
`GearTown` (the town side, the `gear` lane), and shop's `ShadowNext`, `Valuable`, `PlannedDye`,
`ExchangeKeeps`, `MerchantGoal` (other features').

D71 row 17 (`shop | market | shopGoal`) is now `shop | gear`: `Wire` sets the shop's `ShopGoal` to
`Gear.ShopGoal`, so the market's wire must not set it.

**The one weapon held** (#1699). `FallsBack` answers for every copy of a weapon that beats the wielded one once the
carried shots run out. The workshop asks `KeepsFallback` instead, true for one carried object: the best of those
weapons, ties to the lower object id, which under a worn shadow weapon is `KeptWeapon`. So its other copies are still
listed and crystallized. A warehouse row has no object id and is never it.

## Hand-off to the `gear` lane

Answered in "The errand lane", below: the register of the wants, `setFetchRows`, `ruleGear`, the stamp,
and the exports the lanes after `gear` read (`PieceScore`, `BeatsAs`, `ShotValues`, `ModelDyes`, `DyeGain`).

## Tests

Table-driven, the fixtures a datapack through `botclient.NewTravelMap` (no export of the present tests):
`TestBeats` (kind, score, refusal, `Equip`), `TestBeatsWithoutTheModel`, `TestWeaponGrade`, `TestBeatsWorn`,
`TestPlanBuysTheBetterPiece`, `TestPlanOff`, `TestPlanMemoReads`, `TestPlanWithMemo`, `TestPlanMemoDropped`,
`TestPlanRemembers`, `TestPlanMemoKept` (`planmemo_test.go`: random bots, with and without the memo), `TestNoMarket` (the price hook's off answer and a market),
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

# The errand lane (`gear`, #1161)

The `gear` lane adds four files of the package, `errand.go`, `town.go`, `fetch.go` and `exports.go`, the
entry `internal/brain/feature_gear.go` (place `gear`, feature `Gear`, tag `gear`) and the registration of
the specs the table now covers (`spec_brains_gear_test.go`). It is a port of `ruleGear`, `gearState`'s
errand fields, `gearStamp`, `tookOff`, `heldBack`, `warnLoop` and `sent` (`gear.go`), `gear_town.go` and
`setFetchRows` and `queueSetFetch` (`gear_second.go`); the rule's name, its row and its attribution are
unchanged, and the 30 specs it makes due pass unchanged on both brains (below).

## The errand

`Gear.Rule` is `ruleGear`; `Gear.Sent` is `gear.sent` (the hook `gearSent`, kind `ActUseItem`, arms the
wait on a UseItem that carries an object, as the present test does; no other new-brain sender marks a
UseItem with an object, so the hook claims nothing that is not the errand's); `Gear.Errand()` is the
kernel's errand: name `gear` (`errandCounted`, the status does not name it), a town errand, no visit, `Drop`
does nothing (the present `dropTownErrands` leaves it alone). `Active` is a UseItem in flight (`obj != 0`)
and not the wait after it, as the present `errandRunning` has it. The errand's state is `errandState` on
`Gear`; the `refused` map stays the model's (`Refuse`), since the plan cache reads it.

**Pacing.** One UseItem in flight (`gearTimeout`, 5 s) through the frame pacer; the server has no flood
gate on equipping (`client_ingame.go handleUseItem`: only the dice has one). A template is used at most
twice more than it is worn (the retry once, then the refusal).

**The take-off guard is ported exactly** (#1444, the owner's to decide): `gearStamp` has the class, the
level, the spot and the inventory hash, no skills; `tookOff`, `heldBack` and `warnLoop` are the present
bodies; `warnLoop` logs through `Deps.Log` (nil logs nothing). `TestTakeOffGuard` holds that a learned skill
does not free the guard, so a change of #1444 changes that test too.

**Exports for the readers of the wait.** `Until()` is the end of the last UseItem's wait (the party's
`townStep` and the enchant start read `now.Before(gear.until)`; it stays set after the wait, as the field
does) and `InFlight()` is the in-flight flag. `Refuse` is the errand's own write.

**Hooks of the features above gear.** `Hooks.KeptOverShadow` and `Hooks.ShadowToWear` (multisell's
`keptOverShadow` and `shadowToWear`, asked in that order after `overGrade`, off: the zero Item), `Hooks.MerchantGoal`
(the exchange's `merchantGoal`, off: the goal as it is) and `Hooks.MultisellTown` (`multisellTown`, off: none) are
fields the multisell lane sets; the rental and the exchange stay off here. `Hooks.Listings`, `ExchangeOffer`,
`ViaExchange`, `ExchangeRefused`, `OwnHold` and `MemberInputs` stay for the market, multisell and the clan.

**`HeldSwing`.** The world asks `SwingLength` (the errand's own gate and the PvP guards) for how the held
weapon swings, and the present brain sets that in its constructor (`World.heldSwing = b.heldSwing`). The new
brain's kernel does the same (#1463): `Brain.heldSwing` (`internal/brain/swing.go`, set in `newBrain`) reads the raw
worn weapon in the travel map's weapons, for every persona, so a hunter with no gear swings a dual's three quarters
of the attack time (`TestSpecHunterWaitsOutTheHeldSwing`, `TestSpecSwingLastsByHeldWeapon`, `TestHeldSwing` of the
brain package). Gear no longer sets it: `Gear.HeldSwing` is gone. The weapon table and `attackPeriod` of #1332
stay with it.

## The any-town trip

`GearTown` (the trip's `Hooks.GearTown`) and `GearPaid` (the supply trip's `Hooks.GearPaid`) are the two
halves of `gearTown`; `PaidTowns` (the status's `Hooks.PaidTowns`) is `paidTowns`. `goalTown`, `tripTown`,
`goalSellers` and `townSells` read what the trip owns through `Deps.Trip` (`TripStart`, `TownFare`,
`WayBack`), the merchants through `TravelMap.Shops`, `Spawns` and `NpcSells`, and the floor through
`Shop.Floor(needs.TierGear)`. With the trip off there is no town to start from: the goal town is the zero point
and the adena alone decides. The present `gearTown` falls back to `multisellTown` when no goal is paid: that is
`Hooks.MultisellTown`, off here. The towns list is read once (`Gear.towns`), as the present `b.towns`.

## The second set's fetch

`QueueSetFetch` is the warehouse's `Hooks.QueueSetFetch` (called from its rule while no request runs, after the
stash's, the project's and the chain's, the order the warehouse notes keep); `Arrival` (`gearArrival`, the handler
of `facts.TownArrived`) arms it and `Unlinked` (`gearUnlinked`, the handler of `facts.SetFetchUnlinked`) arms it
and queues it again at once for the next keeper. It reads the warehouse (`Running`, `Ahead(SourceSet)`,
`OpenDue`, `RetryAt`, `StartPrivate`), the shop (`Active`), the supply trip (`Preparing`) and the spots (`Farm`,
held or beside and arrived, a copy of the warehouse's `atSpot`). The warehouse's known/unknown is read from one
place, the status hook (`Hooks.Warehouse`, the entry sets `Warehouse.Private`), so the rows (`storedPieces`) and
the look decision cannot disagree. The plan cache clones the status's contents when it keeps them, so the slices the
warehouse writes in place cannot hide a change.

## The register of the wants

The entry registers the gear tier's wants with `needsList().Add` and `Layer: index("gear")`, not `needsAdd`
(which replaces the layer with the place's index and is the dyes'). Today's order inside the tier is exchange,
gear, dyes; the layer order gives gear < dyes < multisell, so **the multisell lane registers the exchange with a
smaller Layer than gear's** (`slices.Index(layerOrder, "gear") - 1`, the same call) and the dyes use `needsAdd`.
`TestGearNeeds` holds the three in that order with a stand-in exchange. The rows are plain wants of the gear tier
(`Whole`, `Ingredient` and `Rider` unset, as `add(tierGear, gearWants())` has them).

## What the later lanes read

`PieceScore(w, gi, it)` (enchant ranks by it), `BeatsAs(it, gi, w, carried)` (multisell's `shadowWears`: `beatsAsBy`
with the spot's model), `ShotValues` (multisell's shadow weighing) and `ModelDyes()` and `DyeGain(cur, henna)` (the
dyes' `dyeDraws` value a symbol by the model's dyes and the model's `delta` of the raw worn set with the shot the
weapon is charged with). They are nil-safe and held by `TestNilErrand`. `armorGain` with `setValuer` is not needed:
`ruleGear` only uses `beatsBy` and `upgrade`.

`Status.PaidTowns` is empty for a persona with no gear (the hook is not set): the organizer then seats a healer across
towns by no list.

## Specs

Registered (`spec_brains_gear_test.go`): the 21 tagged `gear` alone and `GearSetsBySpot` (gear, spots), the
`gear, combat` pair (`CastCoolHoldsTheBot`, `SwingLastsByHeldWeapon`), `ShopBowArrowsFirst` and
`ShopPicksTheMerchantOfTheFirstWants` (shop, gear), `GroundLootTakesBetterGear` (loot, gear), `EscapeTownGearTrip` and
`GearTownFare` (trip, supplytrip, gear) and `SupplyCauseOfFeature`. None is retagged or split. Not due, by the
tag the table lacks: `GearLedgerPublishes...` (demand), `GearShadowKeep` and the `Exchange*`/`Shadow*` specs
(multisell), `EnchantWaitsForTheGear` (enchant). One builder change, assertions untouched: `TestSpecGearLoopRecorded`
built the present brain with `botclient.LoggingBrain`; it builds through `newSpecLogged`, which on the new brain
sets the configuration's logger (as `newLogged` and the ground-pile specs do).

## Tests

`TestRule` (the gates, the order, the hooks of the rental), `TestRuleWaits` (the wait, the retry, the refusal),
`TestRuleAnswer`, `TestRulePair`, `TestRuleOverGrade`, `TestTakeOffGuard`, `TestErrand`,
`TestNilErrand`, `TestGearTown`, `TestPaidTowns`, `TestSetFetchRows`, `TestQueueSetFetch`, `TestQueueSetFetchHolds`
(package gear) and `TestGearEntry`, `TestGearNeeds` (package brain). The fares themselves are the trip's, held by
`TestSpecGearTownFare` and `TestSpecEscapeTownGearTrip` on the new brain.

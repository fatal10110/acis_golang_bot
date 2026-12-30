# The private sell store on the new brain (`internal/brain/store`)

Notes of the `store-core` lane (part of #1164 and #1092; closes #1488). `internal/brain/store` is the port of
`internal/botclient/store.go` and `store_iterate.go`: the row `store` (both tables, with its stop), the manage-list
handler, the threat and death handlers, the sent hook `storeSent`, the unsold memory (#945), the loot rows and prices,
the listing on the market board, and the errand `store`. `storemsg.go` is not ported: its ids are the buy store's and
the workshop's deal messages, which the market and the workshop read; the sell store learns that a list was refused
from the manage list coming back. The buy, products and manufacture stores and the released valuables are typed seams
(below), which `store-sessions-port` filled (`storesessions.md`).

## The entry

`feature_store.go`: the place `store`, `FeatureStore`, the tag `store`, an always part and a wire.

- **Always, for every set** (new-brain.md section 1, "the always-on part"): the play row `store` with its stop
  (`Store.Stop`: the registry claim and `StoreRegistry.Leave` of the market's registry), the store row
  of the store table (a store row cannot carry a stop) and the store's fact (`facts.Store`, which `decide` reads to
  choose the table; `Store.Active` is its only writer, in `setStep`). The always part builds the value with
  `valueOf`, so `wire` finds the same one.
- **Wired only when the persona names the store or the workshop** (`also: FeatureWorkshop`, #1531: the workshop's
  buy, products and manufacture stores are the store's whatever the set holds of the store, as on the present brain;
  only the loot sell store is the store switch's, in `Store.start`): the handlers `threat` (MoveToPawn of the bot), `storeClose` (the
  bot's own Die) and `storeManageList`, the sent hook `storeSent` (the four store frames), the errand `store`, the
  stand-up toggle (`Store.Wire`) and the hooks of the features around the store. `stoodAt` is the kernel's: the
  store keeps no record of its own (`Deps.StoodAt` is `Brain.stoodAt`, the same ChangeWaitType the present
  `store.stoodAt` is set on), so `walkLate.StoodAt` stays unset (new-brain.md:1415, `supplytrip|store` and
  `walk|store` are the kernel's).
- The `listing` arm of `PrivateStoreListSell` is the market's (`readListing`); it is not registered here.

### Declared differences (the store off in the persona, the row still on)

These hold for a set that names neither the store nor the workshop; with the workshop the whole of the wire runs (#1531).

The present brain runs `storeThreat`, `closeStore`, `storeManageList`, `storeSent` and the stand-up toggle for every
persona; a handler, a sent hook and a call cannot be supplied in an always part. With `FeatureStore` off the store
never opens (`start` tests `Persona.Has`), so only the paths that act on a store the server shows that the bot did
not open differ:

1. **The quit is told by the rule.** `Store.Rule` calls `Sent` itself for the `ActStoreQuit` it returns while the
   feature is not wired (`Store.Wire` not called): the step ends at once, so a called or attacked bot sends one quit
   per `StorePolicy.Retry`, not one per decision. Wired, the sent hook does it (the frame may be dropped by the
   pacer). Tested with both (`TestCalledQuitsAForeignStoreOncePerRetry`).
2. **No stand-up toggle**: the sit/stand toggle needs the kernel's walker wiring, which an always part may not call.
   A bot quit from a shown store stays seated; the follow and assist rules and the rest stand it up.
3. **No MoveToPawn threat, no Die close, no errand `store`**: a monster walking up to a store the server shows is
   noted only through the combat flags; a death does not close it (the server closes it); the errand fact does not
   count a shown store, so a party invitation is answered by the party's own checks (`Self.StoreType`).
4. **`Shop.KeepsItem` is false with the shop off**, as trade's is (trade.md choice 4), and the panel orders off leave
   `Orders` nil: `called` is then the party leader alone (the present `followed`/`assisted` without a panel order).
5. **The casting test is combat's `CastPending`** (time-bounded) for the present `!b.castAt.IsZero()`.

## Hooks (what the store reads from the features it does not hold), off answers

`Store.Hooks()` is nil on a nil `Store`; each nil field answers as the present brain with that feature off.

The six visits that hold an opening (`Deps.Visits`) are the present `tradeReady`'s `shop, trip, newbie, class, dyes,
train` and no other errand (gear, warehouse, enchant, supply, market and the rest do not hold the store, as before).
The kernel hands them in as `Brain.storeVisits`: the errands of those six packages in the kernel's list, by
`ErrandName`, each under way by its own `Active` (every one of those errands' `Active` is the package's own `Active`),
so a package that is off holds none. This is the read of new-brain.md section 5 (the store reads trip, newbie,
training, classchange and dyes; the shop is an import) by the list the packages already register, which a kernel test
can drive (`TestStoreVisits`: each of the six alone holds, six other errands do not); the packages' own
activation takes setups of their own that this entry's test cannot make.

A hook is set by the feature that owns its answer, but the layer order decides who can reach whom: valuables and
workshop are below the store (`... < valuables < workshop < project < store`, new-brain.md:75), so their wire runs
before the store's value exists and cannot `peek` it (a peek of a later place panics). The fields of the table below
are therefore set by the **store's own wire** (`wireStore`), from `peek` of the valuables and the workshop (the table
row of new-brain.md: store calls valuables and workshop), or the feature reads the store as a `Deps` func the kernel
builds; `store-sessions-port` chooses one per seam. The calls the other way are listed below.

| Seam | Fields | Off answer |
| --- | --- | --- |
| valuables | `Valuable`, `Released`, `ValuablesLeft`, `ValuableRows`, `ValuablesSold`, `Held` | no valuable, none released, 0 left, no rows, nothing told, never held (`ownTradeRequest || storeHeld`) |
| buy store, workshop, products | `Start`, `Packets`, `Idle`, `Deadline`, `Listed`, `Counted`, `Ended`, `Publish` | no decision; the sell store's packets; false; the policy's deadline; nothing |

`Store` exports what those lanes call: `Open(now, kind)` (the present `openStore`), `SetProducts`, `Products`, `Kind`,
`Sold`, `ProductsSold`, `Gain` (the inspect's `storeGain`), `Counting`, `ListedPrice(object)` (the present
`storeListed`, by object). The store's `kind` is the present `storeKind`; the buy and manufacture state
(`storeState.buy`, `.craft`, `.bought`, `.spent`, `.productMarkup`) lives with those stores, which hold it
themselves, and the packets by kind are `Hooks.Packets` (the present `storeKinds`).

### What those features call on the store (new-brain.md:1389-1390)

| Caller | Present name | Store export |
| --- | --- | --- |
| valuables | `Brain.called` | `Store.Called()` |
| valuables | `Brain.tradeReady` | `Store.TradeReady(now)` |
| valuables | `Brain.storePrice` | `Store.Markup(ref)` (the session's markup on a reference price; `Price(template)` is a template's listed price, `LootPrice` takes the unsold markup) |
| valuables | `Brain.storeListed` | `Store.ListedPrice(object)` |
| valuables, workshop | `storeState.active` | `Store.Active()` |
| workshop | `Brain.called` | `Store.Called()` |
| workshop | `storeState.kind`, `storeState.products` | `Store.Kind()`, `Store.Products()` |
| workshop | `Brain.pickSession` | `Store.Open(now, kind)` and `SetProducts` |

`Called` and `TradeReady` are exported for them (nil-safe, off: false), held by `TestExportedReadings`.

As filled by `store-sessions-port`: `storeListed` is answered by `Store.ListedKey(template, enchant)` (the valuables' key,
not the object), and `pickSession` by `Store.MayPick` and `Store.Pick(kind)`; `ListedPrice` and `SetProducts` stay
exported, with no caller outside tests.

### For `store-sessions-port` (the seams it filled, with the present name; done, see `storesessions.md`)

- Buy store: `storeBuy`, `buySession`, `buyListed`, `startBuy`, `buyManageList`, `buyInventory`, `buyNeeds`
  (`store_buy.go`), `countBought`, `buyListRows`, `buyMarketRows`: `Hooks.Start`, `Packets`, `Counted`, `Ended`,
  `Publish`, and the handlers `buyManageList` and `buyInventory`.
- Products store: `startProducts`, `productRows`, `productPrice`, `productWork`, `productMarkup`, `productItem`,
  `spareScroll`, `spareCrystals`, `askedShot`, `sellRowLimit`, `freeCrystals` (multisell's `Hooks.FreeCrystals`, set
  by it: the loot half of `store_sell.go` is empty, `storeRows` uses `StorePolicy.MaxRows`): `Start` with
  `SetProducts(true)`, `Packets` (title and list), `Deadline`.
- Manufacture store: `storeManufacture`, `manufactureSession`, `startManufacture`, `workshopRows`, `workshopIdle`,
  `workshopDeadline`, `workshopManageList` (reserved arm `workshopManageList`), `workshopOrder`:
  `Start`, `Packets`, `Idle`, `Deadline`, `Listed`, `Counted`, `Ended`, `Publish`.
- Released valuables: `valuableStoreRows`, `releasedValuable`, `storeListed`, `listedValuable`, `valuablesLeft`,
  `valuablesByScore`, `valuableFloor`, `valuablesSold`, `ownTradeRequest`, `storeHeld`: `Valuable`, `Released`,
  `ValuablesLeft`, `ValuableRows`, `ValuablesSold`, `Held`; `ListedPrice` for `storeListed`. `Valuable` is also trade's
  `Hooks.Valuable`, set by the valuables.
- Inspect: `inspect.Hooks.Workshop` is the workshop's (`workshopInspection` is false for a bot that plays none), so
  the store sets no inspect hook; the workshop reads `Kind`, `Products`, `Sold`, `ProductsSold`, `Gain`.
- Crafting's `Hooks.Workshop` (aged and bought marks) is the workshop's; `multisell.Hooks.FreeCrystals` the products'.

## The hooks it sets

Trade's six (`StoreActive`, `StorePrice`, `LootPrice`, `StoreLoot`, `EndSession`, `StoreStands`), `partyrooms` and
`party` `StoreOpen`, `enchant` `StoreActive`, all `Store.Active`/`Price`/`LootPrice`/`Loot`/`EndSession`/`Stands`;
each `Hooks()` is nil with its feature off, and the entry checks (`TestStoreEntry`). `LootPrice` with the store on is
the store's: the lowered markup of an unsold template, else the session's markup drawn once with the brain's rng.

## Choices

1. **#1488**: `expire` forgets the price of every template no longer carried, not only the unsold run's
   (`store_iterate.go` in the present brain, `unsold.go` here); `spec_store_price_test.go`
   (`TestSpecStoreForgetsASoldTemplatesPrice`, tag `store`) failed on main (the third session listed 630 for 700) and
   is registered on the new brain. The present `TestStoreExpire` case "a sold row is forgotten" asserted the stale
   price; it now wants none.
2. **`called`** reads `Orders.Followed/Assisted` and, with no panel orders, the party leader alone.
3. **The market's stop**: the registry's `Leave(id)` is a process registry call and stays in `Store.Stop`, which runs
   for every set as the present `leaveMarket` does; the market's own stop (`market.Stop`, #1498) forgets what the market
   published, so the store has no hook for the demand reset.
4. **The errand's `Active`** counts a store the server shows (`Self.StoreType != 0`) as the present `errandRunning`
   does, so prompts decline a party invitation in it (`TestSpecStateStore`); it is no town errand and holds no visit.
5. **Specs**: the twenty-three specs whose tags are all covered are registered in `spec_brains_store_test.go` and pass
   unchanged (no retag, no split), the two of the session's releases (`store, market, crafting`) among them, due once
   the market (#1498) merged beside the store: `StoreOpens`, `StoreRows`, `StoreTitle`, `StoreOpeningFails`,
   `StoreAnotherOwnersList`, `StoreClosedByTheServer`, `StoreHolds`, `StoreRelistsWhatTheServerKept`,
   `StoreRepricesUnsold`, `StoreWaitsForTheTownVisit`, `StoreSoldInPartKeepsItsPrice`,
   `StoreForgetsWhatIsNoLongerCarried`, `StoreForgetsASoldTemplatesPrice`, `StoreDeadline`, `StoreAttacked`,
   `StoreAttackedAfterItClosed`, `StoreLeavesOnACall`, `TradeStorePrice`, `ErrandPartyInvitationStore`,
   `ErrandStatusStore`, `StateStore`, `SessionReleasesAtEachEnd`, `SessionRunReleasesBeforeItReturns`. The workshop's (`StoreManufactureOpens`, `StoreManufactureIdle`, `StoreBuys`,
   `StoreSellsProducts`) are registered in `spec_brains_workshop_test.go` and `spec_brains_workshop_switch_test.go`, and so
   are the crafter's hand-over specs (`TestSpecHandoverCrafterClaims`, `...Trade`,
   `TestSpecHandoverClaimEndsTheStore` and the rest); the customer's side is in
   `spec_brains_market_test.go` and the scroll sale's in `spec_brains_project_test.go`.
6. **#1685**: the loot rows (and trade's `StoreLoot`, the same `Loot`) leave out the weapon the gear errand falls
   back to (`Deps.FallsBack`, gear's `FallsBack`: the one kept for a worn shadow weapon's expiry, or for the carried
   shots running out), as the shop's junk and the customer sale do. The present brain's `storeLoot` still lists it.
7. **#1699**: the workshop's products sell store (`productItem`) leaves out the one weapon gear holds to fall back to
   (`Deps.KeepsFallback`, gear's `KeepsFallback`), not every copy `FallsBack` answers for: with the carried shots
   running out that is every copy, and the workshop would sell none of that product. The present brain's lists it.

## Senders and their bounds

`ActStoreManage` (`RequestPrivateStoreManageSell`, once per opening, one opening per `StorePolicy.Retry` and after
`ReplyTimeout` 5 s of a failed one), `ActStoreTitle`, `ActStoreList` and `ActStoreQuit` (each one frame, once per step,
every step waiting for its answer or `ReplyTimeout`), and the stand-up toggle (one per toggle settle, the kernel's).
The server has no flood gate on these packets; the bot's frame pacer bounds them. No goroutine is started; the brain's
goroutine owns the value, and the registry and the board are owned by their own locks.

## Mutation checks

Each branch below was broken in turn (a one-line edit), a test failed, and the line was restored; the store package's
tests run in under a second. The spec-level one: with `Trade.StorePrice` unset, `TestSpecTradeStorePrice` still
passes (trade's own `LootPrice` hook gives the same price), so `TestStoreEntry` holds that hook; with the price
forgetting removed, `TestSpecStoreForgetsASoldTemplatesPrice` fails on the new brain.

| Branch | Test that fails |
| --- | --- |
| the fact follows every step | `TestFactTracksTheSteps` |
| the unwired quit is told by the rule; a foreign store is quit once per Retry | `TestCalledQuitsAForeignStoreOncePerRetry` |
| a party leader is no call for itself | `TestLeaderDoesNotCallItself` |
| the price of a template gone, the sold row's run, the third session, the lowered markup, only an open store | `TestExpire`, `TestHandedOff`, `TestLowerMarkup` |
| a summon and a customer are no threat; a flagged or karma player is | `TestThreat` |
| the opening's gates: dead, combat, PvP flag, cast asked for, a visit, trade pending, called, held, stand-up settle, room, travel map, registry | `TestStartGates`, `TestOpensOnlyWithRoom`, `TestHeldKeepsTheStoreClosed` |
| the opening's gates of the state: `Self.Moving`, `Self.Casting`, `Trade.Open()`, `Shop.KeepsItem` | `TestStartGatesOfTheState` |
| a manage frame the pacer dropped: `!s.claimed &&` before `HasRoom`, the release when no longer ready | `TestADroppedManageFrameKeepsItsPlace` |
| `attacked`: the `Attackers` loop | `TestAttackedByAnAttacker` |
| `leave`: `step == stand`, `step == open && StoreType == 0`; `called`: `Orders.Assisted`, `Orders.Followed` | `TestCalledAfterTheQuitForAnAttackStillStands`, `TestCalledAfterTheStoreClosed`, `TestCalledByAPanelOrder` |
| `standUp`: `s.stand != nil` (no toggle wired) | `TestStandUpWithNoToggle` |
| `end` resets `standing` | `TestAnAttackOnTheOpeningDoesNotStandALaterStore` |
| `Stop`: `Market.Leave` | `TestStopLeavesTheMarket` |
| the metrics: `MarketStoreSession` on a shown store, `MarketStoreSell` for each listed row that sold | `TestMetrics` |
| the budget, the adena room and `MaxRows` bound the rows | `TestRowsBudget`, `TestRowsCaps` |
| loot: quest, equipped, augmented, shop item, gear, valuable, the weapon fallen back to (#1685) | `TestRowsAreLoot`, `TestSpecStoreKeptFallback` |
| the title's 29 units | `TestTitleFits` |
| a refused list, another owner's list, the kept rows | `TestOpeningFails`, `TestManageListIgnored`, `TestSellCandidates` |
| the quit's stand-up, the wait for the shown store, the toggle | `TestAttackedQuitsAndStands`, `TestStandWaitsOutTheStoreTimeout` |
| the valuables' split of the sales, the products' sales | `TestValuableSeam`, `TestSales` |
| the bot's own death closes | `TestDiedClosesTheStore` |
| a shown store is an errand | `TestErrand`, `TestSpecStateStore` |
| the stop: the place back | `TestStop` |
| the other kinds' packets, deadline, start, idle | `TestProductsTitleAndList`, `TestOtherKindsSeam` |
| the listing's units left; the reopen wait clears out of town | `TestPublishes`, `TestAwayFromTownEnds` |
| the entry: trade's, partyrooms', party's, enchant's hooks, the errand, the stop, the sent hook | `TestStoreEntry` |
| the entry's Deps: shop, gear's three, orders, trade, cast, visits, metrics | `TestStoreDepsAreWired` |
| the six visits hold the opening, six other errands do not | `TestStoreVisits` |
| the threat handler takes only a creature walking up to the bot | `TestStoreThreatHandler` |
| a live hand-over claim keeps the opening closed, until its wait ends | `TestHandoverClaimHoldsTheOpening` |
| the valuables' markup on a reference price, off: 0 | `TestMarkupExport`, `TestNilReceivers` |

`Trade.HandoverHolds` in `Rule` (the idle step) is held by `TestHandoverClaimHoldsTheOpening`: a live claim on the board
(`PostHandover`, `ClaimHandover`, `Hand().Claim`) keeps an otherwise ready store closed within the hand-over's wait and
lets it open past it. `Deps.Trade` is held to be set by `TestStoreDepsAreWired`.

## Rewrite rate

Present `store.go` 1,008 + `store_iterate.go` 111 lines (the loot half; `store_sell.go`, `store_buy.go` and
`store_manufacture.go` stay for their lane); new `store` package about 1,290 lines (the hooks 92 of them),
`feature_store.go` 89, and about 1,500 of tests.

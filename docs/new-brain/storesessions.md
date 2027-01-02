# The store's sessions on the new brain (`internal/brain/store`, `feature_store_sessions.go`)

Notes of the `store-sessions-port` lane (part of #1164). It ports the workshop's buy, products and manufacture
stores and the released valuables' store rows from the present brain (`store_buy.go`, `store_manufacture.go`, the
products half of `store_sell.go`, `valuableStoreRows`) and fills every seam `store.md` left, so that no seam of the
store, the workshop or the valuables is left unset. Port, not redesign: the rules, the rows, the prices and the order of
the frames are the present brain's; what changed is where each piece lives and how it reaches the others.

## What is where

| File | Holds |
| --- | --- |
| `store/sessions.go` | `Sessions` (the work the store's `Hooks` call), `SessionReads` (what it reads of the other packages), `Start`, the shared opening gate, `Packets`, `Ended`, `Counted`, `Listed`, `Deadline`, `Publish` |
| `store/buy.go` | the buy store: `BuyWork`, `BuyNeeds`, `BuyListable`, the manage-list handler, the list rows (materials, then gear rows while Crystal D is short), the board rows, the bought count, `noteBought`, `BuyInventory` |
| `store/manufacture.go` | the workshop: `ManufactureWork`, the manage page, `WorkshopManageList`, `workshopRows` and their order, the fee, `WorkshopOrder`, `Idle` |
| `store/products.go` | the sell store of the products: `ProductWork`, `startProducts`, `productItem`, the scroll, crystal and kept-shot rules (`spareUnits`, `SessionReads.ShotBound`: the workshop's `ShotBound`, #1777), `FreeCrystals`, `productPrice`, `productRows`, `askedShot` |
| `store/valuablerows.go` | `ValuableRows`, `ValuablesSold` |
| `store/pick.go` | `MayPick`, `Pick`, the drop of a pick that cannot open, `Bought`, `Spent`, `Fees`, `Orders`, `ListedKey` |
| `workshop/export_store.go` | `Scroll`, `TownDeadline`: what the sessions read of the workshop |
| `feature_store_sessions.go` | `wireStoreSessions`, `storeSessionReads`: the one place every seam is set |

## Decisions

1. **One type, in the store's package.** `store.Sessions` is built by `NewSessions(store, SessionReads)` and its
   methods are the `Hooks` fields (method values). The sessions share the store's state (the kind, the step, the claim,
   the candidates, the listed rows), so they belong with it; a package of their own would need all of that exported.
2. **The reads are closures, not packages.** `SessionReads` is a struct of funcs the entry fills from the workshop,
   crafting, the market, multisell, the warehouse, the shop and the valuables. The store package imports none of them
   (they sit below it in the layer order and import the store's types the other way), and every test fills a read with a
   stub (`srig` in `sessions_harness_test.go`). A read that is nil answers as the feature off.
3. **The store's wire sets every seam.** The valuables and the workshop are below the store (`... < valuables <
   workshop < project < store`), so their own wires cannot `peek` it; `wireStore` calls `wireStoreSessions` at its end,
   with `peek` of the valuables and the workshop. A nil peek is a feature that is off: its hooks stay unset, which is
   the off answer (`TestStoreSessionsEntry` holds every combination).
4. **The seams, one choice each.**

   | Seam | Set to | Off |
   | --- | --- | --- |
   | `store.Hooks.Valuable`, `Released`, `ValuablesLeft` | the valuables' `Valuable`, `Released`, `Left` | no valuable, none released, 0 left |
   | `ValuableRows`, `ValuablesSold` | `Sessions.ValuableRows`, `ValuablesSold` (the rows, the budget told) | no rows, nothing told |
   | `Held` | `Valuables.HoldsStore` (own trade request awaiting its answer, or a pending round holding the store) | never held |
   | `Start`, `Packets`, `Idle`, `Deadline`, `Listed`, `Counted`, `Ended`, `Publish` | `Sessions`' methods | no decision, the sell store's packets, false, the deadline given, nothing |
   | `valuables.Hooks.StoreActive`, `StorePrice` | `Store.Active`, `Store.Markup` | false, the package's own draw |
   | `valuables.Hooks.StoreListed` | `Store.ListedKey(template, enchant)` | none |
   | `valuables.Hooks.TradeReady` | `Store.TradeReady` (D71 row 32, below) | the package's own checks |
   | `workshop.Hooks.Ready`, `Pick` | `Store.MayPick`, `Store.Pick` (the workshop's kind is the store's) | false, nothing |
   | `workshop.Hooks.BuyListable`, `BuyNeeds` | `Sessions.BuyListable`, `BuyNeeds` | false, none |
   | `Sessions().Register` | `Sell` with `ProductWork`, `Buy` with `BuyWork`, `Manufacture` with `ManufactureWork` | no kind: the selector is idle |
   | `workshop.Hooks.Figures` | `Fees`, `Orders`, `Spent`, `Bought` from the store's totals (in `feature_workshop.go`, with `Sales` and `Gain`) | 0 |
   | `multisell.Hooks.FreeCrystals` | `Sessions.FreeCrystals` | every carried unit free |
   | `crafting` marks and the products' stamp | `MarkBought` called from the buy store's gear rows, `StampProducts` at the products session's start | no mark, no stamp |

5. **The totals outlive the session.** The buy and manufacture counters (`bought`, `spent`, `fees`, `orders`) are the
   store's, as `sold` and `productsSold` are: `Ended` clears the session's rows, candidates and markup, never the life's
   totals. A buy store counts its rows once (`countBought` spends them); a workshop counts the adena past its opening
   when its session ends and the store was listed or open (`Counted`), and each order from the crafter's system message
   (`WorkshopOrder`).
6. **A pick that cannot open is dropped.** `startBuy`, `startManufacture` and `startProducts` share one gate: the reopen
   wait over, `tradeReady`, the kind's work predicate and no trade request of the bot's own awaiting its answer
   (`OwnTradeRequest`; not `StoreHeld`, which holds the loot store only). A bot that fails the gate, or finds no place,
   returns the pick: the loot sell store is the next kind and the claim goes back (`Store.drop`). The products start
   stamps the carried products first, even when it then fails, as the craft step does.
7. **The market board is a pointer the session refreshes.** `Packets` closures get no clock, so the sessions keep the
   brain's copy of the board (`refresh` at the products' start and at the workshop's manage list) and read it for the
   asked shot and the workshop's order. A read before any refresh sees an empty board.
8. **The workshop's `Figures` stay in `feature_workshop.go`.** The workshop's entry already owned the closure and the
   store's value is read after the wiring; only the four fields moved from 0 to the store's totals (#1523).

## D71 row 32: the valuables' trade readiness

The present brain has one `tradeReady`. The new brain has two copies of its checks: the store's (`Store.TradeReady`)
and the valuables' (`Valuables.TradeReady`). They agree except for the party leader: the store's `called()` also reads
the party leader when the panel orders are off (`store.md`, choice 2), the valuables' copy did not. The valuables'
errands would then start a round or a release in the minutes a party leader has called the bot away for the store.

The resolution has two parts. `valuables.Hooks.TradeReady`, a `func(now) bool`, is set by the store's wire to
`Store.TradeReady`: with the store on the valuables answer the store's own checks. `valuables.Deps.LeaderCalls`, set
with the panel orders off, makes the valuables' own `called()` read the party leader as the store's does (the leader
other than the bot, with `Followed` and `Assisted` unread): with the store off the valuables keep their own copy of the
checks, and it calls the bot away for the leader too. So the look, the round's steps and the errands' start are cut off
by the leader in both cases, as the present brain's single `called()` does (#1529; `TestValuablesTradeReadyIsTheStores`
covers both, `TestLeaderCutsTheLook` and `TestLeaderCutsTheRound` the cut-offs).

## The store off (#1531)

The present brain's `startStore` handles the three kinds before it tests `FeatureStore` (docs/composition.md FM4b,
"The switches", row `store`: the row runs whatever the set holds, "the workshop's stores too"), and its handlers, sent
hook and stand-up toggle run for every persona. The new brain's store entry has a second feature, `also:
FeatureWorkshop` (`featureEntry.also`, `features.go`): its place counts as wired and its `wire` runs, sessions and
all, for a set that names the store or the workshop. The switch then gates the loot sell store alone, through
`Store.start`'s `Persona.Has(FeatureStore)` test that mirrors `startStore`'s. A set with neither has no store wire, as
before. With the store off and the valuables on beside the workshop, the valuables' hooks on the store are set too
(the present brain's valuables read its store the same way; the store never opens a sell store of released rows then).
`TestStoreSessionsEntry` pins the three sets; `TestSpecStoreOffManufactureOpens`, `TestSpecStoreOffBuys` and
`TestSpecStoreOffSellsProducts` play each kind with the switch off on both brains and `TestSpecStoreOffNoLootStore`
holds the loot sell store shut (#1531).

## Pacing

The sessions send nothing themselves: every frame is the store rule's, one per decision through the frame pacer (the
server's frames per second) and under the store's own spacing (`StoreRegistry` places, the reopen wait `Retry`, the reply
timeouts of the manage list and the list). The buy store's frames are `RequestPrivateStoreManageBuy`,
`SetPrivateStoreMsgBuy`, `SetPrivateStoreListBuy` and the quit; the workshop's `RequestActionUse` (37 or 51),
`RequestRecipeShopMessageSet`, `RequestRecipeShopListSet` and the quit; the products' title and list of the sell store.
No frame is new. A list is cut to the server's row limit (`ExStorageMaxCount`, else the shipped one), to the adena past
the chain tier's floor (buy), to the workshop budget and the adena room under the largest int32 (products), so the server
never refuses one for its size.

## Specs

Twenty-three specs are registered on the new brain, unchanged (no retag, no split): the six `TestSpecStoreValuables*`
(`spec_brains_valuables_test.go`) and the seventeen workshop-session specs (`spec_brains_workshop_test.go`), which come
off `newBrainWaiting`; the map is empty and stays, with its guard. `HandoverClaimEndsTheStore`,
`HandoverCrafterClaims`, `HandoverCrafterRegisters`, `HandoverCrafterWaits`,
`PartyLootWorkshopClaimsCraftHandOver`, `StoreBoughtGear`, `StoreBuys`, `StoreBuysGear`, `StoreManufactureIdle`,
`StoreManufactureOpens`, `StoreProductAge`, `StoreSellsCrystals`, `StoreSellsProducts`, `StoreSessionForcedOnce`,
`StoreSessionOrder`, `StoreWorkshopRows`, `StoreWorkshopRowsHandover`.

## What changed outside the package

| Path | Why |
| --- | --- |
| `valuables/valuables.go`, `look.go` | `Hooks.TradeReady` (D71 row 32) |
| `valuables/hold.go` | `HoldsStore`: the store's `Held` is the one call of the two reads |
| `workshop/export_store.go` | `Scroll`, `TownDeadline` for the sessions |
| `feature_workshop.go` | the four `Figures` fields from the store's totals; the comment |
| `feature_store.go` | calls `wireStoreSessions` |
| `spec_brains_*_test.go` | the 23 registrations |

## Branch audit (mutation)

Each branch written, and each branch a registered spec of this lane reaches, was broken (one edit, a test must fail),
then restored: about 410 mutations in all, every one run with the tests of its package (the entry's with the brain
package's; the wiring of the warehouse's and the market's reads with the specs, `TestNewBrainSpecs[1-6]`). The ones
that survived are listed here, each with the reason it is no behavior:

| Mutation | Why it changes nothing |
| --- | --- |
| `BuyWork`: `n > 0` to `n >= 0` | `BuyNeeds` holds positive counts only |
| `BuyNeeds`: the exhausted plan is not skipped | the guard of `craftplan`'s `MaxWork` (200000 nodes), which no fixture reaches; it is the present brain's |
| `buyListRows`: a candidate no shortfall lacks is not filtered | its units come to 0 and the row is skipped by the row of no units |
| `buyListRows`: a full list does not return before the gear rows | the gear loop breaks at the limit at once |
| `workshopRows`: the rest names ids already added | `add` checks the id is still named |
| `ProductWork`: no `workshops()` or recipes check | `productItem` makes both checks per item |
| `productPrice`: no `ok` on the cheapest price | a template a spawned merchant sells has a cheapest price |
| `productRows`: a missing object, or one not carried, is not filtered | the zero item has no price: `productItem` refuses it |
| `productRows`: the asked shot moves from index 0 to 0 | an insert at the index it left |
| `ValuableRows`: the entry's `Carried() > 0`, the carried object, `left <= 0` | the ledger's own sync clears a released entry no longer carried; the zero item is no entry's template; a spent budget gives rows of no units |
| `Workshop.Scroll`: no check of the travel map's recipes | `workshops()` holds it |

The list of every mutation and its test is in the worklog of the lane.

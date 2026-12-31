# The demand hunts, the customer sale and the market's entry (`internal/brain/market`)

Notes of the `market-demand` lane (part of #1163, #1166 and #1092). It finishes the port of the market
(`docs/new-brain/market.md`, market-core) and gives it an entry: `internal/brain/feature_market.go`, the place
`market`, the feature `FeatureMarket`, the tags `market` and `demand` (the second is no package: three specs carry
it). It is a port, not a redesign: rule names, attribution, gaps, waits and the log lines of the present
`demandhunt.go`, `demandparty.go`, `customersale.go`, `market_trip.go` 311-478 and `ledger_sources.go` are kept, and
the known misbehavior of the demand party with them (#1172, #1177 and #1072 wait for the owner).

## What the lane adds

| File | Present code | Exports |
| --- | --- | --- |
| `market/demand.go` | `publishDemand`, `gradePieces`, `projectPieces`, `demandPieces`, `demandShots`, `recipeFor`, `sourcePieces`, `enchantNeeds` | `PublishDemand` |
| `market/demandhunt.go` | `demandTick`, `publishWants`, `wantPieces`, `demandWants`, `wantSources`, `demandCands`, `claimWantsAt`, `demandHolds`, `releaseWants`, `wantSaleOver`, `wantChecks`, `demandFound`, `demandTripped`, `noteScroll` | `DemandTick`, `DemandWants`, `DemandCands`, `ClaimWantsAt`, `DemandHolds`, `ReleaseWants`, `WantSaleOver`, `DemandFound`, `DemandTripped` |
| `market/demandparty.go` | `demandStatus`, `earnHour`, `orderKills`, `huntMoves`, `claimHuntSpot`, `refuseHunt`, `partyClaims`, `walkSpots` | `DemandStatus`, `HuntMoves`, `ClaimHuntSpot` |
| `market/customersale.go` | `saleScroll`, `demandRoute`, `saleItems`, `itemBuyers`, `postItemSale`, `buysItem`, `ruleItemBuy`, `claimItemSale`, `buyTown`, `demandKeepTick`, `demandKept` | `PostItemSale`, `BuysUnits`, `ItemBuy`, `BuyTown`, `BuyCalled` |
| `market/saleunclaimed.go` (new, #1671) | none: the new brain's alone | `ItemSaleUnclaimed` |
| `market/covers.go` | the trade's `handoverTarget` test (`boardWorkshop`, `workshopNeed`, `covered`) | `WorkshopCovers` |

Outside the lane's listed paths, each a new file so that #1496 (party-fares, which edits `feature_party.go`,
`feature_trade.go`, `trade/export_party.go` and `spots/export_party.go`) does not conflict: `spots/export_demand.go`
(`Spoils`, `CandsNear`, `CandsWhere`, `DeathBars`, `TakeHunt`: what the hunt reads of the spot's private state and
the one claim it writes), `trade/export_market.go` (`Claimed`, `ForgetClaim`, `SalePays`: the claim of a customer
sale), `internal/botclient/surface_market.go` (the ledger's index and hunting state, the scroll tally, a plain enchant
scroll by kind and grade) and two spec builders (below). `hunter_set_test.go` names the store as the feature the
brain lacks, as the market is no longer one.

## The entry

`feature_market.go` supplies the row `market` (play table, karma-skipped and stays-kept as the table has it), the
errand `market` (`errandCounted`, after `exchange` in `errandOrder`: a town errand the status does not name), the
handlers `market` (the store's list, the buy store's list, the four inventory kinds), `listing`
(`PrivateStoreListSell`), `order` (`RecipeShopSellList`, `RecipeShopItemInfo`, `SystemMessage`, the four inventory
kinds), `chainArrival` and `chainUnlinked`, the sent hooks `marketSent` (select, talk, the store's buy and sell, the
order, the info request) and `orderSent` (the order), and the calls before the first rule `listingsTick`,
`chainTick` and `demandTick`. It calls `Market.Wire`, which sets gear's `Listings`, shots' `MarketPrices`, multisell's
`MarketPrice`, the warehouse's `QueueChain`, inspect's `Market` and registers the provider `market` on the needs list
(the market's wants of #1166: the shot crafts' ore and the chain's base materials, and its keeps).

### Hooks it sets

| Package | Fields |
| --- | --- |
| status | `Demand` (the seven fields: `Spoils`, `Attacks`, `SignsEvents`, `EarnHour`, `OrderKills`, `Sells`, `Found`). The sevensigns entry does not set it; `SignsEvents` come from `SevenSigns.Farms`, a nil-safe read of the market's `Deps.Signs` |
| spots | `DemandWants`, `DemandCands`, `DemandHolds`, `HuntMoves`, `ClaimWantsAt`, `ReleaseWants`, `ClaimHuntSpot` (D71 row 21) |
| supplytrip | `DemandFound`, `BuyCalled`, `DemandTripped` |
| trip | `BuyTown` |
| trade | `ReadBoard`, `ChainStock`, `WorkshopCovers`, `WantSaleOver`, `ItemBuy`, `BuysUnits`, `PostItemSale` |
| shop | none of its own: `demandKept` is part of the market provider's `Keeps` (below) |
| warehouse, gear, multisell, shots, inspect | what `Wire` sets (market-core). The gear's `ShopGoal` is gear's. The warehouse's `SaleScroll` is set here too (`Market.SaleScroll`: `saleScroll` is the market's, in `customersale.go`; `warehouse.md` names the project, whose open scroll `saleScroll` reads through `Hooks.ProjectOpen`) |

The market row has a stop: `Market.Stop` leaves the board (`StoreRegistry.Leave`: listings, demand, wants, claims,
hand-overs, the next-grade, project and source pieces) and forgets what the market published (`pub`, the workshop's
`pubSent`), as the present store row's `leaveMarket` does. The present stop runs for every set because the store row is
always on; the new brain's runs for a set that names the market, the only feature that publishes demand here. The
store's own stop (its place, the board entry of its listings) comes with the store.

`gradePieces` has the persona switch `DemandWornGrade` (#1500, `wornGradePieces`): off, the present brain's grade above
the Expertise's; on, slot by slot the best grade the bot can wear (or the next, in `Gear.NextGrade`'s window) that has
a sourced piece above what it wears there, falling to the grade below where a slot has none (see
[demand-hunts.md](../demand-hunts.md), "Next-grade pieces"). The market's `Deps.Build` is the kernel's build fact
(`feature_market.go`): it was left unset, so the new brain asked for a weapon and never for an armor set.

Left unset, waiting for their feature (the market reads them, the answer is the off one): `Hooks.ProjectUnits`,
`HuntScrolls`, `HuntShortfall`, `WorkshopFinds` (the workshop's and the project's `projectPieces`, `huntScrolls`,
`huntShortfall` and `workshopFinds`), and the market's other project and workshop hooks of market-core. The trade's
project, workshop, store, clan and valuables hooks are those features'. A found scroll's sale is the project's (#1526, on main):
the trip's `Hooks.SaleTown` for a scroll and the trade's `Hooks.PostScrollSale` (the visit's scroll sale) are the project's
(D71 row 30); the customer sale of every other item works without it, and its trip town, `Hooks.SaleTown`, is the market's
(`Market.SaleTown`, the item half of the present `saleTown`: a bot with the market and no project, `hunter-market`, gets
its goal town; the project's hook, when it is in the set, replaces it with the scrolls' half added over the market's loop,
`Market.SaleTownWith`).

## Decisions

1. **`PublishDemand` is a method, not a hook.** Market-core left a nil `Hooks.PublishDemand` for this lane; the demand
   is the market's own, so the visit's plan calls `m.PublishDemand(now)` and the hook field is gone.
2. **`demandKept` is in the provider's `Keeps`, with a flag for `keepsOwn`.** The shop's `Keeps` reads the needs list,
   so adding `demandKept` to `Market.Keeps` keeps the item from the junk sale and every other sale round (but not from
   a buy store, which takes a kept item less what the visit's customer sales may still take, `storeJunk`,
   [market](market.md), "A buy store and the kept items", #1575, #1674). The present
   `saleItems` asks `keepsOwn` (keeps without `demandKept`), or the item kept for this very sale would never post;
   `keepsOwn` sets a market-private flag around `Shop.Keeps` that makes the provider skip `demandKept` (the brain's
   goroutine owns both). `TestDemandKept` pins it. The shop's `Keeps` reads every provider, where `keepsOwn` read the
   project, chain, sale scroll and crafting-aside keeps and the shop's own `uses`: the same set once those features are
   on the list.
   **The keep reads the hunt's price** (new brain, #1657). `demandKeepTick` keeps an item while `buyerPrice` is over
   the merchant's: the ledger's hunt worth, or the board's (`huntTotals`, what the hunt goes out for and the sale is
   posted at) of an item with a sale route that the bot does not demand itself. The keep takes the board-wide price,
   the post the buyers in its town, so the item lasts the way there. The load limit and `DemandSettings.Keep` are as
   they were: a price that goes away ends the keep, and one posted again starts it afresh. The half-speed stash needs
   no test of its own, it runs only while slowed, where nothing is `demandKept`. `TestDemandKeepPrice` pins it.
3. **`sourcePieces` and `enchantNeeds` are the market's** (D71 row 7 names gear, but gear has no ledger and the
   `publishDemand` that sends them is the market's): written from downward reads (`Shop.ArrowWants`,
   `Multisell.Planned`, `Shop.Floor`, the travel map's gear), no gear edit.
4. **The market imports the trade.** The trade is below the market in the layer order; `market.md` said the market
   imports no `trade`, which held while neither had an entry. The customer sale writes the hand-over (`Trade.Hand`) and
   claims through `Claimed` (a new file, `trade/export_market.go`).
5. **The hunt spot's claim is the market's, its bookkeeping the spots'.** `ClaimHuntSpot` keeps its own `huntAt` and
   refusal state (the spots' visit has none), reads the candidate scan, `SpotOpen`, `PackFits` and the deaths' bar
   through exports, claims in the registry and ends in `Spots.TakeHunt` (the path a trip was on ends, the spot held
   goes back with its want claims, the new one is held): the present order.
6. **`WorkshopCovers` is inert without the project**: the trade returns before asking it while its
   `ProjectRecipe` is nil (the project's entry sets it, #1526).
7. **Loads.** The customer sale's load test is `Gear.LoadFits` (true with the gear off, as the multisell's), where the
   present one reads the travel map's weights whatever the features.

## Specs

`internal/botclient/spec_brains_market_test.go` registers the 67 specs whose tags are all covered: the market's
(`spec_market_test.go`, `spec_market_board_test.go`, `spec_market_orders_test.go`, the demand hunt's six),
`TestSpecSignsFarms` (`sevensigns`, `market`), `TestSpecExchangeLuxuryBuysCrystalsFromAStore`,
`TestSpecFollowDropsTheMarketVisitWhenTheLeaderLeaves`, the seven `TestSpecHandoverSale*`,
`TestSpecOrderHandoverBeforeApply`, the eight market and workshop errand rows (`TestSpecErrand*Market`,
`*Workshop`), `TestSpecGearLedgerPublishes*` and `TestSpecStatusOrders` (tag `demand`). All pass unchanged on both
brains, with `Limits` installed on each.

Retags and splits (explained in the PR): `TestSpecMarketChainWithdrawThenOrder` is retagged `market, warehouse,
supplytrip, valuables` and `TestSpecMarketChainWithdrawNone` split into itself (the warehouse unknown) and
`TestSpecMarketChainWithdrawNoneCarried` (`valuables`), because their setup (`withdrawBot`) plays the session's look at
the private warehouse, which is the present rule `valuables`; no assertion changed. The four `TestSpecPartyLoot{BoardHandOverCancels,BoardHandOverTrade,BoardPostLapses,PostsTheKeptOre}`
(`party, trade, crafting, market, trip`) need the party's crafting-loot hooks of the trade (`PostCraft`,
`CraftHandStep`, ...), which the party-fares lane (#1496) sets: they are retagged `..., fares` as the trade lane did
the fare specs, and with #1496 on main (tag `fares`) they are registered here, passing unchanged on both brains. Two specs build with
`newSpecLogged` in place of `newSpecOf(... LoggingBrain ...)` (`TestSpecMarketDemandPartyRefused`,
`TestSpecOrderHandoverBeforeApply`): the builder only, so the new brain gets the log the present one does.

Still waiting, tags missing: `TestSpecMarketDemandWorkshopWants` (workshop), `TestSpecMarketChainWithdraw*`
(valuables), the `HandoverCrafter*`, `ScrollSale*`, `WorkshopRoster`, `WorkshopSaleCalls`,
`ProjectWithdraws`, `ShopKeepsForRecipes`, `SessionRunReleasesBeforeItReturns` and `TestSpecStatusLater` (workshop,
project, crafting, store, valuables).

## Pacing

The demand code sends nothing of its own. The hunt's claims and walks go through the spots' rule and the kernel's frame
pacer (the leader looks for its hunt spot once per `spotRetry`); the sale trip is the supply trip's (`supplyTripGap`);
the customer sale's trade is the trade's: one request per claim (15 s), one add and one confirm a side, a town visit's
sales bounded in number and time ([market](market.md), "A town visit's sales", #1667); the board's
writes (`SetDemand`, `SetWants`, claims, posts) are in-process, no wire. The publish is bounded by `demandGap` (a minute)
and the tick by `demandCheck` (5 s).

## Shared tables

The ledger's orders (`botclient.Ledger.Orders`, both brains and the organizer) find a monster's spots in an index of
the registry's spots by template (`spotsByNPC`, `ledger_orders.go`), built once a process and never written after
(#1733), instead of reading every spot for every hunted monster. A spot's event is read when the order is made.

## What is left

- #1163 (group 4, NB10): the workshop, project, store, crafting and valuables halves of the hand-over. The live
  scenarios of the market, the trade, the carry and the demand's customer and healer play on the new brain with
  `hunter-market` (the market-live lane, docs/e2e-live.md); the scroll sale's halves of the demand scenarios, and
  the project's, the store's and the workshop's (#1535 and #1537 are on main) play on the new brain with
  the scenarios' own personas.
- The project's hooks (the trip's scroll `SaleTown`, the trade's `PostScrollSale`, the market's `ProjectOpen` and
  `ProjectUnits`) are set by the project's entry (#1526); a set without the project has no scroll sale. The warehouse's
  `SaleScroll` is set here (the market's `saleScroll`).
- #1166: the cheapest-source step (NR2) needs its design doc; the market's wants are on the list.
- #1092: the rows of the market's errand are held by `TestSpecErrand*Market` and `*Workshop`; the owner questions
  stay open.
- #1172, #1177 (the demand party's margin churn and the leader leaving its hunt spot) and #1072 (the leader plans no
  trip to the hunt spot; `ClaimHuntSpot` lacks the pick's other checks) are ported as they behave.

## Rewrite rate

Present `demandhunt.go` 417 + `demandparty.go` 365 + `customersale.go` 303 + `market_trip.go` 311-478 + `ledger_sources.go`
about 110: about 1,360 lines; new `market` demand files about 1,470 (with the comments), `feature_market.go` 109,
`spots/export_demand.go` 59, `trade/export_market.go` 24 and about 230 of tests.

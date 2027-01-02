# The market on the new brain: visits, sales, orders and the chain

`internal/brain/market/` is the port of the present brain's market (#1163, first half): the visit at another
player's store or workshop (`market.go`), the listing cache (`market_listing.go`), the trip (`market_trip.go`
lines 1-310), the peek (`market_peek.go`), the sale (`market_sell.go`), the orders (`market_order.go`) and the
chain's withdrawal (`chain_withdraw.go`). It is a port, not a redesign: rule order, gaps, waits and give-ups are
the present ones. This lane has no entry: no `register(...)`, so no `market` tag in `brain.Tags()` and the
market-tagged specs stay unregistered. The demand lane (`publishDemand`, `demandhunt.go`, `demandparty.go`,
`customersale.go`, `feature_market.go`, the specs, `events.go`) wires the package and registers them.

## What the package owns

| Piece | Where | Exports |
| --- | --- | --- |
| the visit (select, talk, one request per window the server opened) | `visit.go`, `peek.go`, `sale.go` | `Rule`, `Sent`, `Event`, `Active`, `Visiting`, `End` |
| the listing cache and the board's copy | `listing.go`, `board.go` | `Listing`, `ListingsTick`, `Price`, `Prices`, `Listings`, `Board` |
| the workshop orders | `order.go` | `Order`, `OrderSent` |
| the customer chain and the seen workshops | `chain.go`, `withdraw.go` | `ChainTick`, `ChainRecipe`, `ChainKeeps`, `ChainLacks`, `Arrived`, `QueueChain`, `Unlinked`, `KnownWorkshops`, `BoardWorkshop`, `WorkshopNeed`, `ChainStock`, `StoredOf`, `StepShares` |
| the workshop's own buys | `workshop.go` | `WorkshopOre`, `WorkshopWants` |
| the shop's wants of the market | `wire.go` | `Wants`, `Keeps` |
| the errand | `errand.go` | `Errand` |

The market owns `workshopBuys` (the present `b.ws.buys`), `recipeBook`, `StoredOf` and `StepShares`; the project,
the workshop and the trade read them through the exports. The project's own state stays the project's, reached
through the hooks.

## Hooks (what the market reads from above), off answers

Each is set by the kernel when that feature is on; a nil one is the present brain with that feature off.

| Hook | Off answer |
| --- | --- |
| `ProjectOpen` | no project (0, 0) |
| `ProjectWorkshopOrder` | false |
| `ProjectKeepSet` | none |
| `ProjectLacks` | none |
| `ProjectShare` | 0 |
| `Unsaved` | the goal as it is |
| `ProjectMore` | false (the owner is left alone for the cooldown) |
| `EndProject` | nothing ended |
| `WorkshopGear` | none (a workshop plans no buy of its own) |

Everything below the market is a `Deps` field: shop, usemeter, pvp, gear, multisell, warehouse, supplytrip,
spots, errand's visitor and recorder, and with the demand lane shots, trade, trip and sevensigns. The package
imports no package above it; the trade is below it (layer order), so the demand lane imports it
(docs/new-brain/demand.md).

## Wire

```go
func (m *Market) Wire(g *gear.Gear, st *shots.Shots, ms *multisell.Multisell, w *warehouse.Warehouse,
	in *inspect.Inspect, list *needs.List, layer int)
```

Sets gear `Listings`, shots `MarketPrices`, multisell `MarketPrice`, warehouse `QueueChain`, inspect `Market`,
and registers the provider `market` (`Wants`: the shot crafts' ore at the workshop tier and the chain's base
materials at the chain tier; `Keeps`: the chain's materials) at `layer`. A nil package is that feature off. It
does not set the shop's `ShopGoal`: gear owns it (docs/new-brain/gear.md). The demand lane
(docs/new-brain/demand.md) sets the status' `Demand`, the spots' demand hooks, the supply trip's `DemandFound`,
`BuyCalled` and `DemandTripped`, the trip's `BuyTown` and the trade's market hooks, folds the shop's `demandKept`
into the provider's `Keeps`, and `PublishDemand` is a method the visit calls (the hook is gone). The needs list must put the crystal gear's wants
before `WorkshopOre` (#981).

## Pacing (docs/agents: a new sender states which limit bounds it)

The package builds `Action`s only; the kernel's one writer sends them.

| Sender | Bound |
| --- | --- |
| select and talk at a store or workshop | the kernel's frame pacer; at most 6 clicks a visit; the owner left alone for `MarketPolicy.Cooldown` (10 min) |
| `RequestPrivateStoreBuy` / `Sell` | one per window the server opened, a 5 s wait for the answer |
| `RequestRecipeShopMakeItem` | `CraftGap` plus 200-400 ms, 400 ms settle after the answer, at most `MaxOrders` (40) a visit |
| `RequestRecipeShopMakeInfo` | one per 10 s, within `MPWait` (3 min) |
| the peek | one per `PeekGap` (2 min) |
| the chain's warehouse request | the warehouse's own: opens a minute apart, one request per open |
| a customer sale's trade request | one a post, at most `itemVisitPosts` (4) posts a town visit, within `itemVisitWait` (20 min) of the first |

## Decisions

1. **The visit.** `errand.Visit` serves the legs only (`Visitor.WalkTo`, and the new `Visitor.CloseIn`); the
   market keeps its own `ReplyWait` (5 s) and click counter, and never calls `Visit.Sent`. A visit is active
   while its object is set.
2. **The errand is a town errand** (`Town()` true), as the present brain counts it since #1491 fixed #1465
   (`townErrandUp` through `errandRunning`, `townStep`, `dropTownErrands`). `Visits()` is the running visit while
   one runs, and its wait is the market's own: `visit.await` sets `waitUntil` and the errand visit's `Await` in one
   place, so a list, a deal or an order awaited is `Visit.InFlight` for the party. `Drop()` ends a visit under way
   with a cooldown of 0, as `dropTownErrands` does. The entry gives the name `market` the kind `errandCounted` in
   `errandOrder` (errand.md: it counts in the fact, the status does not name it, as the present `statusErrand`
   does not). `TestSpecErrandPartyCallMarket` (tags kernel, market, party) becomes due with the entry.
3. **Listings are stable.** `Listings()` and `Prices()` return maps rebuilt on every change, never mutated after
   return: gear's plan cache compares them by value.
4. **The board copy is read-only** and read through its accessors.
5. **Small exports outside the lane's listed paths:** `errand/market.go` (`Visitor.CloseIn`, `Visit.SetWhy`;
   a new file, as trade-handover owns `errand/player.go`) and `warehouse/queued.go` (`Warehouse.Queued`, which
   `Ahead` cannot answer for the chain's own source), and the `botclient/surface_market.go` constants.
6. **A fix over the present code:** `StepShares` copes with a nil inventory map.
7. **What did not change is not taken again (#1613).** A board's version moves about seven times a second on a live
   fleet, mostly for wants, demand and claims. `boardListings` keeps an owner's cached rows when the list shows the
   same ones, holds their prices anew as before (`holdPrices`, so a held price ends when it did) and rebuilds the
   market prices only when some owner's rows changed, came or went. The board's view also says at which version a
   sell store's listing last changed (`MarketView.SellVersion`): while that, the bot's object id and its price cap are
   those of the last intake and the cache has dropped no list since (`boardIntake`, forgotten in `endListing`), the
   intake reads no listing of the board and only holds anew the prices of the cached board lists. The demand tick works out the board's hunt totals
   once for a view's version and the bot's object id (`huntTotals`) and counts the bag once a pass (`bag`); what a
   bot hunts, finds and takes first is as before. The tick asks whether a customer sale may post an item (`sells`,
   the keep set among it) only of the carried, unequipped parts of the drive (`noteHeldParts`), not of the whole bag,
   and which scrolls are an intermediate's is worked out once from the travel map (`intermediates`).

## A sale its seller ends (#1658, new brain only)

A sale is a board hand-over with a sold item: the customer sale and the scroll sale. The present brain
leaves a dead sale's entry to its claim's end (10 min); in night 5 (build ba0b716) claimers held such
entries 40 of their 315 claim hours.

| End of a side | What it does |
| --- | --- |
| the seller's request ends without a trade (unanswered, refused, unsettled, no way to the claimer) | takes the sale off the board (`StoreRegistry.ReleaseHandover`) |
| the seller drops the sale (item gone, no buyer, refused) | the same; while the trade its request opened is open it drops nothing, the trade's end settles it |
| the seller dies, or stands outside every board town for 15 s | `HandoverTick`, a call before the first rule, drops it; not with a trade open |
| the seller leads a party, or is a member away from its leader, and nobody claimed the sale within its wait | rule `handover` releases it and gives up the turn ("A party leader's sale", "A member away from its leader") |
| the seller's run ends or its connection is lost | `StoreRegistry.Leave`, as before |
| a customer claimer waited `HandoverWait` (2 min) | releases the sale |
| a workshop claimer's `HandoverWait` passed and the holder is not in its sight | releases the sale |

The claimer reads the board at its next decision and goes on. The workshop's 2 minutes come from the hand-over
both sides know: the holder waits in town for a ready claimer and walks to it at once, so it is in sight long
before (claim to purchase in night 5: p50 30 s, p90 71 s), and past the wait the workshop may open a store,
which refuses the holder's request.

A release against an opening window: the server swaps only after both confirms, so a cancelled window moves
nothing. A claimer keeps a claim the board dropped while the window with its holder is open, and the trade's
end settles it. A seller cancels a window with the crafter it asked, within 20 s of its request (the server
keeps a request answerable 15 s from its receipt), when the hand-over ended in between. A done entry is never
released.

The stall behind the unsettled trades: a window opened with the sides out of the confirm's range (120, 3D)
had neither side confirm until the trade's timeout (1 min), as no rule walks during a trade. So a claimer
marks ready only while it stands still, and a seller asks only a claimer that stands within range: it follows
one that walks or stands farther off. A hand-over trade that times out logs `hand-over trade timed out` with
the rows, the confirms, the distance and who walks. All hand-overs share these two gates; the releases are
the sales' alone, so a project's and a crafting hand-over keep their entries.

## A town visit's sales (#1667, new brain only)

The present brain posts one customer sale of one unit a supply trip's arrival. The new brain posts
several, one after the other, a bot at most one post at a time (`market/salevisit.go`).

| Rule | Value |
| --- | --- |
| number | at most `itemVisitPosts`, 4 posts a visit, one trade each, of a count of units ([demand hunts](../demand-hunts.md), "The count of a sale", #1595) |
| time | all posts wait within `itemVisitWait` (`SaleRosterTTL`, 20 min) of the first: the longest the one post of the present brain waits. A later post waits what is left, and none is made with less than `HandoverPostTTL` (5 min) left. A claim made late runs its own claim window past it, as before |
| order | the found-only materials last, then the most over the merchant's price first |
| the first post | any buyer. One that names a workshop waits the whole window; one that names only customers waits `itemCustomerWait` (10 min) at most, `HandoverPostTTL` while a workshop's want waits behind it, and `unclaimedWait` (1 min) for a piece that keeps going unclaimed ("A sale only customers are named in") |
| a later post | only an item a workshop of the town wants, the same item again while one still does |
| the next post | once the one before sold, expired, was released by its claimer, or ended unclaimed with no buyer it names offering its price any more (`ItemSaleStands`: a workshop's want filled), in the same decision |
| the visit's sales end | a trade request ended without a trade, the bot died or left the town, a party leader's wait was over ("A party leader's sale") or a member's ("A member away from its leader"), or a decision found nothing to post |

The trade's end comes before the `InventoryUpdate` that takes the sold units out of the bag, so the
market counts them gone by itself (`ItemSaleOver`). A visit that posted a project's, a
crafting or a scroll hand-over posts no item sale, as before.

### A party leader's sale (#1722)

A leader that stands in town on a sale picks no spot, and the planner breaks its party on `no spot` after 15 min.
So a bot whose slot is lead (the kind alone: a party still forming has no window) waits `leaderSaleWait`
(`HandoverPostTTL`, 5 min) at most, one clock for all the posts of the town visit, from the first decision that
finds a sale standing under the lead (posted by the leader, or standing when the lead order came). Past it a sale
nobody claimed is taken off the board (`recipe hand-over over`, `why="party lead"`) and no further one is posted;
the units stay in the bag for a later visit. A claimed one is traded as any. A supply trip's arrival and the
lead's end clear the clock. The customer sale and the scroll sale end so; a project's and a crafting hand-over
are no sales and do not. A withdrawn post is not counted as one only customers left unclaimed.

A night 7 replay (build db26cd5, an upper bound, the units stay in the bag): 654 of the 2,956 units leaders
sold were claimed after this wait (22 %; night 6: 352 of 1,394, 25 %). Of its 1,192 `no spot` breaks, 377 had a
leader's sale standing for half of the 15 min before; each of those sales would have been off the board 2 min
before the break.

### A member away from its leader (#1720)

A join member whose bot leader moved on holds under rule `handover`, above `follow` and `travel`, for as long as
its post waits, up to `itemVisitWait` (20 min), while the planner drops a member farther than the party range
(1,500) from its leader for `BehindFor` (10 min). So a join member of a bot party that stands farther than that
from its leader (in sight, else its last `PartyMemberPosition`; none known: no) waits `memberSaleWait` (2 min) at
most, one clock for the town visit's posts as the leader's. Past it a sale nobody claimed is taken off the board
(`why="leader away"`), no further one is posted, and the rules below run: the member follows, or takes its
gatekeeper trip. A claimed one is traded as any. A supply trip's arrival and the member being with its leader
again clear the clock. A member of a player's party is not bounded.

Night 8 (build 92e72e4, 1,000 bots, 10.5 h): of 693 members dropped as behind, 81 were held by rule `handover`
at the drop (31 in `no healer` breaks, 50 in `no bot member` ones), 67 of them on one post for 8 min or more;
155 had a sale standing for 2 min or more of their last 10. The cost, an upper bound as the leader's distance is
not logged: of the 3,614 sales members posted and sold, 941 (26 %) sold after 2 min; the units stay in the bag
for a later visit. The drops it avoids are not measured until a home run.

### What a sale leaves out

The present brain keeps by template only (`keepsOwn`). The new brain also leaves out, per carried
item, what gear keeps (`gearKeeps`, `market/customersale.go`), the keeps of the junk sale
(`Shop.Junk`): a piece the errand wears next (`WearsKept`), the weapon it falls back to
(`FallsBack`, as the permanent one kept for a worn shadow weapon's expiry) and a piece of the set
it buys towards (`KeepsForSet`). A hand-over gives any copy of the template, so one kept copy
leaves the whole template out. In night 5 (build ba0b716) a support wearing a shadow staff posted
the mace it had bought two minutes earlier (#1677).

A customer that carries the units of a demand piece says so on it (`DemandPiece.stocked`, set by
`demandPieces`): one unit of a piece, one craft's batch of a shot. `itemOffers` names no such
customer, which would claim nothing (`BuysUnits`); the ledger and the hunt totals read the piece as
before. The board's copy is up to `demandGap` old, so `BuysUnits` still asks for itself.

A workshop claims the customer sale at the highest price first (`itemSalesByPrice`), the oldest of
a price first; every other post keeps its place in the board's order. So a cheap material's post
holds back no crafted one's.

A workshop that bought units counts them against its want at once (`ItemBought`): its claim of a
post reads the want it last sent, a minute old at most, and one seller posting again would else
sell it several units of a want of one. The want stays on the board until the workshop publishes
again 5 to 10 s later, once its bag shows the unit, so the seller's next post finds it. While the
shortfall lasts that post is then claimed; once it is filled the want goes, the post ends and the
seller goes on to the next offer.

Why the first post's wait is cut: in night 5 (build ba0b716) 1,256 of the 3,450 expired posts were
of three pieces at 1.0 to 1.5 million adena that only customers buy (7890: 926 expired, 48 sold).
The most over the merchant first puts them ahead of every material. A customer that claims does so
early, a workshop later: of the claims of a post that sold, within 5 min were 74 % of the
customers' and 53 % of the workshops', so a workshop's post keeps the whole window.

The workshops' side, from the same night: 30 workshops made 2,179 purchases; at 39 s a trade that
is 24 of their 315 bot-hours. With at most 4 posts for the one of before, the ceiling is four times
the purchases, 94 hours, if every sale were followed by three more that all sold. A workshop still
holds one claim at a time and pays only past its adena floor, and a later post finds its seller
beside the workshop already (the walk is most of a trade's time; not measured).

A post costs a workshop more than its trade. A posted sale that names a hunting workshop cuts its
hunting spell and sends it to town (`saleCalls`): 331 cuts in night 5, 30 workshops in 10.5 h, the
home run's baseline. A claim also ends the workshop's store session (`HandoverStoreRule`).

## A sale only customers are named in (#1671, new brain only)

A post names every buyer at the highest price on the board, wherever that bot is: nothing says it
can come. A workshop is called to town by such a post (`saleCalls`); a customer claims in the post's
town, or takes a supply trip there from its spot (`buyTown`), at most one in 10 min.

The night run of 2026-12-28 (build ba0b716): 1,256 posts of 7890, 278 and 279, pieces only customers
buy, expired with their seller held 20 min each. 6 of them had ever been claimed, so a refused claim
or a failed trade is not why. From 01:05 to 07:05 some 570 posts of 7890 named one buyer, all but 3
of the hours' posts, and none was claimed. Why a named customer stays away is not in that log: the
post's line counted its buyers only, and nothing logs a published demand, a customer's trip or its
adena. The line now names up to 8 buyers (`named`).

| Rule | Value |
| --- | --- |
| the wait | `itemCustomerWait`, 10 min: 90 % of the customers' 131 claims came within it |
| a piece that keeps going unclaimed | after `unclaimedPosts` (3) posts of it expired unclaimed, the next waits `unclaimedWait`, 1 min. A seller's post of one of the three pieces sold 35 times in 334 with no expired one before it, 20 in 235 after one, 10 in 190 after two and 6 in 611 after three or more, 5 of those 6 within 30 s |
| the count starts afresh | a buyer none of those posts named, a sale of the piece, `unclaimedForget` (2 h) after the last of the first 3, a stop of the run |
| what is not counted | a post that named a workshop; one claimed, ended with no buyer, or taken off the board by the seller (it died or left the town) |
| the customer's call | a post with less than `itemCallLead` (2 min) left calls nobody to another town; the oldest with more does. A claim in the post's own town is as before |

The trade tells the market of an expiry (`ItemSaleUnclaimed`). The present brain waits the whole
window, as before.

## A workshop past its load (#1719, new brain only)

A workshop claims no unit that would take it to the half-speed band (`BuysUnits`, `Gear.LoadFits`),
but its wants stayed on the board, so a seller named it and waited out the post: up to 20 min for a
claim that could not come. In each of the night runs of 2026-12-29 and 2026-12-30 one workshop of
30 bought nothing while posts named it alone (213 posts, 52 h; 440 posts, 119 h), and both logged
drops too heavy to pick up.

| Rule | Value |
| --- | --- |
| the mark | a want whose item not one unit of fits the load says so (`WantPiece.Full`); the want and its units stay on the board |
| who reads it | the customer sale's offers only (`itemOffers`): no post names the workshop for the item, a standing post with no other buyer ends ("no buyer") and the visit's next one follows |
| who does not | the hunt totals and want claims, the loot, the keep for a buyer, the deposit (`WantedForSale`), the scroll sales, a claim (`BuysUnits` reads the load itself) |
| named again | at the workshop's next publish after its load has room: once per `demandGap` (1 min), `demandCheck` (5 s) after a purchase |
| the log | "demand: wants past the load" when the first want is marked (`full`, `wants`), and again with `full=0` when the last one is not |

No packet is sent: the board is in the process's memory. The present brain marks no want and reads no
mark.

**The estimate, units sold.** Posts that name a workshop, replayed over both nights' logs. A buyer
counts as past its load from a "party loot: a crafting drop too heavy" line until its next "demand:
item bought". A post is not made when every buyer it names is, and a standing one ends when the last
of them becomes so.

| | posts open | open time the mark ends | units of the posts it would not have made |
| --- | --- | --- | --- |
| night of 2026-12-29 | 1,095 h | 222 h of unsold posts | 28 of 7,596 (0.4 %) |
| night of 2026-12-30 | 882 h | 219 h of unsold posts | 67 of 11,350 (0.6 %) |

The logs carry no load, so this is a proxy: the line is written only for party loot, also when the
loot has no room for the drop for another reason, and a workshop that unloaded since counts as full
until it buys again (the mark would not). A unit counted as lost stays in the seller's bag for a
later post, and a post that leaves a full workshop out may name a buyer at a lower price; the replay
can show neither.

**What it was not.** A shorter wait for a buyer that missed posts before, as for customers above:
it cost units. Over 2026-12-30, every named buyer having missed 6 posts in a row (memory shared by
all sellers) and the wait then cut to 60 s ends 313 h, and the posts claimed after the cut carried
162 units (1.4 %). A memory of the seller's own lost 5 units and ended 21 h.

## A buy store and the kept items (#1674, new brain only)

`demandKept` holds an item a buyer posts more for than a merchant pays from the merchant and every
other sale round. A buy store is not one of them (`storeJunk`, `market/material.go`): it takes a
kept stack, over the merchant's price and also under the price the item is kept for, less the units
a customer sale of this town visit may still take (`visitHolds`, `market/salevisit.go`):

| State | Held from the buy store |
| --- | --- |
| a supply trip under way | every kept item: the visit is still to plan |
| a sale posted and standing | the units it offers |
| the visit's first post still to make, in a board town | the units of the first of `saleOffers`, and for each of the 3 posts after it those of an item a workshop of the town wants |
| between posts | the same for the posts left, while the next one can still be made (same town, `HandoverPostTTL` left) |
| no visit, or its sales are over | none |

A found-only material is never held (#1575). One sale takes at most the units left free, over all
the store's rows.

Why: a customer sale moves one unit a trade (a count since #1595) at the reference price, a buy
store the stack at once at 60 to 80 % of it, the merchant at 50 %. In night 5 (build ba0b716, 2026-12-28) 93 % of the 24,386
(bot, item) pairs ever kept saw no customer sale posted, and 39 % of the 5,922 posts sold, one unit
each. For a unit that is posted the sale is worth holding (0.39 of a sale at the whole price and the
rest at the merchant's make about 0.70 of the reference); for one that is not, the store's price now
beats the wait. That night predates #1668 and #1675, and no log counts the sales to buy stores.

## Specs the demand lane must register with its entry

`spec_market_test.go` (16), `spec_market_board_test.go` (8), `spec_market_orders_test.go` (10),
`spec_market_withdraw_test.go` (3), `TestSpecSignsFarms` (`sevensigns`, `market`), `spec_market_demand_test.go`,
and the `market` tags in `spec_handover`, `spec_project`, `spec_workshop` and `spec_party_loot`. The handlers it
names are the ones the kernel already reserves: `inventoryArm` (`market`, `order`), `PrivateStoreListSell`
(`market`, `listing`), `PrivateStoreListBuy`, `RecipeShopSellList` and `RecipeShopItemInfo` (`order`),
`SystemMessage` (`order`), `chainArrival` on `facts.TownArrived`, `chainUnlinked` on `facts.ChainUnlinked`, the
sent hooks `marketSent` and `orderSent`, and the calls before the first rule `listingsTick`, `chainTick` and
`demandTick`.

## Tests

Package tests only, no entry and so no e2e: `visit_test.go`, `sale_test.go`, `listing_test.go`, `gear_test.go`
(over the real gear), `order_test.go`, `chain_test.go` (over the real warehouse), `workshop_test.go`,
`wire_test.go`, `nil_test.go` (every exported method on a nil `Market`; a `Market` built with `New(Deps{})`
is off) and `internal/botclient/surface_market_test.go`.

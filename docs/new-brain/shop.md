# The shop: wants, budget and keeps (`internal/brain/shop`)

Notes of the first shop lane (#1160, part of #1166 and #1332). The package is the port of
`budget.go`, `reagents.go`, `arrows.go` and the keep block of `shop.go` (`junk`, `keeps`, `uses`,
`keepsItem`, `sellRows`, `markUnsellable`, the book state). The first lane left it with **no entry**
(an entry's tag makes the shop's specs due); the visit lane (below) added the entry, the rule, the
visit's state and the packets. The package starts no goroutine and sends no frame of its own: what
`Rule` returns goes through the kernel's send, bound by the frame pacer.

## What the package answers

| For | Exports |
| --- | --- |
| the budget | `Reserve`, `Floor(tier)`, `Wants(comfort)`, `DueWants`, `ShopWants`, `ListWanted`, `BuyRows(BuyList)`, `Piece` |
| the keeps | `Keeps`, `KeepsItem` (loot's `Hooks.Keeps`), `Uses`, `Junk`, `SellRows`, `MarkUnsellable` |
| the books | `WantBook` (training), `BooksArrived` (the visit; the trainer's `doneLevel`/`again` stay with the caller) |
| supplytrip, training | `ReagentShort` (the supply trip's cause), `Floor`, `Junk` (the shed), `ReagentWants` (town prep), `ArrowWants`, `CubicWants` (market, crystal D) |
| the lower packages' hooks | `Wire(loot, deathpenalty, shots)` and `NextWeapon` |

Every exported method is nil-safe and has a test that calls it on nil (`nil_test.go`).

## The tier order

`Wants` keeps the present order exactly where the shop owns it. The supplies tier is the shop's
own rows, built by direct down calls in the present order: `Deathpenalty.Wants` (Scrolls:
Recovery), the books (by id), the Restock rows (class `Fits`, a shot only when `Shots.Usable`),
`Shots.Wants`, `Meter.Wants` (potion, Scrolls of Escape, cures), `ArrowWants`, `ReagentWants`,
the Extra supplies. The list's supplies rows (the party's raise-scroll riders) follow them; the
workshop, project, gear and chain tiers are the list's alone, sorted by tier then layer; the
comfort tier is the shop's own rows (`comfortWants`, `Buffs.PotionRow`) and then the list's
comfort rows, only when asked and `ShopPolicy.Comfort` is on (the present brain has no list comfort row; the persona switch is the shop's, so it gates the list's rows too). Going through the list for the supplies tier would give usemeter,
shots, deathpenalty (layer order) instead of today's deathpenalty, shots, usemeter.

Two orders the list gets wrong once its providers land; the lanes that port them choose their layer
or register with `needsList().Add` and an explicit `Layer` (the list's own note):

- workshop tier: `crystalGearWants` (crafting) must come before `workshopOre` (market), #981;
  the layer order gives the reverse;
- gear tier: today's order is the exchange, then gear, then the dyes.

## The hooks (what the features above give)

Each is a field of `Hooks` with an off answer; the feature that owns it sets it from its own wire
(`(*Shop).Hooks()` is nil on a nil receiver).

| Hook | Set by | Off answer |
| --- | --- | --- |
| `MemberFees`, `ValuableFees` | clan, valuables | 0 |
| `GearGoal`, `JumpGoal`, `Spend` | gear | no goal, no saving, no set pieces |
| `Unsaved` | project | the goal as it is |
| `NextWeapon`, `ShadowNext` | gear, multisell | a zero Item: no next bow |
| `WearsNext`, `FallsBack`, `KeepsForSet`, `Valuable` | gear, valuables | false: nothing but the shop's own keeps |
| `PlannedDye`, `ExchangeKeeps` | dyes, multisell | false |

`WearsNext` is gear's `wearsNext` (`upgrade` and not a spare jewelry piece, the junk test), the
same function it gives loot's hook of the same name.

What the list carries: wants of every feature above (`Provider.Wants`: gear, dyes, exchange,
project, chain, workshop, crafting, the party's raise scrolls) and the keeps of the project, the
chain, the sale scrolls, the aside crafting items and the customer sale (`Provider.Keeps`, read by
`Keeps`). `Uses` does **not** read the list: the present `uses` excludes the project's, the chain's
and the sale's keeps (`project.go` reads it to ask "kept for something else"), so the keeps that are
the shop's "use" are hooks (`PlannedDye`, `ExchangeKeeps`), or the shop's own facts: the resurrection scrolls (`view.RaiseScroll`, a table, as the present `inKeepSet` reads one: kept in a party or not, so no party hook) and the enchant scrolls of a worn grade (`keepsScroll` over `botclient.EnchantScroll` and the worn items' `GearItem.Grade`: the present `keepsScroll` reads no feature either, so a persona without enchant keeps them too).
`keepsOwn` (keeps but the customer sale's `demandKept`) is not here: the list cannot tell one
provider's keep from another's, so the market lane that reads it either registers `demandKept` in a
list of its own or gets a second keep function on the provider.

## The wiring the visit lane's entry makes

`Wire(loot, deathpenalty, shots)` sets `loot.Hooks.Keeps = KeepsItem`, `deathpenalty.Hooks.Floor =
Floor(supplies)` and `shots.Hooks.NextWeapon = NextWeapon`. The entry's `wire` calls it with
`peek[...]` values (a nil package is that feature off) after building the shop with
`valueOf(b, "shop", ...)`; the hooks read the shop's fields at call time, so a hook the gear lane
sets later is seen. The visit lane also sets `inspect.Hooks.Shop` (a visit under way) and adds the
errand.

## State

The shop value owns `books`, `held` and `unsellable` (the present `shopVisit` fields the keeps
read). The visit writes through `WantBook`, `BooksArrived` and `MarkUnsellable`; the visit's own
state (`v`, `step`, `sale`, `armed`, `nextAt`, `shunned`, `rounds`) is the visit lane's, and
`armedBow`, `listWanted`'s caller, `ruleShop` and `startShop` are not here. `listWanted` is
(`ListWanted`), as it only reads the wants.

`Junk` reads the arrows of the bow worn next and the use meter's supplies once a pass over the
bag (`reads`, keeps.go; #1613): no item changes them, and nothing of them is kept between passes,
so the next pass sees every change. `KeepPass` is `Keeps` with the same reading for a loop of
another package: the market's demand keep tick and sale list ask the bag through one pass each
(`keepsOwn`). `Uses`, `Keeps` and `KeepsItem` read them for their one question.

## Differences from the present brain

- A shot Restock row is skipped as unusable by `Shots.Usable`; with the shots feature off every
  shot is unusable, so such a row is skipped too (present: `usableShot` is computed from the same
  weapons, off or not). The shot table is `view.ShotTable`, as the present `shotTable`.
- `Uses(0)` is true when no bow is wielded (`id == bowArrows()` with 0), as in the present code;
  no real template is 0.
- `castReady` and `affords` (reagents.go) are not ported: combat has its own.
- `bowWaits` and `unarmedBow` are `view.BowWaits` and `view.UnarmedBow`.
- The room a purchase has and the holds of refused requests (#1727, below): the present brain
  asks again for what the server refuses.

## Refused requests (#1727, `refused.go`)

What the server answers a buy it refuses (network/merchant.go `requestBuyItem`):

| refusal | answer |
| --- | --- |
| more than one of a non-stackable item | system message 1036 |
| weight past the limit (`ValidateWeight`: carried plus the rows) | 422 |
| new stacks and pieces past the slot limit | 129 |
| adena short | 279 |
| unknown list, merchant not targeted, out of reach, bot dead, in a store mode or in a pending trade, item off the list, stock overrun | silent |

Every refusal of a sale is silent (network/sell.go `requestSellItem`).

- **Who sells.** `DueWants` leaves out a want no spawned merchant sells (`TravelMap.SpawnedSold`)
  and no merchant in sight lists (#1640; the visit goes to a merchant in sight whatever the
  datapack spawns): the Sales Cat (31075) has no spawn, yet its lists put a price on what only they name, so a
  recipe project's lacks the market posts (`projectLacks(false)`) and Silver or Mithril arrows were
  due. Such a want started a search that found no merchant (a round, and `retryGap` before the
  next), pulled a rider along, could leave the first tier with no merchant to choose, and after a
  visit shunned its merchant for `retryGap` (`wantsElsewhere`). The market and the crafters are
  untouched: they read the needs list, not `DueWants`.
- **Room.** `BuyRows` keeps its rows within the weight left (`MaxLoad - Load`) and the slots left
  (`InvLimit` less the carried objects); a stackable item carried takes no slot, a new stack one,
  a piece (`Piece`) one a unit. `DueWants` leaves a want with no room for one unit out (a `Whole`
  want, bought in full or not at all: for its whole count), unless `anyAdena` (the visit that sells
  first). A limit not heard is no bound.
- **The answer.** `Refused` (the handler `shop`, on `SystemMessage` 129, 279, 422 and 1036) ends
  the buy waited for, instead of `replyTimeout`.
- **The hold.** The items of a refused or unanswered buy are left out of the wants and the rows:
  `retryGap` after the first refusal (the next visit's time, so no other merchant is asked at
  once), twice as long after each next one in a row, at most an hour; a buy the server answers
  ends it. The sales hold the same way after an unanswered one.
- **The line.** `shop: request refused` names the request (buy or sell), the list, the items, the
  message (0 for none), the load and the slots.

## Section 6 of `docs/new-brain.md` (the surface), as this lane leaves it

Exported in `internal/botclient/surface_shop.go`: `shopList.ID`, `Products`, `Sells` (so
`TravelMap.Shops()` can be ranged) and `crystalYield.Count` (for `Piece`) and the function `EnchantScroll` (the enchant scroll table's row, for the keep set). `buyRow` and `sellRow`
are `botwire.BuyRow` and `SellRow`; `supply` is `usemeter.Supply`. Still unexported and read by
the shop's later parts: nothing is left unexported. `stepShare` is exported (`StepShare`,
`NewStepShare`), and the gear slot is `botclient.GearSlot` with `SlotOf` (`budget.go` aliases it
and keeps no copy of the table); `gearItem` fields are read through `GearItem.Part`. Section 6
of `docs/new-brain.md` records every name of #1332.

## The visit (`visit.go`, `errand.go`, `feature_shop.go`)

The second lane of #1160: the port of `shopVisit`, `ruleShop`, `startShop`, `endShop`,
`wantsElsewhere`, `shopEvent`, `saleTaken` and `sent`. The rule, the rows of the visit and the
handlers keep their names and order (rule "shop", handler "shop" of the page, the two windows,
the item list and the inventory update, "shopWarp", sent hook "shopSent").

### State

The visit's own state is one unexported `visit` struct on the `Shop` (`v errand.Visit`, `step`,
`next`, `talked`, `sell`, `lists`, `sellList`, `buyList`, `sale`, `asked`), reset as a whole by
`end` and `Teleported`; `nextAt`, `missAt` (the `nextAt` a search that found no merchant set:
`Teleported` ends that wait and only that one, #1451), `armed`, `rounds`, `shunned` and the cached
`towns` are the shop's and survive a reset (`books`, `held` and `unsellable` already were). The brain's goroutine
owns all of it; no goroutine is added.

### What the visit sends and what bounds it

Every action `Rule` returns goes through the kernel's one send: a click or a bypass through
the frame pacer (`Action.Gate`: a bypass has its gate), buy and sell requests once per window
the server opened (the server has no flood protector on them), the walk through the walker, a visit
spending at most the approach's six clicks (`errand` `visitClicks`) and then shunning the merchant
for `errand.ShunFor` (10 min). Visits are `retryGap` (5 min) apart, `replyTimeout` is 5 s: second
copies of botclient's `shopRetry` and `shopReplyTimeout`. The sent hook reads
`ActSelect, ActTalk, ActBypass, ActSellItem, ActBuyItem`: the select is the one the lane brief
left out, without it the click bound would count talks alone.

### Choices

- **The pick.** `startShop` is ported as is, including its strict `<` ties over map ranges. A
  visit picked has its template and spawn; the object id is found by the first `Approach`
  (`NearestNPC` of the template nearest its spawn), in the same rule call, so `errand.Visit` needs
  no constructor with an object. The pick of the in-sight NPCs is by wants, not `Visitor.Pick`'s
  NPC list.
- **The spawn walk.** `errand.Visitor.spawnWalk` is exported as `SpawnWalk` (nil-safe: a nil
  Visitor walks to none), so the party's one seam, `errand.Config.Party`, is the only thing that
  restricts the shop's spawns too (D71 row 5). The shop builds its own `Visitor` as the trip does;
  the party's lane sets `Config.Party` on each.
- **The town of a point.** `townOf` reads `view.TownOf` (#1469: the town zone that holds the
  point and a gatekeeper, else the nearest town within `StoreTownRadius`; the towns are
  cached from `TravelMap.Towns()`), tested for a zone case and a circle case.
- **Hooks the visit added** (each with its off answer, set by its owner later, none set here):
  `LoadSendsHome` (supplytrip, row 19: false), `SupplyActive` (supplytrip's `Active`: false;
  `Landed`, the handler `shopWarp`, keeps a miss's wait at the landing of a supply trip that goes on,
  #1451), `ShopGoal` (market, row 17: none), `MerchantGoal`
  (multisell: the goal as it is), `NoteBuy` (crafting: nothing), `Sheds` (workshop: false; a visit
  then sells what junk it has, #1725). `bagFull` is `view.BagFull`.
- **Hooks the shop sets** (`Wire` and the entry): loot's `Keeps`, the death penalty's `Floor`,
  shots' `NextWeapon`, and inspect's `Shop` (`Active`), so an inspect's ItemList no longer ends
  a purchase.
- **The errand.** `Errand(now)` is the shop as an `errand.Errand`: `Town` is true (the party's
  town hold counts it), `Drop` is `Teleported(now)`: no shun, the next visit due now, the rounds
  kept; it ends a miss's wait too (the trip it was a landing of is dropped with it). "shop" had its slot in `errandOrder`.
- **A bought book** is the derived event `facts.BookBought`, emitted from the "shop" handler
  when `BooksArrived` is true (it runs on every ItemList and InventoryUpdate, a visit or not).
  Training will name `booksBought` for its handler, which resets the trainer's `doneLevel` and sets
  `again` (the present `booksArrived`' writes); the name is absent from the list until then.
- **What the supply trip and the gear errand call down** (the accessors the visit adds):
  `Active`, `Rounds`, `DueNow` (the town preparation's `nextAt` reset) and `ArmedBow(item)`
  (arrows' `armedBow`).

### Specs

`spec_brains_shop_test.go` registers the 20 specs whose tags are now all on the new brain.
`TestSpecShopDue` is split by its two rows that depend on the supply trip's `loadSendsHome`
(the half-speed band and the load past `ReturnLoad`, with the two rows beside them): the rows moved,
unchanged, to `TestSpecShopDueLoad` (`Features: shop, supplytrip`), so the present brain plays
every row as before and the new brain plays them with the supply trip (registered in `spec_brains_supplytrip_test.go`).

## Rewrite rate

Present: `budget.go` 389, `reagents.go` 235, `arrows.go` 159, the keep block of `shop.go` about 120
(1,055 lines with the files' comments). New: `shop.go` 250, `budget.go` 428, `reagents.go` 150,
`arrows.go` 76, `keeps.go` 111 and `doc.go` 32 (1,047 lines, the doc comments carried over), the
tests 1,246 lines in `shop/` and 40 in `surface_shop_test.go`. About 2 hours of work, the porting
rate of the earlier lanes.

The visit lane: present `shop.go` visit part about 400 lines (lines 253-360, 383-660, 773-852 of
862). New: `visit.go` 624 (comments carried over, the generic buylist helpers, `townOf` 45),
`errand.go` 52, `feature_shop.go` 73, plus 20 lines in `shop.go`, a rename in `errand`, a derived
event and its list row; tests 427 + 85 lines (`visit_test.go`, `feature_shop_test.go`) and a
20-line registration file. About 3 hours of work.

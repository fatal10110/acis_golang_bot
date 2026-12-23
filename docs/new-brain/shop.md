# The shop: wants, budget and keeps (`internal/brain/shop`)

Notes of the first shop lane (#1160, part of #1166 and #1332). The package is the port of
`budget.go`, `reagents.go`, `arrows.go` and the keep block of `shop.go` (`junk`, `keeps`, `uses`,
`keepsItem`, `sellRows`, `markUnsellable`, the book state). It has **no entry** in the feature
table: an entry's tag would make the shop's specs due, and the visit lane owns the entry, the
rule, the visit's state and the packets. The package sends no frame and starts no goroutine, so
no pacing limit bounds it (the visit that spends its answers is bound by its own gates).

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

## Differences from the present brain

- A shot Restock row is skipped as unusable by `Shots.Usable`; with the shots feature off every
  shot is unusable, so such a row is skipped too (present: `usableShot` is computed from the same
  weapons, off or not). The shot table is `view.ShotTable`, as the present `shotTable`.
- `Uses(0)` is true when no bow is wielded (`id == bowArrows()` with 0), as in the present code;
  no real template is 0.
- `castReady` and `affords` (reagents.go) are not ported: combat has its own.
- `bowWaits` and `unarmedBow` are `view.BowWaits` and `view.UnarmedBow`.

## Section 6 of `docs/new-brain.md` (the surface), as this lane leaves it

Exported in `internal/botclient/surface_shop.go`: `shopList.ID`, `Products`, `Sells` (so
`TravelMap.Shops()` can be ranged) and `crystalYield.Count` (for `Piece`) and the function `EnchantScroll` (the enchant scroll table's row, for the keep set). `buyRow` and `sellRow`
are `botwire.BuyRow` and `SellRow`; `supply` is `usemeter.Supply`. Still unexported and read by
the shop's later parts: `stepShare` and the gear types (`gearItem` fields are read through
`GearItem.Part`, the gear slot is a copy of `slotOf` in `budget.go` until the gear package takes
it), tracked on #1332.

## Rewrite rate

Present: `budget.go` 389, `reagents.go` 235, `arrows.go` 159, the keep block of `shop.go` about 120
(1,055 lines with the files' comments). New: `shop.go` 250, `budget.go` 428, `reagents.go` 150,
`arrows.go` 76, `keeps.go` 111 and `doc.go` 32 (1,047 lines, the doc comments carried over), the
tests 1,246 lines in `shop/` and 40 in `surface_shop_test.go`. About 2 hours of work, the porting
rate of the earlier lanes.

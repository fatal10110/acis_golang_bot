# The workshop on the new brain

`internal/brain/workshop/` is the port of `internal/botclient/workshop.go`, `workshop_craft.go` and
`workshop_session.go` (#1164, lane workshop-port), and of the crystal supply's `stampProducts` and `noteBought`. It is
rule `workshop`: a crafter outside a clan that rotates between hunting spells at a spot and town spells
(`docs/crafter-market.md` section 1). Its town spell looks at the private warehouse, withdraws what its crafts take,
runs the craft step (the make loop of crafting's own cycle), and then the store sessions the selector picks. The
entry is `internal/brain/feature_workshop.go`.

The waiting list at `docs/new-brain.md` 393-394 (the tags `workshop` and `workshop, project`, and the specs of the
tag `store, workshop` above it) is stale after this lane: the 46 specs whose tags are all covered once the workshop
lands are 29 registered on the new brain and 17 parked in `newBrainWaiting` (below, "Decisions" 2); `Inspection` and
`SwitchFeatureOff`, tagged `workshop, project`, still wait on the project. `TestBrainRegistration` is the list that
holds, not the prose.

## What is the same

Rule name and attribution (`workshop`), every constant (`stepTimeout` 5 min, `crafts` 3, `demandGap` 1 min,
`inspectTargets` 8, `inspectSources` 3, the 50 % weight guard, the lasting `learnLasting` messages), the spells (a
random length between the persona's min and max, the shortest with no rng), the four steps (look, stock, craft,
sessions), the keep sets and the hold, the stock request's rows in their order, the roster entry and its stock, the
finds, the breaker's hold across sessions (#233), and every log line. The present white-box tests are re-pinned in
the package (`cycle_test.go`, `keep_test.go`, `sessions_test.go`, `inspect_test.go`) and the registered specs run on
both brains unchanged: no spec was retagged or split.

## Rewrite rate

Present code ported: 1,216 lines (`workshop.go` 975, `workshop_craft.go` 175, `workshop_session.go` 66) and about 100
of the crystal supply's `stampProducts` and `noteBought`. The package is 1,556 lines in nine files plus the 110 of
crafting's own cycle (`own.go`) and 112 of the entry, and the tests. The growth is the nil-safe exports, the doc
comments and the `Errand` interface; the decisions are the present ones line for line.

## Layout

| File | What |
| --- | --- |
| `workshop.go` | types, `Deps`, `Hooks`, the `Errand` interface, `New`, `Wire`, `Start`, the exports other packages read |
| `cycle.go` | `Rotate`, the spells, `HuntOver`, `Call`, `Farms`, `saleCalls`, the sessions' idle test and pick, `endCraft` |
| `rule.go` | `Rule` (the look, the stock request, the craft step, the walk back, the sessions), `keeper`, `stockRequest` |
| `craft.go` | `craftStep`, `Replan`, `Trip`, `End`: the callbacks of crafting's own cycle |
| `keep.go` | the keep sets, the hold, the crystal loot, `Learn`, `BuysScroll`, the recipe scrolls |
| `roster.go` | `publishRoster`, `publishStock`, `Finds` |
| `inspect.go` | `Inspect` |
| `sessions.go` | the session selector |

## The entry

`feature_workshop.go`, place `workshop` (above `valuables`, below `project` and `store`), feature `FeatureWorkshop`,
tag `workshop`, wire only. On, it supplies rule `workshop` in the play table (after `craft`, no stop), the session's
start (the craft breaker's hold), the handler `noteShopGear` on the inventory arm, the wrap of `Persona.Holds`, and the
workshop's hooks of the packages around it:

- crafting: `WorkshopLearn`, `OwnReplan`, `OwnTrip`, `OwnEnd`, and `Workshop` (the crystal supply's reads);
- spots: `WorkshopGear`, `WorkshopRotate`; party: `WorkshopCall`; supplytrip: `HuntOver`;
- market: `WorkshopGear`, `HuntScrolls`, `HuntShortfall`, `WorkshopFinds`;
- trade: `WorkshopSessions`, `ScrollRefused`, `ForceWorkshop`, `Learnable`, `BuysScroll`;
- inspect: `Workshop`.

Every exported method is nil-safe and called on nil in `TestNilReceivers`; every field of `Hooks` has an off answer
(`TestOffReceivers`). The entry reads its packages with `peek` and the workshop's own value with `valueOf`;
`TestWorkshopEntry` holds each hook to set with the feature on and unset with it off.

## Decisions

1. **The store is above the workshop.** The workshop cannot import `store`, so `workshop.Kind` (Sell, Buy,
   Manufacture) is its own, with the numeric values of `store.Kind` (`TestWorkshopKindsMatchStore`), and the store's
   facts it reads are `Hooks` closures the entry sets over a `peek[*store.Store]` that runs after the wiring (a
   runtime peek of a higher place is allowed; the wiring peek is not): `Active`, `Called`, `Products`, `Kind` and
   `Figures` (the sales are `Sold()+ProductsSold()`, the gain only while the store counts).
2. **The store sessions are store-sessions-port's.** What stays nil here, each with its off answer: `Hooks.Ready`
   and `Hooks.Pick` (the store's opening and the kind it is told), `Hooks.BuyListable` and `Hooks.BuyNeeds` (the buy
   store's reads), and no kind is registered with `Sessions().Register`. With none registered the selector is idle
   and picks nothing, so a workshop on this lane crafts, looks, stocks, rotates and farms, and opens no store of
   its own kinds. The seams that lane fills are exactly those, plus `MarkBought` (the buy store's `noteBought` call
   site) and `StampProducts` (the sell session's start). The 17 specs that need a manufacture, buy or products
   store to open are parked in `newBrainWaiting` with that reason (`spec_brains_workshop_test.go`); the lane that
   lands second takes its entries off the map. No assertion of a spec was changed.
3. **`BuysScroll` is set here, not by the project.** The brief assigned the hook to the project; the sale's price
   check in `trade.takesHandover` needs it for a priced sale, `TestSpecWorkshopSaleCalls` fails without it, and the
   present `buysScroll` reads only the workshop's own state (the refused scrolls and the recipes' scrolls). The
   project, when it lands, keeps its own `Hooks` on its own scrolls.
4. **Crafting's own cycle.** The workshop runs the clan crafter's make loop on crafting's cycle with `own` set.
   `crafting/own.go` adds the starter and the entries the workshop calls (`Own`, `OwnBook`, `OwnStart`, `OwnPlan`,
   `OwnNext`, `OwnReset`, `ClearShopGear`); the three callbacks (`OwnReplan`, `OwnTrip`, `OwnEnd`) were already
   crafting's hooks. `OwnStart` builds the crystallizing set from `Hooks.Workshop.Unwanted`. Nothing else of
   crafting changed.
5. **The warehouse is an interface.** `workshop.Errand` (Put, Private, Running, From, Queued, NoPrivate, Shunned) is
   a real test seam: the tests script the errand's answers. Every other package it reads (spots, crafting, market,
   trade, multisell, gear) is a concrete nil-safe pointer. There is no errand of its own: the present brain lists none.
6. **The persona's `Holds` is wrapped once, on the brain's own copy**, after the clan member's wrap, so the wrap never
   stacks across sessions (`TestWireWraps`). The valuables' own-hold reads `view.Hold` at call time, which is the clan
   member's own hold when there is a clan; for a non-member it sees the workshop's wrap, as the present brain's does,
   and the workshop persona has the valuables off.
7. **Crystal gear before the ore.** `crystalGearWants` precedes the workshop's ore in the needs because crafting's
   provider sits on the layer below the market's (#981, `TestCraftingNeeds`); the workshop adds none of its own.

## Pacing

The workshop sends no frame itself. Which limit bounds each thing it causes:

- the look and the stock request are private warehouse requests the warehouse errand runs, bound by its
  `MinOpenGap` and its own retries;
- the craft step is crafting's make loop: one frame per answer or timeout, at least `CraftGap` plus the jitter apart
  (over the server's silent 300 ms ManufactureDelay), and a `RequestRecipeBookOpen` per unknown page, one per
  `recipeReplyTimeout`;
- the walk back to the anchor goes through the walker (`MoveBackwardToLocation` through the frame pacer);
- the sessions are opened by rule `store`, bound by its own pacing.

## What changed outside the package

| Path | Why |
| --- | --- |
| `internal/brain/crafting/own.go`, `cycle.go` (a comment) | the own cycle's starter and entries (decision 4) |
| `internal/brain/crafting/crafting.go` (a comment) | the `Hooks` comment now names the starter |
| `internal/brain/events.go` | `noteShopGear` joins `inventoryArm`, after `buyInventory`, as the present brain's order |
| `internal/brain/{trade,market,spots,warehouse}/export_workshop.go` | the nil-safe exports the workshop reads: `TakesHandover`, `ScrollTracked`, `NoteFound`, `HuntScrolls`, `HuntShortfall`, `Shunned` (their nil tests are in the packages' own `TestNilReceivers`) |
| `internal/botclient/spec_brains_workshop_test.go` | the registration of the 29 specs and the parked 17 |

No change to `internal/botclient` beyond that test file: the PQ11 pause holds.

## Mutation checks

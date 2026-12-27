# The workshop on the new brain

`internal/brain/workshop/` is the port of `internal/botclient/workshop.go`, `workshop_craft.go` and
`workshop_session.go` (#1164, lane workshop-port), and of the crystal supply's `stampProducts` and `noteBought`. It is
rule `workshop`: a crafter outside a clan that rotates between hunting spells at a spot and town spells
(`docs/crafter-market.md` section 1). Its town spell looks at the private warehouse, withdraws what its crafts take,
runs the craft step (the make loop of crafting's own cycle), and then the store sessions the selector picks. The
craft step runs again in the sessions step when a material of a learned target's chain arrives in the carried
stock (`craftAgain`, #1581). The entry is `internal/brain/feature_workshop.go`.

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
crafting's own cycle (`own.go`) and 112 of the entry (2,707 lines of tests beside them): 1.2 lines for each line ported
from the 1,216 of `internal/botclient`, the extra the nil-safe exports, the doc comments and the `Errand` interface.
The decisions are the present ones line for line.

## Layout

| File | What |
| --- | --- |
| `workshop.go` | types, `Deps`, `Hooks`, the `Errand` interface, `New`, `Wire`, `Start`, the exports other packages read |
| `again.go` | `craftAgain`: the craft step run again in the sessions step when a chain material arrives |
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

## A full book and a known recipe (#1614)

New here, not in the present brain. `view.Shelf` (`view/recipebook.go`) is a workshop's book against
the board's roster: it takes the scroll of a recipe while the recipe's page has a place and fewer than
two other workshops know it (the recipe drive's count, `botparty.DriveKnowers`). Past two it still
takes two kinds: a shot recipe while the book holds none (every workshop starts its Crystal D chain
with one, `Project.HandoverOrder`), and a 100 % recipe of an intermediate a recipe of its book needs and
none of its recipes makes (the craft plans intermediates from the own book only, `craftplan.Shortfall`).
A full page takes neither.

| Who reads it | What follows |
| --- | --- |
| `Workshop.BuysScroll` | no claim of a scroll sale |
| `Workshop.passedScrolls` (`rosterSkips`) | the roster entry lists every scroll with no recipe taken (every scroll for a full book), so the sellers of **both** brains name it for none; read again every `demandGap`, at once when the book's pages or their room changed |
| `Market.wantPieces`, `planWorkshopWants` | no want of the scroll (hunted, assigned by the drive, the chain's) and no errand buy |
| `Spots.unheld` (`Hooks.Shelf`) | the scroll is not hunted and not among the published hunt targets, so no drive party hands it the find |
| `Market.driveAsk` | a workshop whose dwarven page is full is left out of `DriveBoard.Assign`: the ask goes to one with a place |
| `Project.saleOwners`, `dead` | a roster entry whose book has no place is named by no post, whichever brain plays it (`view.PageFull` over the entry's book) |

The room is the server's (`ExStorageMaxCount`, `view.BookRoom`). A seller applies its own to another
workshop's book: the server sends every character the configured limit, and only Expand Dwarven Craft
(a fishing reward, which no bot learns) moves one character's. `Learn` (a scroll already owned) and
`Learnable` (a project hand-over, no purchase) are not capped. Still open on #1614: removing a recipe
(owner decision), the wants of the present brain's workshops, and a project's hand-over post
(`Market.WorkshopCovers`), which may still name a full workshop.

## Decisions

1. **The store is above the workshop.** The workshop cannot import `store`, so `workshop.Kind` (Sell, Buy,
   Manufacture) is its own, with the numeric values of `store.Kind` (`TestWorkshopKindsMatchStore`), and the store's
   facts it reads are `Hooks` closures the entry sets over a `peek[*store.Store]` that runs after the wiring (a
   runtime peek of a higher place is allowed; the wiring peek is not): `Active`, `Called`, `Products`, `Kind` and
   `Figures` (the sales are `Sold()+ProductsSold()`, the gain only while the store counts).
2. **The store sessions were store-sessions-port's** (done: `storesessions.md` sets all of it). What stayed nil on this lane, each with its off answer: `Hooks.Ready`
   and `Hooks.Pick` (the store's opening and the kind it is told), `Hooks.BuyListable` and `Hooks.BuyNeeds` (the buy
   store's reads), and no kind is registered with `Sessions().Register`. With none registered the selector is idle
   and picks nothing, so a workshop on this lane crafts, looks, stocks, rotates and farms, and opens no store of
   its own kinds. The seams that lane fills are those, plus `MarkBought` (the buy store's `noteBought` call site) and
   `StampProducts` (the sell session's start), and the four figures the entry leaves at 0: `Figures.Fees`, `Orders`,
   `Spent` and `Bought` (the entry sets `Sales` and `Gain` from the store's counters, `feature_workshop.go`); the
   inspection shows 0 for the four until the store's counters feed them. That hand-off is also posted on #1164. The 17 specs that need a manufacture, buy or products
   store to open are parked in `newBrainWaiting` with that reason (`spec_brains_workshop_test.go`); the lane that
   lands second takes its entries off the map. No assertion of a spec was changed.
3. **`BuysScroll` is set here, not by the project.** The brief assigned the hook to the project; the sale's price
   check in `trade.takesHandover` needs it for a priced sale, `TestSpecWorkshopSaleCalls` fails without it, and the
   present `buysScroll` reads only the workshop's own state (the refused scrolls and the recipes' scrolls). The
   project (on main, #1526) keeps its own `Hooks` on its own scrolls.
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

## For store-sessions-port (done: `storesessions.md`)

What that lane fills, in one list: `Hooks.Ready`, `Hooks.Pick`, `Hooks.BuyListable`, `Hooks.BuyNeeds`; the kinds it
registers with `Sessions().Register`; the callers of `MarkBought` (the buy store's gear rows) and `StampProducts` (the
sell session's start); the four `Figures` fields `Fees`, `Orders`, `Spent`, `Bought`; then the 17 entries of
`newBrainWaiting` in `spec_brains_workshop_test.go` (reason `waitsForSessions`) come off, the specs running unchanged,
and the entry's closures `Active`/`Figures` get their tests (#1523).

## Pacing

The workshop sends no frame itself. Which limit bounds each thing it causes:

- the look and the stock request are private warehouse requests the warehouse errand runs, bound by its
  `MinOpenGap` and its own retries;
- the craft step is crafting's make loop: one frame per answer or timeout, at least `CraftGap` plus the jitter apart
  (over the server's silent 300 ms ManufactureDelay), and a `RequestRecipeBookOpen` per unknown page, one per
  `recipeReplyTimeout`; the craft step run again (`craftAgain`) is the same loop and sends nothing of its own;
- the walk back to the anchor goes through the walker (`MoveBackwardToLocation` through the frame pacer);
- the sessions are opened by rule `store`, bound by its own pacing.

## What changed outside the package

| Path | Why |
| --- | --- |
| `internal/brain/crafting/own.go`, `cycle.go` (a comment) | the own cycle's starter and entries (decision 4) |
| `internal/brain/crafting/crystal_supply.go` (a comment) | `NoteShopGear` names its caller, the handler `noteShopGear` |
| `internal/brain/crafting/crafting.go` (a comment) | the `Hooks` comment now names the starter |
| `internal/brain/events.go` | `noteShopGear` joins `inventoryArm`, after `buyInventory`, as the present brain's order |
| `internal/brain/{trade,market,spots,warehouse}/export_workshop.go` | the nil-safe exports the workshop reads: `TakesHandover`, `ScrollTracked`, `NoteFound`, `HuntScrolls`, `HuntShortfall`, `Shunned` (their nil tests are in the packages' own `TestNilReceivers`) |
| `internal/botclient/spec_brains_workshop_test.go` | the registration of the 29 specs and the parked 17 |
| `internal/botclient/surface_workshop.go`, `surface_workshop_test.go` | `StockOf` and the stock count's `Item` and `Count`: what the specs read of the market board (exports only) |

No change to `internal/botclient` beyond test files and `surface_workshop.go` (an export, with its test): the PQ11
pause holds.

## Mutation checks

Every branch the port wrote, and every branch a spec of the lane covers, was broken in turn (a one-line edit of a copy of the
tree: a flipped or dropped condition, a dropped call, a changed constant or operand), the package tests, then the
entry's tests, then the registered workshop specs on the new brain ran, and the edit was undone. 340 edits were made;
313 made a test or a spec fail, 27 did not (the review round of PR #1524 killed nine of the first 37 with tests and
removed the unused `RecipeScrolls` and its edit). The full list (each edit with the first test that failed) is in the lane's
worklog. By area:

| Area | Branches broken | Killed | Tests that fail (most often) |
| --- | --- | --- | --- |
| `Rotate` (cycle.go) | 15 | 14 | `TestFarmCut`, `TestFarmPath`, `TestRotation`, `TestRotationEndsWithoutClaim` |
| `huntSpell` | 3 | 3 | `TestRotation`, `TestSpellChangeEndsTheCraft` |
| `townSpell` | 8 | 8 | `TestSpellChangeEndsTheCraft`, `TestRotation`, `TestStepDeadlines`, `TestTownSpellLeavesTheSpot` |
| `HuntOver` | 5 | 5 | `TestHuntOverGuards`, `TestFarmPath`, `TestRotation` |
| `Call` | 3 | 3 | `TestRotation` |
| `Farms` | 3 | 3 | `TestFarms`, `TestRotation` |
| `scrollInReach` | 9 | 9 | `TestFarmsKeepsToASale`, `TestFarms`, `TestSaleCutsTheHuntingSpell`, `TestClaimHoldsTheTownSpell` |
| `saleCalls` | 6 | 6 | `TestSaleCalls`, `TestNewBrainSpecs5`, `TestSpecWorkshopSaleCalls` |
| `sessionsIdle` | 4 | 4 | `TestSessionsStepIdle` |
| `pickSession` | 4 | 4 | `TestPickSession`, `TestPickSessionHeldByAClaim`, `TestRuleSessionsStep` |
| `endCraft` | 3 | 3 | `TestCraftStepNothing`, `TestRotation`, `TestCraftStepGates`, `TestEndCraftOnlyEndsTheCraftStep` |
| `plain` | 2 | 2 | `TestSessionsStepIdle` |
| `Rule` (rule.go) | 14 | 13 | `TestStepDeadlines`, `TestRotation`, `TestSpecWorkshopStock`, `TestStockStates` |
| `keeper` | 8 | 8 | `TestKeeper`, `TestStepDeadlines`, `TestKeeperInSight`, `TestNewBrainSpecs1` |
| `walkBack` | 11 | 11 | `TestWalkBack`, `TestWalkBackEnds`, `_to_an_anchor_in_one`, `TestNewBrainSpecs1` |
| `request` | 2 | 2 | `TestRotation` |
| `stockRequest` | 23 | 21 | `TestStockRequestPicks`, `TestStockRequest`, `TestStockRequestExchange`, `_the_stock_the_next` |
| `gearRows` | 5 | 4 | `TestGearRows`, `TestNewBrainSpecs1`, `TestSpecWorkshopStockGear` |
| `Gear` | 4 | 4 | `TestGearDemand`, `TestStockRequestPicks`, `TestFarms`, `TestRotation` |
| `keepSets` | 13 | 11 | `TestKeepSetsKey`, `TestFarmsKeepsToASale`, `TestStockRequest`, `TestFarms` |
| `soldCrystal` | 2 | 2 | `TestHold` |
| `scrollsOf` | 1 | 1 | `TestScrollsOfNone` |
| `keptHold` | 2 | 2 | `TestWireWraps`, `TestHold`, `TestCrystalGear` |
| `hold` | 6 | 5 | `TestHold`, `TestCrystalGear`, `TestStampProducts` |
| `crystalLoot` | 1 | 1 | `TestCrystalLootExchange` |
| `crystalWorth` | 4 | 4 | `TestCrystalGear`, `TestNilReceivers`, `TestHold`, `TestCrystalWorthLevel` |
| `unwantedGear` | 3 | 3 | `TestCrystalGear`, `TestNilReceivers`, `TestUnwantedGearWornNext` |
| `Learn` | 7 | 5 | `TestLearn`, `_retried`, `_already_registered`, `TestLearnLowestFirst` |
| `BuysScroll` | 4 | 3 | `TestBuysScroll`, `TestSaleCalls` |
| `Wire` | 5 | 5 | `TestWireTownSpells`, `TestWireWraps`, `TestNewBrainSpecs5`, `TestHold` |
| `Start` | 1 | 1 | `TestTripAndStart` |
| `Sessions` and the selector | 12 | 12 | `TestSessions`, `TestFarmCut`, `TestWorkshopSessions`, `TestPickSession` |
| `ScrollRefused` | 1 | 1 | `TestSmallReads` |
| `Learnable` | 1 | 0 | none |
| `StampProducts` | 9 | 8 | `TestStampProductsGates`, `TestStampProducts`, `TestWorkshopNoteShopGear` |
| `MarkBought` | 1 | 1 | `TestWireWraps`, `TestCrystalGear` |
| `Aged` | 1 | 1 | `TestStampProducts` |
| `Bought` | 1 | 1 | `TestCrystalGear` |
| `Reads` | 8 | 8 | `TestNilReceivers`, `TestCrystalGear`, `TestStampProducts`, `TestNewBrainSpecs1` |
| `Keep` | 3 | 3 | `TestKeep`, `TestNewBrainSpecs1`, `TestNewBrainSpecs4`, `TestNewBrainSpecs5` |
| `spell` | 1 | 1 | `TestSpell` |
| `craftStep` (craft.go) | 12 | 10 | `TestCraftStepGates`, `TestNewBrainSpecs2`, `TestCraftStepStamps`, `TestCraftStep` |
| `ownInput` | 1 | 0 | none |
| `Replan` | 1 | 1 | `TestReplan` |
| `Trip` | 4 | 4 | `TestTripAndStart` |
| `End` | 1 | 1 | `TestEndCraftOnlyEndsTheCraftStep` |
| `publishRoster`, `publishStock`, `rosterSkips` | 22 | 19 | `TestPublishRoster`, `TestSpecWorkshopRoster`, `TestSaleCalls`, `TestNewBrainSpecs3` |
| `Finds` | 10 | 10 | `TestFinds` |
| `Inspect` | 9 | 9 | `TestInspectStore`, `TestInspect`, `TestInspectTargetsCap`, `TestInspectSources` |
| crafting `Own` | 1 | 1 | `TestOwnStart` |
| crafting `OwnBook` | 4 | 3 | `TestOwnBook`, `TestNilReceivers` |
| crafting `OwnStart` | 7 | 6 | `TestOwnStart`, `TestOwnStartNoInput`, `TestOwnStartKeeps`, `TestCraftStepCrystallizes` |
| crafting `ownCrystal` | 3 | 3 | `TestOwnCrystal` |
| crafting `OwnPlan` | 5 | 4 | `TestOwnStartNoInput`, `TestOwnPlanResets`, `TestCraftStepCrystallizes`, `TestOwnPlanCrystalsDue` |
| crafting `OwnNext` | 1 | 1 | `TestOwnStart`, `TestNilReceivers` |
| crafting `OwnReset` | 3 | 3 | `TestOwnStart`, `TestOwnStartKeeps`, `TestOwnStartNoInput` |
| crafting `ClearShopGear` | 1 | 1 | `TestClearShopGear` |
| the entry (`feature_workshop.go`) | 20 | 17 | `TestWorkshopEntry`, `TestWorkshopWrapsHolds`, `TestWorkshopNoteShopGear` |
| `events.go` arm | 1 | 1 | `TestEventsDeclarationsHold` |
| `trade.TakesHandover` | 2 | 2 | `TestNewBrainSpecs6`, `TestNilReceivers`, `TestSpecWorkshopSaleCalls` |
| `market.ScrollTracked`, `NoteFound` | 4 | 4 | `TestFinds`, `TestNilReceivers`, `TestWorkshopExportsNoBoard` |
| `spots.HuntScrolls`, `HuntShortfall` | 4 | 2 | `TestNilSpots` |
| `warehouse.Shunned` | 2 | 2 | `TestNewBrainSpecs6`, `TestNilReceivers`, `TestSpecWorkshopKeeper` |
| the spec registration | 3 | 3 | `TestBrainRegistration` |
| total | 340 | 313 | |

The 27 that stayed whole, by reason:

| Branch | Why no test tells it apart |
| --- | --- |
| `Rotate`: the sale cut needs a spot registry | equivalent: with no registry `Rotate` never leaves a town spell |
| `Rule`: the craft step holds the turn (`ok \|\| step == stepCraft`) | equivalent: the fall-through finds the step still `craft` and answers the same |
| `keepSets`: the cache; a chain `Shortfall` can not plan | equivalent: the cache is cost only, a chain it can not plan needs nothing |
| `stockRequest`: a craft past the plan's `Exhausted` cap (since held by `TestStockRequestPlanCap`, #1523); a recipe scroll among the carried materials | `CraftStock` holds no scroll, so the guard is defensive |
| `gearRows`: no Crystallize skill | equivalent: `CrystallizeWant` returns none at level 0 itself |
| `hold`, `Learn`, `BuysScroll`, `Learnable`, `StampProducts`: the guard on a nil recipes map | defensive: reading a nil map is empty; the answers are the same |
| `Learn`: a refusal naming scroll 0 | equivalent: template 0 is no carried item |
| `craftStep`: no recipes; nothing to make ends the step | equivalent: the make loop ends the cycle itself (`OwnEnd` moves the spell on) |
| `ownInput`: a nil stock for an empty one | no fixture tells the own-stock mode from the clan warehouse's: both are empty |
| `publishRoster`: sent only on a change; the unchanged off; `publishStock`: sent only on a change | `SetRoster` and `SetStock` of an equal value change nothing on the board: the number of calls only |
| `OwnBook`: the page pending; `OwnStart`: the phase deadline; `OwnPlan`: advances | equivalent: `openBook` guards the pending page itself; the deadline is the clan rule's; the next decision advances |
| the entry: the store read after the wiring, and the `Figures` sums | #1523: needs the store's state, which store-sessions-port sets (below) |
| `spots.HuntScrolls`, `HuntShortfall`: the workshop guard | equivalent: a persona that plays no workshop has no target to hunt, so the guarded body answers none |

The branches the 17 parked specs would reach (the store sessions' opening, the manufacture, buy and products stores, the
walk back before them) are broken here too and killed by the unit tests of this package; the specs themselves wait for
store-sessions-port.

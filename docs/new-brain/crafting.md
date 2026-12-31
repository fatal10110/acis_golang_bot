# The clan crafter on the new brain

`internal/brain/crafting/` is the port of `internal/botclient/crafter.go`, `crafter_make.go`, `craftorder.go`,
`recipe.go`, `crafter_status.go` (#1164, lane craft-cycle), `crystallize.go`, `crystal_c.go` and
`crystal_supply.go` (lane crafting-clan): rule `recipe` (learning recipe scrolls), rule `craft` (the cycle: check,
plan, withdraw under the board's lease, make, deposit, crystallize), rule `announce` (the queue of lines that answer
craft orders), the craft orders, `CrafterStatus`, the crystallizing and the crystal supply C and D. The entry is
`internal/brain/feature_crafting.go` (below); the clan member is `docs/new-brain/clan.md`.

What stays in botclient, shared by both brains: the craft board and its leases (`craftboard.go`: `CraftBoard`,
`CraftOrder`, `CrafterEntry`), the persona's `CrafterPolicy` with the crafter line and the trainer tables, the
policy and result types (`RecipePolicy`, `RecipeBook`, `LearnResult`, `CraftFailure`), the exported status types
(`CrafterStatus`, `CraftCycleEnd`, `CraftOutcome`), the command grammar (`parseCraft`) and the indexes the travel
map builds (`indexCraftItems`, `indexProductNames`). `surface_crafting.go` adds the wrappers the package needs
(below).

## What is the same

Rule names and attribution (`announce`, `recipe`, `craft`), every constant (the 5 s reply waits, `learnRetry`
10 s, the 250 ms craft jitter over `CraftGap`, the 10 min phase deadline, the 50 % weight guard, the 60 s
`openGap` floor on a check), the cycle's phases and their names (`idle`, `look`, `withdraw`, `make`, `deposit`:
the status shows them), the planner's input, the order claims and fills (#577, #688), the breaker and its hold
(kept in the Bot's link across sessions, #233), the order grammar's answers word for word, the one-answer-per-line
queue with its cap, the draws from the brain's rng (one `Between` in `CraftSent`, one in `endCycle` only when
`CheckJitter > 0`, one `React` per placed order). The present white-box tests of the ported code are re-pinned in
the package against the same numbers (Tests, below).

## One value, three rows

`*crafting.Crafting` holds the cycle, the learn attempt and the announce queue, because they read each other: the
recipe row waits on the craft row's book open (`bookPending`) and the craft row waits on the attempt's
(`opening`, `waitUntil`). The recipe row runs on `on()` alone, as `ruleRecipe` ran with no crafter's cycle (a
fighter learning scrolls by `Persona.Recipes.Learn`); the craft row, the order hooks and the status need
`Plays()` (`view.Crafting`).

## What replaces each upward call (docs/new-brain.md section 5)

| Present call | New |
| --- | --- |
| `b.wh.running`, `b.wh.status` | `Deps.Running`, `Deps.Clan` (the warehouse's `Running`, `Clan`); funcs, not the package, so the cycle's tests script the errand |
| `b.warehouseWant` (crafter half) | `Want(now) (Request, owns)`: owns in every phase but idle, even with an empty request (asked, or waiting for the lease), so `Persona.Warehouse.Want` never starts a request inside a cycle (`warehouse/start.go` `want`) |
| `b.askAuthority` | `Deps.Ask` (orders' `Ask`) |
| `b.wakeBy(now.Add(b.reactDelay()))` | `Deps.React` (the same func orders take) |
| `b.between` | `Deps.Between` (the kernel's, one draw whatever the bounds) |
| `b.resting = true` | `Deps.Keep` (rest's `Keep`; `rest` is not on crafting's import list, docs/new-brain.md section 1, so a func) |
| `b.pace.Allow(GateChat, now)` | `Deps.Allow(a, now)` (as orders': `b.pace.Allow(a.Gate(), now)`) |
| `b.cfg.chat.full/count`, `b.cfg.markers`, `b.cfg.link.crafter` | `ChatLog.Full/Count`, `Cfg.Markers()`, `Cfg.Link().Crafter()/SetCrafter` with `CraftEnded` (surface) |
| `b.craftStock`, `b.carriedLoose`, `b.crafting()` | `view.CraftStock`, `view.CarriedLoose`, `view.Crafting` |
| `b.shotGradesNow` (crafting -> clan) | `Hooks.ShotGrades` (clan's: it reads the shot table of `clanmember.go`). The brief named `view.MemberShotGrades`; that is the members' read of the board, a different function |
| `b.workshopLearn` (crafting -> workshop) | `Hooks.WorkshopLearn` |
| `b.workshopReplan`, `tripWorkshopCraft`, `endWorkshopCraft` | `Hooks.OwnReplan`, `OwnTrip`, `OwnEnd`, called while `own` is set |
| `crystalsDue`, `crystalLeftovers`, `crystalTargets`, `notePoolGear`, `planCrystallize`, `crystallizeNext`, `crystallizeSent`, `crystal.want/rows/stopped` | `crystal.go`, see Seams |

## Hooks, with the off answers

| Hook | Set by | Off |
| --- | --- | --- |
| `WorkshopLearn(last LearnResult) int32` | workshop | 0, no scroll |
| `OwnReplan(now)`, `OwnTrip(now)`, `OwnEnd()` | workshop | nothing |
| `ShotGrades(in craftplan.Input) []int` | clan | none |

Every exported method is safe on a nil receiver and answers as a feature that is off (`nil_test.go` calls each
with zero arguments, and `TestOffReceivers` holds a value with no world off too).

## Seams the next lanes fill

**The crystallizing** (`crystal.go`, crafting-clan) replaced the seam file with the port of `crystallize.go`. The
cycle still calls it from six places under the names the seam had (`planCrystallize`, `crystalsDue`,
`crystalLeftovers`, `crystalTargets`, `notePoolGear`, `crystallizeNext`, `crystallizeSent`, and `crystalStep` with
`want`, `rows()` and `stopped`), and its code calls back into `phase` and `plan`, so it is methods of the cycle, not
a `Hooks` field. The system messages of a crystallize (562 level too low, 1258 crystallized) are `CrystallizeMessage`
(handler `crystallize`). The request is `RequestCrystallizeItem` with count 1 (the server drops a count <= 0
silently); it shares the craft gate (`CraftGap` and the jitter) with crafts, so it is bound by the same limit and
adds no sender of its own.

**The crystal supply** (`crystal_c.go`, `crystal_supply.go`): the exports the other features read. `CrystalGearWants`
(the needs provider `crafting`, below), `CrystalExchange` and `BatchGear` (the multisell's C batch: `CrystalBatch`; the gear errand wears no batch sword
but the one held to fall back to once no weapon is worn, #1707, `multisell.md`),
`GearWork`, `BuyGear`, `DGear`, `Released`, `CrystalDShort`, `NoteBuy` (the shop's buy note) and `NoteShopGear`.
What they read of the workshop and the store (the workshop's keep sets, `loot`, `worth`, `unwanted`, the aged and
bought marks, the buy list) is `Hooks.Workshop` (`WorkshopReads`, a struct of funcs); the workshop and store lanes
set it. **Off, it answers as a bot with no workshop**: no keep set, no store, nothing aged or bought. The new `Deps`
fields are `Private` (the warehouse's private-store status), `Planned` and `Refused` (the multisell's planned
offer and refused sources), `KeepsFallback` (the multisell's: the weapon gear holds to fall back to, which the
Crystal C batch does not count as a sword carried and `crystalCDue` does not count as Crystal C to come, #1704,
`multisell.md`; nil: none) and `Floor` (the shop's floor at `TierWorkshop`).

**What is not ported.** `stampProducts` and `noteBought` write the workshop's and the store's marks (aged, bought,
product seen): they belong to those ports, which use `DGear`. `NoteShopGear` is a method here whose event handler is the workshop's
(`feature_workshop.go`: the handler `noteShopGear`); `stampProducts` and `noteBought` are the workshop's
`StampProducts` and `MarkBought`, called by the store's sessions.

**The workshop's own cycle.** `cycle.own` and its branches (the replan, the weight guard and the overload end the
step with no deposit, the trip, the end, no clan-made count) are ported as they are and called through the three
`Own*` hooks. Nothing here sets `own`: the workshop's port adds its starter (`workshopCraft`'s reset of the
cycle) and the exports it needs (`current`, `next`, `openBook`, `bookPending`). `own_test.go` sets it by hand.

**`craftAside`** (party loot's, `partyloot.go:689`) is not set: `warehouse.Hooks.CraftAside` stays off for
trade-handover, which owns the state it reads (#1162).

## The entry (`feature_crafting.go`)

The place `crafting` (after `market`, before `clan`), `FeatureCrafting`, the tag `crafting`. A value
`valueOf(b, "crafting", ...)` with the deps above, and:

- rows: `announce`, `recipe` and `craft`; the **stop** of row `craft` (`c.Stop`, which gives the board back; a lease
  the brain kept would block the clan's other crafters) comes from the entry's `always` part, which supplies stops
  only: the present brain's `Run` runs every row's stop for every persona, so a persona without the feature still
  gives the board back;
- handlers: `recipe` for `SystemMessage` and `RecipeBookItemList`, `craft` for `SystemMessage` and
  `RecipeItemMakeInfo`, and `crystallize` for `SystemMessage` (`events.go` reserves the three names in that
  order);
- send hooks: `announceSent` (ActAnswer, ActAnnounce), `learnSent` (ActRecipeBook, ActUseItem), and `craftSent` for
  every kind with `supplySentEvery`;
- the session start (`b.starts`), and the errand `craft` (`Errand()`: active while the cycle is busy, a town errand,
  no visits, `Drop` does nothing). The present `errandRunning` counted `craft.phase != idle`; `errandOrder` has `craft`
  as `errandCounted` (`internal/brain/errands.go`);
- the needs provider `crafting` for `CrystalGearWants`: its Layer is the index of `market` minus one, so its wants
  come before the workshop's ore (#981), tier `TierWorkshop`;
- the hooks of the packages below: `orders.Hooks.CraftOrder/HeardCraft/HeardClan`, `status.Hooks.Crafter`,
  `warehouse.Hooks.Crafting/CrafterWant`, `shop.Hooks.NoteBuy` and `multisell.Hooks.CrystalBatch`.

Every hook this feature owns is set. Not set, because their owners are not on the new brain: the workshop's calls
into the cycle (`WorkshopLearn`, `OwnReplan/OwnTrip/OwnEnd`) and `Hooks.Workshop`, which stay off.

## Specs

Registered (`spec_brains_crafting_test.go`, 32 specs, and the 6 of `spec_brains_clan_test.go`): the specs of the
cycle, the orders, the recipes, the crystallizing (`TestSpecCrafterCrystallizes`,
`TestSpecCrafterCrystallizeTooLow`, `TestSpecCrafterPublishesShotGrades` with the clan's entry), the errand specs
that carry `craft` (`TestSpecErrandPartyInvitationCraft`, `TestSpecErrandStatusCraft`,
`TestSpecErrandTradeRequestCraft`) and `TestSpecRestCrafter`. `TestSpecRestPartyCraftRest` was built on the present
brain only: its harness now builds on both (`newSpecBuilt`, the new brain through `brain.NewPartial` and the
`KeepRest` seam in `step.go`), its assertions unchanged.

**Retagged:** the seven party-loot specs that play a craft while a hand-over is pending
(`PartyLootLeavesCraftingForWorkshop`, `HandsOverToWorkshop`, `GiverCancels`, `GiverCloses`,
`AsideAfterFailedHandOver`, `HandOverFails`, `AsideIsNotSold`) carry `fares` in their Features line: they need the
party's `craftAside` and fares hooks, which the party-fares lane writes. Assertions are untouched.

**Waiting**, because they also carry a tag of a feature that is not on the new brain (`workshop`, `market`,
`store`, `valuables`): `TestSpecCrafterCrystalCExchange`, `CrafterCrystalCBuysSwords`, `CrafterCrystalCNone`,
`CrafterCrystalDBoots` (workshop), `TestSpecSwitchFeatureOff`, `TestSpecHandoverCrafterRegisters`,
`TestSpecPartyLootPostsTheKeptOre`, `PartyLootBoardHandOverTrade`, `PartyLootBoardHandOverCancels`,
`PartyLootBoardPostLapses`, `PartyLootWorkshopClaimsCraftHandOver`, `PartyLootWorkshopTakesCraftHandOver`,
`TestSpecStatusLater`, `TestSpecSessionReleasesAtEachEnd`, `SessionRunReleasesBeforeItReturns`.

## Declared differences

- A persona with crafting but no clan member publishes no shot grades (`ShotGrades` is clan's hook; no preset has
  that combination).
- The crystal supply reads the workshop and the store through `Hooks.Workshop`, off until those ports set it; the
  present brain read their live state. Every spec that plays it carries the `workshop` tag and waits.
- A nil chat log queues no order line; the present brain would panic (`cfg.chat` is never nil there).
- The announce row reads the gate from the queued action (`a.Gate()`, `GateChat` for both kinds), the same bucket.
- The leader's other commands (`follow`, `stay`, `logout`) stay GM-only: that is orders' `Heard`, which sends only
  a craft order to the crafting hooks; `TestBrainCraftOrderLeaderOtherCommands` has no counterpart here.
- `orders'` command reply slot is not shared with the order lines (the present brain's test of the reply that an
  answer does not replace is orders').
- The message ids (24, 404, 719, 840, 851, 853, 854, 894, 1061, 1124, 1135), `openGap`, the 5 s waits and
  `chatMaxText` are second copies of botclient's and the warehouse's, as the other packages keep theirs; the
  `ownSupply` rule is a second copy of `view`'s unexported one.

## Tests

`cycle_test.go` plays the full cycle against a scripted errand (the check's look, the plan, the lease gate,
the withdrawal, five crafts at least `CraftGap` apart, the deposit, the next check `CheckEvery` later), each
answer to a craft, both breakers, the refusals, the weight guard, the overload test, the idle end at
`ReturnEvery`, the aborts, an order's claim and delivery and the lease renewal; `deposit_test.go` the carried and
clan-made orders (#577, #688); `order_test.go` who may order, the answers and the line queue; `recipe_test.go` the
learn attempts, the craft row's book opens (#652), `craftFailure` and the craft gate; `status_test.go` the status,
the reconnect and `Stop`; `own_test.go` the workshop's hooks; `nil_test.go` the off answers.
What the scripted errand does not pin is the errand's own timing (`MinOpenGap` between opens, the keeper's pages):
that is the warehouse package's, and crafting-clan's registered specs play it end to end on the new brain.
`crystal_test.go` pins the crystallizing (the plan, the pool gear, the sends and the answers) and
`crystal_supply_test.go` the supply C and D, off and on; `feature_crafting_test.go` the entry and the needs provider.
`surface_crafting_test.go` holds the wrappers. The present white-box tests of the ported code stay where they
are, green, until the present brain is retired.

## Rewrite rate

Present: `crafter.go` 720, `crafter_make.go` 373, `craftorder.go` 284, `recipe.go` 316 and `crafter_status.go` 154
lines (1847), of which about 390 stay in botclient (the persona's policy and trainer tables, the shared types, the
grammar and the indexes), plus `crystallize.go` 378, `crystal_c.go` 145 and `crystal_supply.go` 330 (853). New
non-test, first lane: 1787 lines. This lane: `crystal.go` 250, `crystal_c.go` 152, `crystal_supply.go` 323,
`errand.go` 34 (759, 0.9 times the ported part: the workshop's reads are a struct of funcs and `stampProducts`
and `noteBought` are left to their owners), `feature_crafting.go` 128 and a 40-line growth of `surface_crafting.go`.

## The armor chain (#1574)

A workshop of the new brain with a C-grade armor recipe in its book (Mithril Boots, recipe 96) now
buys the Gemstone D at a spawned merchant: `market.planWorkshopWants` sends a merchant-sold lack of a
gear target to the shop errand's rows when nothing else of its chain lacks and the craft step would
make the piece with it (`view.SoldChain`), `workshop.stockRequest` treats that chain as covered after
the chains the stock covers whole, and `readyFirst` puts it ahead of dearer chains the workshop
cannot make (the boots are the 14th of 23 by value). The spec is `TestSpecArmorChainCrafts` (the purchase, the craft at the next town spell and the
listing), the live scenario `TestLiveArmorChainNewBrain`, the shipped datapack's plan
`TestPlanWorkshopBuysShippedBoots`. The present brain's `workshopOre` is not changed.

What stays open: Crystallize (skill 248) is in no persona's `LearnSkills`, so a workshop that was not
given it never buys D-grade gear for its Crystal D (#1579), and the inspect has no per-recipe figure (#1582). A
purchase made after the craft step is crafted in the same town spell (`craftAgain`, `docs/new-brain/workshop.md`).

## The intermediates of a chain (#1580, #1593)

An intermediate (Crafted Leather, recipe 41; High Grade Suede, 33; Metallic Fiber, Varnish of
Purity, Silver Mold, Blacksmith's Frame, Mithril Alloy) is a base lack of a gear recipe while its
own recipe is not in the book, and only a player's sell store gives it. `view.ChainScrolls` names
the scroll that would end the lack: for each learned target the market plans, the lack that is a
material of the gear recipe, or of an intermediate under it that the plan crafts (`Need.Steps`),
and that the planner, handed the book with the intermediate's
recipe added, no longer lacks (so the craft level, the success rate and the max MP are the
planner's own). Its value is the intermediate's reference price times the units the craft lacks
(8 Crafted Leather: 45,600), capped by `RecipeValueMax` as every scroll's (`recipeWorth`).
`market.planWorkshopWants` asks for one such scroll at a time, the dearest the workshop neither
carries nor stores, with room on its page and no drive recipe (`DriveBoard.Managed`: the drive
keeps one recipe a workshop for its own), and plans it ahead of the scrolls of the targets the
workshop has not begun; `wantPieces` posts it on the board, so the bots that sell scrolls to
workshops hunt it, and only while the book lacks the recipe (the plan is renewed by the market rule only,
so `wantPieces` checks the book itself). The scroll of an ungraded intermediate (no crystal grade, no
weapon or armor) is a sale scroll of the seller (`saleScroll`, `recipeindex.Index.Inters`) while another bot's want
on the board names it (`refreshInterScrolls`, read by the demand tick as `lootWants` is): the route,
the keep from the junk sale and the project's scroll sale at the want's price agree; the gear scrolls
keep `SellGrade`. With the recipe known the lacks are its materials (Cord, Leather, Coal), which
the demand ledger, the buy store and the hunt ask for as any base lack and the keep hook keeps,
and those with a recipe of their own (Cord 26, Leather 25, and Coarse Bone Powder 31 under the
suede) are asked for as scrolls the same way. Two levels and no deeper: the Steel of the Cord and
the like stay materials. Each level asks for one more recipe, a place on the book page and MP a
craft, for a lack worth less than the one above (the boots' Crafted Leather 45,600, its Leather
28,800, its Cord 10,400), and helps only under the two recipes over it.

The workshop's own hunt wants these scrolls too (`spots.huntChainScrolls`): every usable one of
every learned target, computed with the hunt's shortfall and cached with it, each at its value
capped by `RecipeValueMax`, by `HuntWeight`, less those it carries or stores. Unlike the plan it
asks nobody, so it is not held to one, and the chain scrolls are not in `spots.HuntScrolls`, whose
every entry the market posts. The hunt picks only spots that fit the level band, and the shipped
droppers of the Leather and Cord scrolls are level 6-20, so a C-grade workshop gets those from
sellers and the board rather than from its own hunt. A sell row for a surplus crafted
intermediate is left open (#1593).

The specs are `TestSpecArmorIntermediateScrollWanted`,
`TestSpecArmorIntermediateLearnsAndCrafts` and `TestSpecArmorChainDepthScrollWanted`, the plans
`TestPlanWorkshopWantsChain*`, the hunt `TestHuntChain*`.

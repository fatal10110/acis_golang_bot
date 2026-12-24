# The clan crafter on the new brain, without an entry

`internal/brain/crafting/` is the port of `internal/botclient/crafter.go`, `crafter_make.go`, `craftorder.go`,
`recipe.go` and `crafter_status.go` (#1164, lane craft-cycle): rule `recipe` (learning recipe scrolls), rule
`craft` (the cycle: check, plan, withdraw under the board's lease, make, deposit), rule `announce` (the queue of
lines that answer craft orders), the craft orders, and `CrafterStatus`. It has **no entry**: no
`feature_crafting.go`, no registered spec, no change to `rules.go` or `events.go`. The entry, the crystallizing
and the specs are the lane `crafting-clan`'s, which writes them against the names below.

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

**The crystallizing** (`crystal.go`, crafting-clan). The cycle calls it from six places, and its code calls back
into `phase` and `plan` (`crystallize.go:327-366`), which a `Hooks` field could not express without exporting the
cycle. `crystal.go` therefore holds the calls with the answers of a cycle that crystallizes nothing
(`planCrystallize`, `crystalsDue`, `crystalLeftovers`, `crystalTargets`, `notePoolGear`, `crystallizeNext`,
`crystallizeSent`, and `crystalStep` with `want`, `rows()` and `stopped`), under the names and signatures the
cycle calls. crafting-clan replaces the file with the port of `crystallize.go`, `crystal_c.go` and
`crystal_supply.go`; the cycle compiles and plays without it. No interface: one implementation.

**The workshop's own cycle.** `cycle.own` and its branches (the replan, the weight guard and the overload end the
step with no deposit, the trip, the end, no clan-made count) are ported as they are and called through the three
`Own*` hooks. Nothing here sets `own`: the workshop's port adds its starter (`workshopCraft`'s reset of the
cycle) and the exports it needs (`current`, `next`, `openBook`, `bookPending`). `own_test.go` sets it by hand.

**`craftAside`** (party loot's, `partyloot.go:689`) is not set: `warehouse.Hooks.CraftAside` stays off for
trade-handover, which owns the state it reads (#1162).

## What the entry (crafting-clan) writes

A value `valueOf(b, "crafting", ...)` with the deps above (the warehouse's `Running` and `Clan` methods are method
values on a possibly nil `*Warehouse`, which are safe), and:

- rows: `announce` (before `party`), `recipe` (karma), `craft` (`stop: c.Stop`, which gives the board back; a
  lease the brain kept would block the clan's other crafters);
- handlers: `recipe` for `SystemMessage` (`RecipeMessage`) and `RecipeBookItemList` (`RecipePage`), `craft` for
  `SystemMessage` (`CraftMessage`) and `RecipeItemMakeInfo` (`CraftMade`), in the kernel's order
  (`recipe`, `craft`, `crystallize`: `events.go` already reserves the names);
- send hooks: `announceSent` (ActAnswer, ActAnnounce: `AnnounceSent` pops the queue's head), `learnSent`
  (ActRecipeBook, ActUseItem: `LearnSent`), and `craftSent` for **every** kind with `supplySentEvery`
  (`CraftSent` renews the board's lease on each frame the withdrawal's errand sends, and notes a craft);
- the session start: `b.starts = append(b.starts, c.Start)` (the last cycle end and the breaker's hold come back
  from the link);
- the hooks of the packages below: `orders.Hooks.CraftOrder/HeardCraft/HeardClan` (`CraftOrder`, `HeardCraft`,
  `HeardClan`), `status.Hooks.Crafter` (`Status`), `warehouse.Hooks.Crafting` and `CrafterWant` (`Plays`,
  `Want`); valuables' busy check reads `Busy`.

No spec is registered in this change, since nothing plays the package: the 26 specs tagged `crafting` alone and
the mixed ones are crafting-clan's to register, with the retags and splits the crystal specs need
(`TestSpecCrafterCrystallizes`, `TestSpecCrafterCrystallizeTooLow`, `TestSpecCrafterPublishesShotGrades` need the
crystallizing). `TestBrainRegistration` passes unchanged.

## Declared differences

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
`surface_crafting_test.go` holds the wrappers. The present white-box tests of the ported code stay where they
are, green, until the present brain is retired.

## Rewrite rate

Present: `crafter.go` 720, `crafter_make.go` 373, `craftorder.go` 284, `recipe.go` 316 and `crafter_status.go` 154
lines (1847), of which about 390 stay in botclient (the persona's policy and trainer tables, the shared types, the
grammar and the indexes). New non-test: `cycle.go` 550, `make.go` 390, `order.go` 260, `recipe.go` 215,
`crafting.go` 214, `status.go` 78, `crystal.go` 47, `doc.go` 33 (1787), plus the 50-line `surface_crafting.go`.
About 1.2 times the lines of the ported part, the extra being the nil-safety, the hooks, the seams and the
docs. Tests: 2124 lines in the package.

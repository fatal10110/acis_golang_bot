# The recipe project and the recipe scroll sale (`internal/brain/project`)

Notes of the `project-port` lane (part of #1163, #1164 and #1332). `internal/brain/project` is the port of
`internal/botclient/project.go`, `project_priority.go` and `scrollsale.go` (1,266 lines; the new package is 1,316
non-test lines, with 111 lines of exports in four packages, a 39-line surface and a 105-line entry), the recipe project
(`ProjectPolicy`, `docs/crafter-market.md` section 7) and its scroll sale (#903, #920, #1003, #1005). It is a port, not a
redesign: the log lines, the verdict order, the timings and every limit are the present brain's. The project has no rule
row, so no rule name is touched.

A bot that is no crafter and carries a recipe scroll whose product interests it opens a project: it keeps the scroll and
the base materials of the chain, deposits them in its private warehouse on each town visit, and completes the project by
withdrawing the stock to a workshop (the market's order, or the trade's hand-over of the scroll), or, a clan member with a
clan crafter on the board, by depositing it to the clan warehouse (M9). The bot that sells its graded scrolls
(`ProjectPolicy.SellScrolls`) posts them to the workshops of a board town and takes a supply trip to another town for one.

## The entry

`feature_project.go`: the place `project` (after `workshop`, before `store`), `FeatureRecipeProject`, the tag `project`.
No row and no errand. It supplies:

- the call before the first rule `projectTick` (`Project.Tick`: the play time, the end of a project that aged out, was
  outgrown or lost its scroll, and the start of one from the carried scrolls);
- the handlers `projectArrival` (the derived `TownArrived`: the project's private request is due) and `projectUnlinked`
  (the derived `ProjectUnlinked`, which the warehouse emits after a keeper whose pages link no private warehouse: the next
  keeper at once);
- the needs provider `project` (`Wants`: the project tier's lacks; `Keeps`).

It sets every hook the project owns, each set when the feature is on and unset with it off (held by
`TestProjectEntry`, #1446):

| package | hooks |
| --- | --- |
| market | `ProjectOpen`, `ProjectWorkshopOrder`, `ProjectKeepSet`, `ProjectLacks`, `ProjectShare`, `Unsaved`, `ProjectMore`, `EndProject`, `ProjectUnits` |
| shop | `Unsaved` |
| trade | `ProjectsOn`, `ProjectRecipe`, `ProjectScroll`, `ProjectComplete`, `ProjectOrderable`, `HandoverOrder`, `PostScrollSale` |
| clan | `ProjectRows`, `ProjectTo`, `ProjectOpen` (an adapter: the clan reads the recipe only) |
| trip | `SaleTown` |
| warehouse | `QueueProject` |
| orders | `AbandonProject` |
| status | `Project` |
| inspect | `Project` |
| spots | `ProjectHunt` |
| valuables | `ProjectKeeps` |

The trade's `BuysScroll` is not set here: it reads the workshop's own state and belongs to the workshop's port
(`workshop-port`). Until the workshop lands, a project's scroll sale names workshops of other bots only.

## The Bot's book, and what dies with the session

The open project and the recipes abandoned in this process are the Bot's (`botclient.ProjectBook`, the present
`projectBook`): the Bot outlives a session, restores the project from its config and publishes it between sessions
(`Bot.publish`). The package works on that value through `surface_project.go` (names and accessors, no logic of their own;
PQ11). A brain given no book (a `BrainConfig` built outside a `Bot`) makes one with `NewProjectBook` and keeps it in its
own configuration, as `wireValuables` does. What dies with the session is the package's: the keep set, the verdicts and
when they were judged, the plan (which workshop covers which step, what the chain lacks), the due request, whether steps
are still due (`more`), and what a clan deposit moved (`clanMoved`).

## Reads and the order of the layers

The project reads market (`Board`, `StoredOf`, `StepShares`, `ChainStock`, `SaleScroll`, `KnownWorkshops`), trade
(`BoardTown`, `Hand`, `HandoverHanded`, `DropHandover`), warehouse (`Running`, `Private`, `Queue`), gear, shop, clan, trip,
spots, party and shots, all peeked and nil when off. The market already owns the recipe book, the stored stock and the
sale scroll test; the project keeps its own `recipeScrolls` (scroll to recipes) for its two readers.

Exports added to packages below (names only, each nil-safe and off by `on()`):

- gear: `ProjectBeats(product)`, `SlotOfTemplate(id)` (the project's gear beats and the slot it saves);
- market: `ItemSaleOn`, `SaleItems`, `ItemBuyers`, `MerchantPays` (the customer sale's reads that the sale town counts);
- trade: `HandoverTarget(town, inv, stock, now)`;
- clan: `DepositProject()` (the recipe the visit asked to deposit, set in `want` and read inside `ProjectTo`) and
  `MemberDue()` (the project's withdrawal ended; the member's deposit carries the stock).

## Decisions and declared differences

1. **`BuysScroll` is the workshop's.** See above.
2. **`Open()` is not gated by `On()`.** The present `endOrders`, the status and the clan use the open project whatever the
   option says. With the option off but a kept project in the book, the market's `saleScroll` excludes that project's
   scroll, where the present `projectScroll()` is gated: the kept project's scroll stays.
3. **The sale depends on the market.** `PostScrollSale` and `SaleTown` read the board through the market (`Board`,
   `Market.SaleScroll`); with the market off there is none. The scroll sale is gated by `view.ScrollSaleOn`, not by
   `ProjectsOn`: `SellScrolls` works with the project off.
4. **A project needs the market to complete.** `StoredOf`, `StepShares` and `ChainStock` are the market's, so a persona
   with the project and without the market never completes. No preset has that combination.
5. **No `Hooks` type.** Nothing above the project (the store) reads anything of it.
6. **Constants copied.** `warehouseFee` 30, `warehouseMaxRows` 80 and `replan` 30 s are the present values, copied beside
   their readers as the warehouse's own are.
7. **The needs.** The project tier's wants come from `Lacks(true)` (the lacks a spawned merchant sells) and the keeps from
   `Keeps`, as `budget.go` has them: no `Ingredient` flag.
8. **`PostScrollSale` checks the option before it reads the trade.** The present code reads `h.Post` first; a nil project
   must answer false (found by the nil test), so the order is the other way. The answer is the same.

## Pacing and ownership

The project sends nothing itself and starts no goroutine. Every frame it causes is another errand's, under that errand's
limit: the warehouse's (one open per `MinOpenGap`, one request per open, links through the bypass gate), the trade's (one
trade request per claim, one add and one confirm per side), the supply trip's and the gatekeeper trip's (their gap,
`Travel.Gap`, `MaxPrice`). The brain's goroutine owns the `Project` value and runs every hook.

## Specs registered

`TestSpecProjectAbandoned`, `Deposits`, `MaxAge`, `Outgrown`, `Played`, `Replace`, `Restored`, `ScrollLost`, `Start`,
`Withdraws`; `TestSpecScrollSalePostWaits`, `Posts`, `Trade`, `TradeCancels`, `Want`; `TestSpecShopKeepsForRecipes`. They
pass unchanged. `projectLogged` (a builder of `spec_project_test.go`) takes the new brain's `newLogged` shape under
`onNewBrain`, as the other spec builders do; the assertions are untouched. `TestSpecInspection` (tags inspect, kernel,
valuables, workshop, project) and `TestSpecSwitchFeatureOff` carry the `workshop` tag, which is not on main: the lane that
lands second registers them. `TestSpecInspection`'s builder is moved to `newSpecBuilt(specPlain)` so it is ready.

## Tests and the mutation pass

The package's tests build a real shop, warehouse, gear, market and trade under the project (`harness_test.go`); the clan,
the trip, the status and the shots are real where a test names them. They pin each branch of `Tick`, the keeps, the
completion, the queue, the clan rows and deposit, the plan, the lacks, the sale and the sale town. `nil_test.go` calls
every exported method on a nil project (it found the one dereference `PostScrollSale` had). `feature_project_test.go`
holds every hook the entry sets (set with the feature on, unset with it off; #1446). The new exports of gear, market,
trade and clan are pinned from the project's tests; their packages' own nil tests call them on nil.

The mutation pass broke 206 branches one at a time (a condition forced, a clause removed, an operand changed) and ran
the package's tests: 172 are killed. The 34 left are of two kinds.

- Equivalent, the same observable behavior: the `cur = score{}` after a project ended in `Tick` (the next candidate is
  taken at `best == 0` whatever `cur` is); the `Dropped` and `id == best` guards, each alone (a recipe that ranks equal does
  not replace itself); `Exhausted` in `margin`, `need` and `plan` (the planner's work bound the cast never reaches);
  `Keeps` and `Complete` re-checking what `keepSet` and `need` answer anyway; `ClanRows` with no rows and the clan tally
  counted (the stepping flag already holds them); `Queue`'s keeper test and the row cap (the warehouse refuses the same
  request and caps its rows itself); `ClanTo`'s `st == 0` (an open project has a recipe); `Lacks`' `planFor == 0`;
  the market's own `scrollSaleOn` that `scrollSaleOn` repeats; `PostScrollSale`'s `BoardTown` answer (no town, no
  owners); `SaleTown`'s early return and its home-town skip; the workshop plan's manufacture and seen-workshop tests
  (the known workshops hold the same rows); the own listing and other-town listing tests of `saleOwners` (the second
  pass tests them again); the want's town test; and `HandoverOrder`'s `Item() == 0` (a hand-over with items is built
  from unexported rows).
- Gates no unit test reaches yet, #1525: `Queue`'s `Ahead`, `Shop.Active`, `SupplyTrip.Preparing`, `atSpot` and the
  valuables' fees, the empty withdrawal's return, and the party's `CraftAside` in `saleScrolls`. They are ports; the present
  brain's tests pin them.

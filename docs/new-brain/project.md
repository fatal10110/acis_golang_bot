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
| market | `ProjectOpen`, `ProjectOn`, `ProjectWorkshopOrder`, `ProjectKeepSet`, `ProjectLacks`, `ProjectShare`, `Unsaved`, `ProjectMore`, `EndProject`, `ProjectUnits` |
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
(`workshop-port`, landed).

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
sale scroll test; market and project read the scroll table (scroll to recipes) and the recipe id list from
`internal/brain/recipeindex`, one read-only index a process (#1733), not a copy a bot; the workshop, the clan member
and the loot read its scroll table too. The market's intermediates' scrolls (`Inters`, #1580) are of the same index.

Exports added to packages below (names only, each nil-safe and off by `on()`):

- gear: `ProjectBeats(product)`, `SlotOfTemplate(id)` (the project's gear beats and the slot it saves);
- market: `ItemSaleOn`, `SaleItems`, `ItemBuyers`, `MerchantPays` (the customer sale's reads that the sale town counts);
- trade: `HandoverTarget(town, inv, stock, now)`;
- clan: `DepositProject()` (the recipe the visit asked to deposit, set in `want` and read inside `ProjectTo`) and
  `MemberDue()` (the project's withdrawal ended; the member's deposit carries the stock).

## Decisions and declared differences

1. **`BuysScroll` is the workshop's.** See above.
2. **`Open()` is not gated by `On()`, the market's reads of the scroll and the chain are.** The present `endOrders`,
   the status and the clan use the open project whatever the option says, and so does `Open()` (the market's `ProjectOpen`:
   its completion, its end and its next request). The present `projectScroll()` and `projectChain()` are gated by
   `projectsOn()`: with the option off and a project kept in the book from an earlier session, its scroll is a sale scroll
   (it goes to a workshop with the others) and its chain is the customer's to withdraw. The market's `projectScroll` and
   `projectChain` read the new hook `ProjectOn` (the entry sets it to `Project.On`) for that, and `TestKeptProjectOptionOff`,
   `TestSaleScroll` and `TestQueueChainKeptProject` hold both answers. (The first draft of this note said the kept
   project's scroll stays kept: it did not, a review found it.)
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
9. **`saleTown` serves two features, and the market holds one loop** (#1163). The present `saleTown` serves the scroll sale
   and the customer item sale (DH6, `Market.ItemSaleOn`: a board and a travel map, no project needed) for any bot. Here the
   loop over the board's towns (karma, the trip's start, the gear floor, the cheapest fare, the own town that already
   buys) is `Market.SaleTownWith`, and the market's own `Market.SaleTown` is it with the item half alone: the market's
   entry sets it as the trip's `Hooks.SaleTown`, so `hunter-market` with `-workshops 1 -brain new` (a board, no project)
   has its goal town for a found item sale. This entry's `Project.SaleTown` gives the loop the scrolls' half as its town
   test (`scrollSale`: the workshops that may buy, at the price over the fare) and replaces the market's hook, as the
   entry sits above the market; with both halves the town is the present one. The declared difference this decision was
   is gone. `TestSaleTown`, `TestSaleTownCheapest` and `TestSaleTownWith` of the market and the project's `TestSaleTown`
   hold both halves.
8. **`PostScrollSale` checks the option before it reads the trade.** The present code reads `h.Post` first; a nil project
   must answer false (found by the nil test), so the order is the other way. The answer is the same.

10. **The scroll sale of the wanted (#1551, part of #1548; new brain only).** What a workshop wants and does not know goes
    first, wherever the scroll lies:
    - *Order (`offers`).* The carried sale scrolls some workshop of the town may buy (`saleOwners`: it holds no recipe of
      the scroll) go wanted first (`saleOffer.wanted`: a want of a named owner is on the board), the highest want's price
      first, then the order of today (a shot recipe's, then the lowest template). The price is the want's, as before. A
      scroll no workshop wants, or one every workshop knows (its want has no owner left), goes as it did: the order is
      `saleScrolls`' alone (`TestSaleScrolls` is unchanged) and the scroll the merchant's or the player's way.
    - *Several a visit (`again`, `offered`).* The trade's `Run.Post` arms the visit's first post; the project then keeps
      `again` until the visit's posts end: each scroll is offered once a visit, and the next goes once the post before is
      gone (sold, expired, or refused). At most `saleVisitPosts` (3) a visit, since a post waits its window
      (`HandoverPostTTL`, `SaleRosterTTL`) with the customer in town; the cap is the project's own and no limit of the
      server's. The visit's posts also share one wait (#1610, below). `Arrived` starts a visit over; a bot out of a board town loses `again`. The trade's own
      `Run.Post` is not re-armed, so the craft, project and item-sale posts are as before. Pacing is the hand-over's: one
      trade request a claim.
    - *The workshop's one claim (`busyOwners`, the trade's `endSale`).* A workshop holds one claim, and the board keeps the
      entry (`Done`) until its claim's end (10 min), longer than a post waits (5 min). So a workshop forgets a sale claim once
      its registration is over (`Forced`), and the customer's next scroll of the visit, posted at once, is claimed. After the
      visit's first post a workshop that holds a claimed or ready entry (a refused request, or the customer left, leaves it so)
      is named by no post, and a scroll no free workshop takes is not spent as offered: the visit's posts end and a next
      visit offers it. The first post names every workshop as before.
    - *The slot (`saleTick`).* A scroll sale whose trade request was refused or unanswered keeps `Run.ID` until the board's
      entry expires (the trade's `Failed`); `Tick` drops it (`Trade.DropHandover`, which ends the found want claim as an
      expiry does) so the next scroll posts. Only a scroll sale of the customer's (`Sale != 0`, not `Sells`, no `Rows`) is
      dropped; the entry is left to expire, and a failed one is claimed already, so no other workshop takes it. The
      registry has no cancel and gets none (the pause).
    - *One wait a visit (#1610, `visitEnd`).* The visit waits on its sale posts one roster window (`saleVisitWait`,
      `SaleRosterTTL`, 20 min) from the first: a later post waits its own window or what is left, whichever is shorter,
      and none is made with less than `HandoverPostTTL` left. So an unclaimed first post that names a roster workshop ends
      the visit's posts, where three held a hunter in town up to 60 min. A scroll not posted is not remembered: a next
      visit offers it. The craft, project and item-sale posts are one a visit and unchanged.
    - *The unclaimed post is remembered (#1610, `salememory.go`).* A sale post gone from the board with no claim, its
      scroll still carried, is remembered for each workshop it named, past the visit, for `saleRemember` (1 h, a
      workshop's longest hunting spell): the post's town, the workshop's want of the scroll and whether it was listed
      there. `offer` names that workshop for the scroll in that town again only once its want is new or higher, it has a
      listing where it had none, or the hour passed. A workshop with no listing named on a window the visit's wait cut
      under `SaleRosterTTL` is not remembered: it may not have had the time to come. A workshop the post did not name is
      not withheld, so the next post may name it alone, and once every workshop that wants the scroll is withheld, the
      ones that do not want it are named at the reference price. `offers`, `saleRows` (no withdrawal of a withheld scroll) and `SaleTown` read `offer`, so a
      supply trip already due may take a scroll withheld at home to another town's workshops. `refreshWanted` does not:
      a withheld wanted scroll stays `Wanted`, so it is no valuable. A post that was claimed is not remembered, whatever
      became of the claim. Nor is one the seller took off the board itself (it died or left the town, #1658): its workshops
      had no whole window to claim it, and only a post that ran out, the slot still holding it, counts. The memory is
      the session's (`Project`), so a reconnect forgets it.
    - *A workshop that cannot come (#1610).* A listing carries no book, so `saleOwners` named a workshop with a sell or buy
      store open for a recipe it knows; its roster entry's book now keeps it off every post, listed or not. A post still
      unclaimed whose named workshops all carry the scroll, had it refused or know its recipe by now is dropped
      (`DropHandover("no buyer")`), so the next scroll posts at once; the board keeps the entry to its end, which none of
      them claims. Until then no sale of that recipe is offered (`entryHeld`): the registry would give the new post the
      old entry's id, with its price, town and window.
      A party or the supply trip's gap is no reason not to wait: the `workshop` rule runs ahead of the follow
      rows, so a party member's hunting spell is cut as any other's and the town call then releases it, and the gap
      (10 min) is half the roster window. The present brain has none of the three rules; the listing fault is fixed there
      too (#1611).
    - *No valuable (`Wanted`, valuables' `Hooks.SaleWanted`).* A scroll a workshop of any town of the board wants, that the
      bot sells (`Market.SaleScroll`), is no valuable, carried or stored (`row`). Carried, the market's `Keeps` held it
      already (a sale scroll is kept for its sale); the stored row had no such test, so a wanted scroll in the private
      warehouse no longer counts as a stored valuable (the round's ledger and ads). The set is read off the board at most
      each `wantedEvery` (1 s) in `Tick`, ahead of the valuables' decision, and held for the hook, which has no clock; it
      is worked out for the recipe scrolls the bot holds, carried or stored (`heldScrolls`), only, so a bot holding none
      reads nothing off the board. A reading made of what the last one was made of is not worked out again (#1613):
      the board view's version (every want, listing and roster entry), the held scrolls the bot may sell (the bag, the
      warehouse, `SaleScroll`, `CraftAside`), the bot's object id and the room of each recipe page (`view.BookRoom`,
      which says whose book is full). The board is read either way, at the same times, as the read takes its sell
      listings into the market's cache (`market.md`, "What did not change is not taken again"). A live board's version
      mostly moves between two readings, so a reading that is worked out reads no want but the held scrolls': the view
      carries each item's want owners, built with it and shared by every brain (`MarketView.WantOwners`). Whether an item
      of the bag or the warehouse is a recipe scroll is one bit of a set the process builds once
      (`recipeindex.Index.ScrollSet`); the held scrolls are still read off the bag and the warehouse each time, so a
      change there needs no notice. The reading asks only the workshops that want a held scroll (`ownersAmong`), and
      which recipe pages of a roster
      entry's book are full is counted once, until the book or the room changes (`bookFull`). A workshop of the new brain with a full
      book is named all the same for a scroll its entry does not skip: it deletes a recipe for it (`shut`, #1614,
      `workshop.md`).
    - *Out of the warehouse (`saleRows`, `Queue`).* At a town visit the project's own request (`SourceProject`, no second
      errand) withdraws one unit of each stored scroll that a workshop of any board town wants, the bot's own town's first,
      then the highest want's price (at most the visit's remaining posts), once a visit (`fetched`), as a request of its
      own before the project's (a request is a withdrawal or a deposit): the project's `due` stays set for the next open.
      Carried, a scroll wanted in another town only is taken there by the next supply trip's sale town (`SaleTown`) as a
      looted one is. When the request ends (`fetching`), `again` lets the carried scroll post although `Run.Post` was
      spent. A keeper that links no private warehouse (a freightman) ends the request: `Unlinked` asks it again of the next
      keeper (`saleReq`). A withdrawal counts as a hunt find in the market's `wantChecks` (the carried count rises), which
      the home run's find counts include. A scroll no workshop wants stays stored; so does one every workshop knows. The
      home run part of #1548's acceptance (the 12 stored Chain Mail Shirt recipes reach workshops) is not decided here.

11. **The hunt takes what only a find brings (#1640, part; new brain only).** `plan` hunts the chain's base materials it
    cannot buy (`view.Finds.Hunted`): those no list names, as the present brain, and those only the unspawned Sales Cat's
    list names that a monster drops or spoils (Crafted Leather and most base materials). One rule serves the market's want
    (#1575), the workshop's spot value (`Spots.HuntWants`) and this hunt. It moves what reads the hunt: the spot value at
    `ProjectHuntWeight` (the units a kill it expects times 1.5 times the reference price above the sell price), the loot's
    order (`LootWants`) and the units the market posts on the board (`Units`, `projectPieces`). A project's posted units
    are not in the bot's own `DemandWants`, so they add no lower spot to its claim. Its effect on the picks is measured in
    [demand hunts](../demand-hunts.md#what-the-found-only-rule-does-to-spot-picks-1640). The present brain's
    `projectPlan` still asks `cheapest` alone (PQ11).

## Pacing and ownership

The project sends nothing itself and starts no goroutine. Every frame it causes is another errand's, under that errand's
limit: the warehouse's (one open per `MinOpenGap`, one request per open, links through the bypass gate), the trade's (one
trade request per claim, one add and one confirm per side), the supply trip's and the gatekeeper trip's (their gap,
`Travel.Gap`, `MaxPrice`). The brain's goroutine owns the `Project` value and runs every hook.

## Specs registered

`TestSpecProjectAbandoned`, `Deposits`, `MaxAge`, `Outgrown`, `Played`, `Replace`, `Restored`, `ScrollLost`, `Start`,
`Withdraws`; `TestSpecScrollSalePostWaits`, `Posts`, `Trade`, `TradeCancels`, `Want`; `TestSpecScrollSaleRepeatWithheld`,
`VisitBound`, `KnowerNotNamed`, `NoBuyerLeft` (#1610, `spec_project_sale_repeat_test.go`); `TestSpecShopKeepsForRecipes`; and the
scroll sale of the wanted's (decision 10; each branches on `onNewBrain` where the present brain differs):
`TestSpecScrollSalesWantedFirst`, `Next`, `Refused`, `StoredWanted`, `StoredNoValuable`. They
pass unchanged. `projectLogged` (a builder of `spec_project_test.go`) takes the new brain's `newLogged` shape under
`onNewBrain`, as the other spec builders do; the assertions are untouched. `TestSpecInspection` (tags inspect, kernel,
valuables, workshop, project) and `TestSpecSwitchFeatureOff` carry the `workshop` tag; the workshop landed (#1524), so this PR
registers both. `TestSpecInspection`'s builder is moved to `newSpecBuilt(specPlain)`.

## Tests and the mutation pass

The package's tests build a real shop, warehouse, gear, market and trade under the project (`harness_test.go`); the
clan, the trip, the status and the shots are real where a test names them, and `queue_gates_test.go` builds the real shop
visit, supply trip, spots (on the split navigation), valuables and party the project's queue and sale gates read. They pin
each branch of `Tick`, the keeps, the completion, the queue and its gates, the clan rows and deposit, the plan, the lacks,
the sale and the sale town. `nil_test.go` calls every exported method on a nil project (it found the one dereference
`PostScrollSale` had). `feature_project_test.go` holds every hook the entry sets (set with the feature on, unset with it off;
#1446) and `feature_project_wire_test.go` what the entry does with them: the project is given the value each place holds
(`Project.Deps`), its tick plans and its wants and keeps reach the kernel's list, a town arrival and the warehouse's way back
reach the project, and the clan's hook answers the recipe. The new exports of gear, market, trade and clan are pinned from
the project's tests; their packages' own nil tests call them on nil.

The mutation pass broke 206 branches of the package one at a time (a condition forced, a clause removed, an operand
changed) and ran its tests, then about thirty more after the review (the entry's lines and each of its Deps, the market's
two gates, the queue and sale gates). Every one is killed but the list below (the list of killed ones is in the lane
worklog and the PR). Survivors:

- Equivalent, the same observable behavior: the `cur = score{}` after a project ended in `Tick` (the next candidate is
  taken at `best == 0` whatever `cur` is); the `id == best` guard alone (a recipe that ranks equal does not replace itself;
  the `Dropped` guard alone is killed by `TestTickDropped`); `Keeps` and `Complete` re-checking what `keepSet` and `need`
  answer anyway; `ClanRows` with no rows and the clan tally counted (the stepping flag already holds them); `Queue`'s
  keeper test and the row cap (the warehouse refuses the same request and caps its rows itself); `ClanTo`'s `st == 0` (an
  open project has a recipe); `Lacks`' `planFor == 0`; the market's own `scrollSaleOn` that `scrollSale` repeats;
  `SaleTown`'s early return and its home-town skip (the loop is `Market.SaleTownWith`'s now; so are the travel-map guard, which `ItemSaleOn` repeats, and `len(buyers) > 0`, which a price of 0 repeats); the workshop plan's manufacture and seen-workshop tests (the known
  workshops hold the same rows); the own-listing test of `saleOwners` (the second pass tests it again); and
  `HandoverOrder`'s `Item() == 0` (a hand-over with items is built from unexported rows). The empty withdrawal's `return` in
  `Queue` was equivalent (the warehouse refuses an empty request) and is removed; `TestQueueEmptyWithdrawal` holds the result.
- Killed after #1525: `Exhausted` in `margin`, `need` and `plan` (the planner's work bound). `TestExhaustedChain` builds a
  graph of seven levels, two 100 % recipes per item from three items of the level below (`craftplan`'s
  `TestBuildWorkBound` shape; five levels plan in some 22000 nodes, seven run out of the 200000), and reads it through
  the three sites beside the five-level graph that plans: `margin` has no answer and `Tick` ends the project, `need` and
  `covers` are false with everything carried, and `plan` hunts nothing though the exhausted plan lists a lack. Dropping
  `|| need.Exhausted` of each site fails its subtest.
- Killed after the review's first round (they were listed here as equivalent or deferred): `PostScrollSale`'s `BoardTown`
  answer (`outside every board town`), `workable`'s `Complete` (`TestQueueIncomplete`), the town tests of `saleOwners`'
  first pass and of `scrollSale`'s want (`a roster workshop whose listing is in another town` and its want), and the seven
  queue and sale gates `Ahead`, `Shop.Active`, `SupplyTrip.Preparing`, `atSpot`, the valuables' fees and `CraftAside`
  (`TestQueueGates`, `TestQueueValuablesFees`, `TestSaleScrollsAside`), each against the real package.

## The last missing feature (CI round 1)

The recipe project is the last feature the new brain lacked: `brain.Supports` now takes every preset of
the catalog (farmer, merchant, workshop and the rest). The tests of `cmd/bots` that held the refusal at
start with a real preset (`farmer`, `merchant`, `workshop`) now hold it with `withLackingPreset`
(`cmd/bots/brain_lacking_test.go`), a test-only preset whose persona names a feature bit no feature has;
the real presets are asserted accepted. `-brain` help and `docs/cli.md` say so, and that `-workshops 1 -brain new` is accepted (the workshop's own stores, manufacture, buy and products, open on the new brain since its store sessions landed, #1530, with the store switch off too, #1531). No default changes:
every preset still plays the present brain unless a flag says otherwise (#1165).

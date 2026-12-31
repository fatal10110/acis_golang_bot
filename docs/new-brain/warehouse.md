# The warehouse and the half-speed stash on the new brain

`internal/brain/warehouse/` is the port of `internal/botclient/warehouse.go` and
`weightstash.go` (#1161, #1446, #1449; NB10): rule `warehouse`, the handler `warehouse` (the
keeper's page, the two lists, the refusals, the inventory update), the handler `stashArrival` of
the derived event `TownArrived`, the sent hook `whSent`, and the request under way as a counted
town errand of the kernel's list. The entry is `internal/brain/feature_warehouse.go`, place
`warehouse`, tag `warehouse`.

## What is the same

Rule name and attribution, the frames byte for byte (`EncodeWarehouseRequest` with the opcodes
0x31 and 0x32, at most 80 rows, `DepositC`/`WithdrawC`/`DepositP` exact and `WithdrawP` a prefix),
the pacing (opens a minute apart, doubled per timeout up to 30 minutes, the deposit after its own
withdrawal at once, 5 s to answer, the fee of 30 a row, the hour's hold after a failed stash), the
give-up records (`Warehouse` at the steps `start`, `talk`, `page`, `link`, `list`, `request`), the
slot arithmetic, the refusal messages. The 14 warehouse specs, the four new stash specs and
`TestSpecSupplyCauseTownSpell` are registered for the new brain and pass unchanged on both.

## The keeper is not picked by `Visitor.Pick`

As the Newbie Guide's (`newbie.md`, "main design point"): the present `startWarehouse` has marks of
its own (shunned, `noClan`, `noPrivate`), a request `Anchor` and `Reach`, and the party's
`spawnWalk` gate. The package ports the loop (`Warehouse.pick`): the nearest usable keeper in
sight, else the nearest usable spawn the bot may walk to (`Visitor.SpawnWalk`), within the
persona's `Reach` for a clan request and within the request's `Reach` of its `Anchor` for a
private one. The visit is `errand.NewVisit(npc, at)`, whose approach finds the keeper in sight by
its own position.

## Hooks, and what each is for

What the warehouse reads of the features above it is `Hooks`, each field with its off answer in
its comment; the feature that owns it sets it in its own wire call
(`peek[*warehouse.Warehouse](b, "warehouse").Hooks()`). None is set yet: gear, project, crafting
and valuables are not on the new brain.

| Hook | Set by | Off |
| --- | --- | --- |
| `Upgrade`, `FallsBack`, `KeepsForSet`, `SpareSetPiece` | gear (`upgrade`, `fallsBack`, `keepsForSet`, `spareSetPiece`) | false |
| `Valuable`, `ValuableFees`, `MarkDeposited` | valuables | false, 0, nothing |
| `SaleScroll` | project (`saleScroll`) | false |
| `CraftAside` | crafting (`craftAside`) | false |
| `Crafting`, `CrafterWant` | crafting (`crafting`, `warehouseWant`'s crafter half) | false, none |
| `QueueProject`, `QueueChain`, `QueueSetFetch` | project, the chain, gear (`queueProject`, `queueChain`, `queueSetFetch`) | nothing |
| `Wanted`, `TakeBack`, `TookBack` | the market (`WantedForSale`, `TakeBack`, `TookBack`; "Wanted materials") | false, none, nothing |

The names are those of the functions the stash calls, not the shop's (`WearsNext` is `upgrade`
plus a gear-item test; `Upgrade` is the bare `upgrade`). They take the item, not a `Worn`: the
owner of the hook computes the worn set itself.

The three `Queue*` hooks keep the present order. `ruleWarehouse` calls `queueStash`, `queueProject`,
`queueChain` and `queueSetFetch` in that order on every decision, each only while no request runs,
and all four use the start-now `startPrivate`: the call order decides who starts when two want a
request. They are hooks called from `Rule` at the present position, not events, for that reason.

## Wanted materials (#1596)

A material a workshop asks for is not stored, and what was stored before is taken back out for the
customer sale ([demand hunts](../demand-hunts.md), "The customer sale"). The new brain only.

**Where it was stored.** After the night run of build ba0b716, 417 Crafted Leather (1894) lay in the
warehouses of 199 characters. Deposits are not logged, so this is read from the code, not observed:
the recipe project deposits every carried stack of its chain's materials at each town visit, and
nothing takes the leftovers out once the project ends or is replaced (203 recipes use 1894). The
half-speed stash leaves what the shop sells, the valuables' floor is above the material's price,
and a workshop stores only its own stock.

**Not stored.** A private deposit leaves a material carried while a workshop asks for it at more
than a merchant pays (`Wanted`), an open project's own material included: the project still keeps
it, and it is in the bag for a sale when the project ends. The keep for the buyer (`demand_keep`,
"How long it keeps" in [demand hunts](../demand-hunts.md)) does not run while the bot keeps the
material for its own use: it starts when the project lets go. With `demand_keep` 0 nothing is kept
for a buyer, so the deposit takes it as before. The weight and slot limits come
first: in the half-speed band or with a full bag (`view.BagFull`) every row goes in. So does a
valuable, which the bot never sells (D33).

**Taken back on a visit made anyway.** No source, trip or visit is added for it.

- A private request that looks at the warehouse (the session's first look, above all) withdraws in
  the same open: the list is a withdraw list already.
- A private deposit at a warehouse the bot knows, which holds such a material, opens the withdraw
  list first and deposits after it on the same keeper (one open and one request more; the errand's
  own pacing). It is asked once the deposit passed its checks, so a deposit that cannot go out
  starts no visit.
- A request with its own withdrawal (the chain's, the project's, the second set's) is left as it
  is: its rows and its outcome are its source's.

`TakeBack` picks the materials the bot sells (none it keeps for itself or demands) that workshops
of the town it stands in ask for, as many units as they still want less those on the way and those
carried, under the half-speed band, the free slots and the 80 rows. A valuable stays. Several bots
may take stock out for one want, since `onWay` sees posted and claimed sales only; what no sale
takes is sold to a merchant after `demand_keep`.

`TookBack` keeps the units for the buyer from that moment (the look runs ahead of the shop rule),
tells the hunt they are no find (no claim, no sale trip) and lets the visit post a first customer
sale with no supply trip's arrival. The log line is `demand: stored material taken for a buyer`
(item, count, town), one for each row.

## The way back is an event

After a visit marks a keeper `noPrivate` (a freightman, no private link) the present rule re-arms
the source whose request it was and queues it again at once: `proj.due` and `queueProject`,
`chain.due` and `queueChain`, or `gear.fetchDue`/`fetchLooked` and `queueSetFetch`. That is the
warehouse calling up into gear, project and the chain. On the new brain `Deps.Unlinked` tells the
source, and the kernel emits a derived event (`facts.ProjectUnlinked`, `ChainUnlinked`,
`SetFetchUnlinked`, handler names `projectUnlinked`, `chainUnlinked` and `gearUnlinked`, reserved in
`derivedKinds`; a name with no handler is dropped, so each does nothing without its feature, which registers it:
the project, the market and the gear).
The handler runs inside the rule, synchronously, and calls `StartPrivate`; the rule then steps the
request that started (`if w.running { return w.Step(now) }`), as the present code does. The
warehouse ends its own request (`endAll`) before it tells, so the handler finds it free.
`stashDue` stays the warehouse's own: `TownArrived` sets it.

## What the features above call down

All nil-safe, off answers as the zero value: `Running`, `OpenDue`, `RetryAt`, `From`, `Private`
and `Clan` (the statuses, by value), the queue (`Put`, `Ahead`, `Pending`), `StartPrivate`,
`CancelPrivate`, `NoPrivate` and `MarkNoPrivate` (valuables hands in its marks), `Step` (the
valuables' round steps the request under its own rule), `Stored` and `Stash` (the status and spots
hooks), `StashRows`, `HasStash`, `StashOpen`, `StashArrival`, `Spare` (whether stock the bot
keeps only to sell may be banked: not worn, not used, no valuable; the workshop's unload, #1725,
`workshop.md`). The queue types are the package's
(`Queue`, `Source`: `SourceLook` to `SourceWorkshop`); the requests, outcomes and statuses stay
botclient's (the persona's `Want` and the status speak them).

What the later lanes still need and this one does not add: a setter for the private contents
(valuables' look writes `private.Contents` and `Known` directly in the present brain). It is one
method on the owner of the value; the valuables lane adds it with its caller.

## What is set here

The supply trip's `Stash` (`HasStash`) and `StashOpen`; the status's `Stash`; the spots'
`Stored`. `StashOpen` keeps its side effect: with no keeper on the map it records the stash as
`WarehouseUnreachable` in `stashed` at each cause check, which the status shows and which holds
the stash for the hour.

The present `stashes` read `uses` and `junk` of the shop; they are `Shop.Uses` and `Shop.Junk`.
`preparing()` is `SupplyTrip.Preparing()`, not `PrepArmed`: it disarms the gate lazily, and
`queueStash` calls it in the same place of its condition (after `Shop.Active()`, before the open
is due). `spot.atSpot()` is `(Held || Beside) && Arrived` of `Spots.Farm()`, which is the present
`farming() && arrived`. With the shop off `Shop.Uses` would answer false, where the present `uses` is
computed from the persona alone, so the stash would bank the bot's potions, shots and keep set.
The safe direction: `StashRows` answers none with no shop (`Deps.Shop` nil), so the bot stays
slowed instead of banking its supplies. The remaining difference: with the shop off the present
brain still stashes its kept, unused items; the new brain never stashes. Tested in
`TestStashRows` ("no shop") and `TestQueueStash` ("the shop is off").

## The stash flag

The present `WarehouseRequest.stash` is set only by `queueStash`, under `sourceStash`. The package
keeps its own flag (`stashing`, set when a private request of the source starts), so the exported
request needs no field and no surface file. The look that goes before a spare set's deposit is the
same request: its result is the private warehouse's withdraw result, the deposit's is the stash's.

## The errand

Name `warehouse`, kind `errandCounted` (the five names `warehouse`, `gear`, `enchant`, `shadow`
and `exchange` are added to `errandOrder` between the arena and the trip, for the lanes after
this one): the status does not name it, as the present `statusErrand` does not, and it counts in
the fact. `Town()` is true: the present `townErrandUp` counts `errandRunning()`, which includes
`wh.running`; `shadow` and `exchange` are in no present list, and their `Town()` is the
multisell lane's call. `Visits()` is the visit to the keeper (`townVisits` lists `&wh.v`).
`Drop` is the party's `dropTownErrands`: the request ends as `WarehouseUnreachable` and the next
waits a minute; it sends nothing.

## The town hops' farm-over (#1446)

`wireTownHops` sets `supplytrip.Hooks.FarmOver = th.FarmOver` through `peek` (nil without a supply
trip, or with the supply trip off the hook stays unset). `TestTownHopsFarmOverIsTheSupplyTrips`
holds the hook to the spots' `Rotate` and the orders' `ToSpot`, and `TestSpecSupplyCauseSpell` is
split: `TestSpecSupplyCauseTownSpell` (the rotating town bot, tags supplytrip, townhops, spots) is
registered and fails without the wire; the workshop's hunting spell keeps the old name and waits
for `workshop`.

Correction to `townhops.md` and `new-brain.md` ("whichever of the two PRs lands second", "set
nowhere on main yet"): the wire is in this change, and #1446's test is the registered spec above.
`new-brain.md` is not edited (it would serialize the lanes).

## Decisions

- No `surface_warehouse.go`: the stash flag is the package's own (above).
- The crafter's cycle is two hooks (`Crafting`, `CrafterWant`), both off; the
  `Persona.Warehouse.Want` path is in the package.
- Items 2 to 4 of #1449 are not this change's. Item 1 (`queueStash` has no spec) is
  `spec_weightstash_test.go`, green on the present brain at its own commit. The three
  gates of `queueStash` that no black-box spec can pin (the shop visit under way, the armed
  preparation gate with a supply short, a bot back at the spot it reached; the shop and the
  gate hold the warehouse's row behind theirs in the kernel, and a bot that reached its spot has
  no arrival to stash at) are pinned in the package by `TestQueueStashGates`, over the real shop,
  supply trip and spots; a spot only claimed, not reached, still stashes.

## Rewrite rate

Present: `warehouse.go` 1014 and `weightstash.go` 136 lines (1150). New: `warehouse.go` 385,
`rule.go` 299, `start.go` 244, `stash.go` 170, `event.go` 147, `queue.go` 82, `errand.go` 50,
`doc.go` 38 and the entry 83 (1498 lines). About 1.3 times the lines for the same behavior, the
extra being the hooks, the exported queue surface, nil-safety and the doc. Tests: 1007 lines in the
package, 93 in the entry, 277 for the stash specs.

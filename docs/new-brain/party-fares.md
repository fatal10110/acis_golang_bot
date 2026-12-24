# The party's fares and crafting hand-over (`internal/brain/party`)

Notes of the `party-fares` lane (part of #1162 and #1163). `party/fare.go`, `party/loot.go` and
`party/craftgive.go` are the port of `internal/botclient/partyfare.go` and `partyloot.go`: the rows `fare` and
`craftgive`, the fare's call (`FareHold`, trip's hook), the loot keeper and the receiver of a demand party
(`KeeperTick`, the loot's keeper hooks), what a failed hand-over keeps aside (`CraftAside`, also the warehouse's
hook and a keep of the needs list) and the trade's two sides of both (the trade's hooks). The claim-table
methods (`PartyClaims.CallFare`, ...) stay in `botclient`: the registry is process-wide (#1091).

## The entry

`feature_party.go` adds the tag `fares` to the party's tags and supplies, with the party:

| What | Name | Is |
| --- | --- | --- |
| rows (play table, between `arena` and `leader`) | `fare`, `craftgive` | `Party.FareRule`, `Party.CraftGiveRule` |
| handlers before `World.Apply` (kinds `SendTradeDone`, `SystemMessage`, declared) | `fare`, `craftGive` | `FareEvent`, `CraftGiveEvent` |
| calls before the first rule (after `carryTick`) | `purseTick`, `keeperTick` | `PurseTick`, `KeeperTick` |
| trip's hook | `FareHold` | `Party.FareHold`, which records in `Trip.Fare()` and ends a failed call with `Trip.Unpaid`, `Trip.End` and `Spots.RetryAt` |
| loot's hooks | `KeeperTakes`, `KeptForKeeper`, `KeepForKeeper`, `KeeperFits`, `RequeueKept` | the party's methods of the same names |
| warehouse's hook | `CraftAside` | `Party.CraftAside` (docs/new-brain/warehouse.md gives it to the crafting; the lane note has the party set it, the keep is the party's) |
| needs list | a `Keeps` on the party's provider | `Party.CraftAside`, which the shop's `Keeps` reads |

`party.Deps` gains `FareDeps` (`Recorder`, `Loot`, `Meter`), `party.Hooks` gains `FareHooks` (`Trading`, `HandLive`).
The walker, gear, spots and trip are the party's already.

## The trade's hooks: the layering

Trade is above the party in the layer order, so the trade's wire sets its own hooks (`wireFares` in
`feature_trade.go`, only with the party on), and the party never sees `trade.Run`:

- `PartnerTaken`, `Step`, `Sent`, `CraftAsideDone` and `TakesCraft` are party methods (`PartnerTaken`, `TradeStep`,
  `TradeSent`, `CraftAsideDone`, `TakesCraft`).
- The ones that read the trade's hand-over are closures in the kernel that hand the party what it reads:
  `CraftHandStep` passes `Hand().Rows`, `CraftTakeStep` `Hand().Takes`, `CraftAsideStands` `Hand().Rows` with the
  hand-over `e` (`MarketHandover.Crafters`), and `PostCraft` checks `Hand().Post` and the board's town
  (`Trade.BoardTown`), gets the board's listings (`Trade.Listings`, a new one-line export in `trade/export_party.go`) and
  calls `Party.PostCraftHandover(town, listings, now)`, which returns the board id and the rows; the closure writes
  them (and the other fields the present `postCraftHandover` reset) into `Hand()`. docs/new-brain.md section 5 lists
  those reads as facts and the writes as derived events; the closure is both, in the one place that owns the hand.
- The party's `craftAsideTick` read of `hand.rows != nil` (a board hand-over is live: the board's TTLs bound the
  keep) is `Hooks.HandLive`, set by the trade's wire; off: false.
- `Hooks.Trading` is true when the trade's wire ran. With the trade off (a set that names party and no trade) the
  giver sends no request: the debt fails at once (`fare/…`, the leader's call ends in the far walk) and a
  crafting hand-over ends as a failed one (set aside, `craftgive/request/refused`). The present brain has no such
  set; without this the giver would send a `TradeRequest` every decision, as nothing would record the request
  (the sent hook is the trade's).

## Choices

1. **#1484, ported fixed.** `FareRule` of a bot that leads its party and neither sees the receiver nor has a
   report of its position (or stands at the reported place and still sees nothing) holds no turn, so the trip
   planner runs and `FareHold` enforces `fareWait` and the far walk. A member holds the turn as before (its leader's
   call ends the wait). The spec comes first (`TestSpecPartyFareGiverUnseenReceiver`, red on the present brain), the
   fix is in `botclient/partyfare.go` and in `Party.FareRule` alike.
2. **No `errand.Player.Turn`.** The giver's approach and the keeper's differ from the customer's in small ways
   (the fare holds the turn forever for an unseen receiver, the crafting gift walks `c.at` and gives up
   `reasonLost` on arrival without sight), so both call the walker themselves, as the present code does.
3. **`KeepForKeeper` records only `kept[id] = own`**: the new loot takes the head out of its queue itself;
   `RequeueKept` gives an item back with `Loot.Requeue(id, own)`.
4. **`fareDebt`, `namedDebt` and `stepShare` are exported through `surface_party_fare.go`** (`FareDebt`, `NamedDebt`,
   `StepShare` with `NewFareDebt`, `NewNamedDebt`, `NewStepShare` and accessors, held to the fields by
   `TestPartyFareSurface`). The party uses the first two; no line of the fares or the loot uses `stepShare`, which
   is the project's chain's (`buyRow`/`supply`/`stepShare`): it is exported here because the lane asked, and
   section 6 of `docs/new-brain.md` records it among the names of #1332.
5. **`Spots.HuntHolds`** (`spots/export_party.go`, nil-safe) is the export `leaseOrder` needs of the demand party's
   hunt spot.
6. **`craftAside` lives here, not in the crafting** (warehouse.md:42 gave it to the crafting): the keep is the
   party's (`craftSetAside`), and the crafting does not exist on the new brain yet.
7. **The rule's missing walker** (`FollowDeps.Walker` nil) returns no match after the debt is taken or the keeper
   is known; the entry always sets one.

## Specs

`spec_brains_partyfare_test.go` registers, with `fares` on the party's tags, the specs of the lane, unchanged:
`TestSpecPartyFareHandOver`, `Call`, `Fails`, `Receiver`, `GiverLeaves`, `GiverGates`, `TradeRange`,
`TestSpecFareGiveUp`, `TestSpecCraftGiveGiveUp`, `TestSpecOrderFareBeforeApply`, `TestSpecOrderCraftGiveBeforeApply`,
`TestSpecPartyCarryTrip` (whole again: the retag of the party lane's split `TestSpecPartyNoCarryTrip` stays, both
registered) and the new `TestSpecPartyFareGiverUnseenReceiver`. Every one passes the limits check
(`TestNewBrainSpecs`). With the crafting on main (#1497), seven of the crafting loot's specs (`spec_party_loot_test.go`, tags party, trade,
crafting, fares) are due and registered, unchanged; the workshop's (`spec_brains_workshop_test.go`) and the market's board specs (`spec_brains_market_test.go`) were registered with their features; the keeper, the aside and the board leg
have the package tests of `party/loot_test.go` (ported from
`party_craft_loot_test.go` and `party_craft_fallback_test.go`) and `party/fare_test.go` as well.
`feature_party_fares_test.go` holds every hook to its wire.

The weight cases (`loadFits`: `KeeperFits`, `TakesCraft`, the keeper's confirm) read gear's `LoadFits`, which is
true without gear; the package tests run with no gear, the present brain's weight cases (`TestCraftLootWorkshop`)
wait for the crafting loot's specs.

## Senders and their bounds

One `TradeRequest` per debt (awaited `tradeRequestTimeout`, the request book's 15 s), one adena add and one confirm
a side, a failed call holds the next for `fareRetry` (10 min); a crafting hand-over sends at most `craftGiveTries`
(2) requests inside `craftGiveWait` (2 min); at most `craftAsidePosts` (2) board posts, none past `craftAsideWait`
(2 h). The server has no gate on trade packets (its busy and store refusals, `network/trade.go`); the bot's frame
pacer bounds the rest. No goroutine is started: the brain's goroutine owns `fareGive` and `craftLoot`; the debts and
the leases are `PartyClaims.mu`'s and `GroundClaims.mu`'s.

## Rewrite rate

Present `partyfare.go` 504 + `partyloot.go` 859 = 1,363 non-test lines; new `party/fare.go` 481 + `loot.go` 422 +
`craftgive.go` 457 = 1,360, with about 90 lines of wiring (`feature_party.go`, `feature_trade.go`, `party.go`,
`trade/export_party.go`, `spots/export_party.go`) and `surface_party_fare.go` 69; about 1,000 lines of tests
(`fare_test.go`, `loot_test.go`, `feature_party_fares_test.go`, `surface_party_fare_test.go`) and the #1484 spec.

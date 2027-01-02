# The valuables (`internal/brain/valuables`)

Notes of the `valuables-port` lane (part of #1164 and #1092). `internal/brain/valuables` is the port of
`internal/botclient/valuables.go`, `valuables_look.go`, `valuables_round.go`, `valuables_hold.go`,
`valuables_trade.go`, `ads.go` and `whispers.go` (2,507 lines, row 6 of the feature table of `docs/new-brain.md`
section 1, one D71 interface): the merchant's valuables option (`ValuablePolicy`, `docs/valuables/`). A bot whose
policy is enabled keeps a ledger of the valuables it carries and stores, looks at its private warehouse once a
session, and runs rounds: it withdraws what it stored, advertises what it carries on the Trade chat at its anchor,
haggles with the whisperers, asks one that agreed a price for a trade, and deposits what it did not sell. It is a
port, not a redesign: the rule names, the packets and their order, the timings and every limit are the present
brain's. The package is read in the order the lane landed it: the ledger (`valuables.go`), the look (`look.go`), then
the round (`round.go`, `hold.go`), the ads (`ads.go`), the whispers (`whispers.go`) and the trade (`trade.go`).

## The entry

`feature_valuables.go`: the place `valuables` (after `clan`, before `workshop`), `FeatureValuables`, the tag
`valuables`. It builds the value from the warehouse, the walker, the orders' `Followed` and `Assisted`, combat's
`CastPending`, the shop's `KeepPass`, the clan's `OwnHold` (the persona's own keep hook through `view.Hold` when the clan is
off: the present `ownHold` falls back to it too) and the gear's worn set for `Wears`, and `b.errandActive`, the one
function that answers whether the errand of a name in the kernel's list is under way. It then:

- calls `Wire()` (the Bot's value reads this session's private status through `SetStored`; the warehouse errand adopts
  the Bot's `noPrivate` map so keeper marks survive a reconnect; a round still open from an earlier session is marked
  stale);
- adds the errand `valuables` (`errandCounted`, already in `errandOrder`): `Active` is the present
  `round.phase != roundIdle` (this session's keeper visits, walks back and closing, not the advertising at the anchor,
  not the look), `Town()` is true (the party's `townErrandUp` counts it, which closes the note of `party-follow.md`
  choice 5 and `partybuffer.md`: `onErrand` reads the fact), `Visits()` none and `Drop` does nothing, as the present
  `dropTownErrands` ends no round;
- supplies row `valuables` (between `loot` and `store`, `karma: true` as the table has it), the calls before the first
  rule `syncValuables` and `endStaleRound`, the handler `valuableSale` (before the world applies `SendTradeDone`: it
  clears the trade it counts), the handler `invite` (after the world applied a refusal or a `TradeStart`), and the wake
  source of the reply queue;
- gives chat its responder (`SetResponder(Whisper, WhisperSent)`, D71 row 34) and the orders their `WhisperHeard`
  (row 10);
- sets what the packages around it read: `loot.Hooks.Valuable`, `shop.Hooks.Valuable` and `ValuableFees`,
  `warehouse.Hooks.Valuable`, `ValuableFees` and `MarkDeposited` (the Bot's `MarkDeposited`), `trade.Hooks` `Valuable`,
  `ValuableGoods`, `ValuableUnit`, `AgreedDeal`, `RoundSettle` and `InviteSent`, `clan.Hooks.Valuable` and
  `ValuableUnworn`, `status.Hooks.Ledger` and `inspect.Hooks.Valuables`. Gear needs nothing set: it reads the clan's
  `MemberInputs`, which read `ValuableUnworn`.

## The Bot's value, and what dies with the session

The ledger, the round, the responder's talk, the keeper marks, `lastStart`, `deposited` and `capDue` are the Bot's
(`botclient.Valuables`, the present `valuables`): `Bot.valuables` outlives every session, the Bot restores it from
`Bot.Ledger` and publishes its ledger between sessions (`Bot.publish`). The new brain works on that same value, so the
package reads and writes it through `surface_valuables.go` (names, wrappers over the value's own methods, accessors for
the fields the port writes; PQ11 allows nothing else in `botclient`). The ledger's own logic (`sync`, the cap, `rows`,
`openRound`, `endRound`, `markDeposited`, `newFind`) stays in `botclient` behind those wrappers, as `ShotOre` did; what
read the `Brain` is the package. What dies with the session is the package's: the look, this session's part of the
round (`session`), the hold on the store, the reply queue and the sales budget spent. A brain given no value (a
`BrainConfig` built outside a `Bot`) makes one and keeps it in its own copy of the configuration, as the present
`NewBrain` does.

The private warehouse's contents need no setter on the warehouse (the correction of `warehouse.md`, "What the features
above call down"): the present look reads `private.Contents` and `Known` and never writes them; the warehouse's list
handler fills them. Only the keeper marks needed a method, `Warehouse.AdoptNoPrivate`, which takes the Bot's map in
place and keeps the marks already made.

## Hooks (what the package reads of features above it)

| Hook | Set by | Off |
| --- | --- | --- |
| `ProjectKeeps` | project (`projectKeeps`) | false |
| `SaleWanted` | project (`Wanted`, #1551) | false: a recipe scroll a workshop wants on the board is no valuable, carried or stored |
| `StoreActive` | store (`store.active`) | false |
| `StorePrice` | store (`storePrice`) | the session's markup, drawn once from `Persona.Store` (as `trade` does) |
| `StoreListed` | store (`storeListed`) | none |

## What the store takes of it (D71 row 32), not set here (the store's lane set it: `storesessions.md`)

The store is not on the new brain. Exported nil-safe for it, each the present function of the same name: `TradeReady`
(`tradeReady`), `Called` (`called`), `StoreHeld` (`storeHeld`), `OwnTradeRequest` (`ownTradeRequest`), `Released`
(`releasedValuable`), `ByScore` and `Floor` (`valuablesByScore`, `valuableFloor`, which `valuableStoreRows` reads),
`Left`, `Sold` and `AddSold` (`valuablesLeft`, `valuablesSold`: the store counts the units its rows sold in the same
budget). The store lane sets `StoreActive`, `StorePrice` and `StoreListed` in its own wire call and calls these; it
also sets `Hooks.TradeReady` to the store's own readiness, and `HoldsStore` is the store's `Held`. The party leader's
call (the present `called()`) is in this package's own copy too: the entry sets `Deps.LeaderCalls` with the panel orders
off, so with the store off the leader still calls the bot away (#1529, closed by the store-sessions lane).

## Differences from the present brain

- `errandRunning` is the hand list of the present brain (a warehouse request, a market visit, a gear UseItem, a crafter
  cycle, an enchant exchange, an unsettled clan visit, a store opening or open): the package reads the warehouse's own
  `Running` and the kernel's errands `market`, `gear`, `craft`, `enchant` and `member` by name, `Self.StoreType` and the
  store's hook. Each of those errands' `Active` was ported to the present predicate by its lane. The errand fact is not
  used: it also holds `valuables` itself, the shadow rental, the exchange, the arena and the supply trip, which the list
  never counted. `tradeReady`'s visits are the errands `shop`, `travel`, `newbie`, `classchange`, `dyes` and `train`.
- `called` reads `Orders.Followed` and `Assisted`, and with the panel orders off (`Deps.LeaderCalls`) the party leader
  another than the bot, as the present `followed` does from the world itself: no difference.
- `!b.castAt.IsZero()` is `Combat.CastPending(now)`, which also gives up on a cast whose answer never came (`castTimeout`).
- The cut-off steps a request to its answer only when it is the round's own: `Warehouse.From() == SourceValuables`
  where the present code asked `req.Private`; a look or a clan request is none of the round's.
- The responder clears its last offer at each call of `Whisper`, not at each decision (the present `ruleChat` cleared it
  before its gate check; the new `chat.Rule` checks the gate first and calls the responder after). `WhisperSent` counts the
  reply the last call wrote; a canned reply goes out with no offer pending.
- With the store off the floor's store price uses a markup the package draws once a session; `trade` draws its own for
  the loot prices. With the store on both read the store's (`Hooks.StorePrice`, `trade.Hooks.LootPrice`): the store lane
  sets both from one draw.
- The wake of a queued reply is a `wakeSource` of the package (`Due`, `Spend`), as chat's alarm is.
- With the shop off `KeepPass` is nil and the valuable test keeps nothing for the shop (as `trade.md` item 4); with the gear off
  `Wears` is nil and nothing is worn next. With the warehouse off the package has no look and no round: they run through
  its private requests.

## Specs

`spec_brains_valuables_test.go` registers every spec whose tags the brain now covers, unchanged: the sixteen of
`spec_valuables_test.go` (`NoLook`, `KeeperMarked`, `FirstLine`, `AdPacing`, `AdBoard`, `FirstLineWait`, `RoundEnd`,
`RoundCap`, `BudgetSpent`, `Haggle`, `ReplyCaps`, `AfterRound`, `Invite`, `TradeConfirm`, `TradeBudget`, `CalledAway`),
`TestSpecOrderValuableSaleBeforeApply`, `TestSpecMarketChainWithdraw`, `...NoneCarried` and `...ThenOrder` (their
`withdrawBot` plays the session's look by rule `valuables`; the market lane retagged and split them for this lane) and
the three rows of `spec_errand_rows_test.go` (`TestSpecErrandPartyInvitationValuables`, `...TradeRequestValuables`,
`...StatusValuables`). No assertion changed and no spec was retagged or split by this lane. Still waiting, on tags other
than this one: `TestSpecStatusLater` (workshop), `TestSpecInspection` (workshop, project) and `TestSpecBrainMetrics`
(its tag `walk` is no feature of `brain.Tags()` yet). The live scenarios of `internal/e2e/valuables_live_test.go` play on the new brain
since the store landed (`...NewBrain`, `docs/new-brain/live-store.md`).

The package tests the cut-off with the request sent, the closing's wait for a pending request, the round's end and its Grace,
the re-queue on a mark, the off-round release withdrawal and the `, which?` reply by driving the steps with the warehouse's
own events (`round_steps_test.go`); the entry's calls and the handler `invite` and the `Keeps` and `Wears` wiring through
the brain (`feature_valuables_test.go`).

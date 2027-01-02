# The trade and the hand-over (`internal/brain/trade`)

Notes of the `trade-handover` lane (part of #1163 and #1092). `internal/brain/trade` is the port of
`internal/botclient/trade.go` and `handover.go`: rule 2's trade (`Trade.Rule`, which prompts calls through
`Prompts.SetTrade`), rule `handover` in both tables (`HandoverRule`, the customer's part, and
`HandoverStoreRule`, the workshop's check of its claim, which never takes the turn), the handlers of the
server's `SendTradeDone` and system messages (`Done`, `Message`, before `World.Apply`), the supply trip's arrival
(`Arrived`), and the sent hook `tradeSent` (`Sent`). The approach to a player for a trade with its turn guard
(ER5) is `errand.Player.Turn`, which the customer's rule calls; the fare's giver and a valuables round's
invitation repeat the same pattern and take the helper when they land.

## The entry

`feature_trade.go`: the place `trade`, `FeatureTrade`, the tag `trade`. It supplies the row `handover` (play table,
karma-skipped by the kernel's filter; store table, no flag), the handler `handover` (SendTradeDone, SystemMessage;
the kernel's `early` list: `valuableSale, handover, fare, craftGive`), `handoverArrival` (`facts.TownArrived`) and
the sent hook `tradeSent` (the answer, the add, the confirm, the cancel and the request). It also supplies the
call `handoverTick` before the first rule (`HandoverTick`, [a sale its seller ends](market.md), #1658; the present
brain has none). It sets
`Prompts.SetTrade`. It adds no errand: the present `onErrand` has none for the trade, and the errand fact
(`Deps.Errand`) replaces `onErrand`. It sets no hook of a package below it. Only a set with no trade feature
declines a GM's trade (`Prompts.answerTrade`); the present brain accepted it.

## The hooks

Every call up into a feature above trade is a field of `Trade.Hooks()` (nil-safe), set from that feature's own
wire call; each nil field answers as the present brain does with the feature off (the answer is on the field).

| Feature | Fields |
| --- | --- |
| party's fares | `PartnerTaken` (`fareFrom \|\| craftGiveFrom`), `Step` (`fareTrade/fareStep`, `craftGiveTrade/craftGiveStep`), `Sent` |
| party's crafting loot | `PostCraft`, `CraftHandStep`, `CraftTakeStep`, `CraftAsideStands`, `CraftAsideDone`, `TakesCraft` |
| market | `ReadBoard`, `WorkshopCovers`, `ChainStock`, `WantSaleOver`, `ItemBuy`, `BuysUnits`, `PostItemSale` |
| clan | `MemberActive`, `RecipeScrolls` |
| project | `ProjectsOn`, `ProjectRecipe`, `ProjectScroll`, `ProjectComplete`, `ProjectOrderable`, `BuysScroll`, `HandoverOrder`, `PostScrollSale` |
| workshop | `WorkshopSessions`, `ScrollRefused`, `ForceWorkshop`, `Learnable` |
| valuables | `Valuable`, `ValuableGoods`, `ValuableUnit`, `AgreedDeal`, `RoundSettle`, `InviteSent` |
| store | `StoreActive`, `StorePrice`, `LootPrice`, `StoreLoot`, `EndSession`, `StoreStands` |

This PR sets none: the market, the project, the store, the workshop, the clan and the valuables are not on the new
brain. The party is **below** trade in the layer order, so the party's entry cannot `peek` trade (it panics); the
party-fares lane fills the fares' and the crafting loot's fields from the trade's own wire call (`wireFares`: `trade`
peeks `party`), through party methods and kernel closures over `Hand()` (docs/new-brain/party-fares.md). Nothing but
that wire call sets a field.

### Choices

1. **`WorkshopCovers` is three calls in one** (the market's `boardWorkshop` and `workshopNeed`, the project's
   `covered`): the first two return types `botclient` keeps unexported (`knownWorkshop`, `craftplan.Need`). The
   market lane may split it once they are exported.
2. **The board.** While `ReadBoard` is nil trade takes the registry's snapshot itself
   (`StoreRegistry.Snapshot` at its own version), as the present `readBoard` does with the market off; it does
   not keep the market's listing cache. The registry's lock owns the board. `BoardTown` is the present test (the
   registry's town radius, else the zone of the travel map's nearest town), not `view.TownOf`: the two differ
   (the present one tests the zone of the nearest town only and the restart points past the radius, #1060).
3. **The store's off answers** are the present brain's with the store off. `StoreLoot` is not store-gated in the
   present brain: false for no travel map, equipped, quest, augmented, kept (`Shop.KeepsItem`), worn next (gear),
   a valuable (hook), a piece of the set bought towards (gear), or an item an NPC shop sells; and, unlike the
   present brain, false for the weapon the gear errand falls back to (`Gear.FallsBack`, #1685). The loot price off the
   store is `markupPrice(ref, markup)` with the session's markup drawn once from `Persona.Store`'s range with the
   brain's rng (`Deps.Rand`), as `storePrice` does; `StoreStands` off is false, so a claim ends the session of a
   store that is not on its stand (there is none off).
4. **`Shop.Keeps` is false when the shop is off**, unlike the present `keeps`, which works with the shop feature
   off. A set with trade and no shop prices an item the shop would keep. No spec runs such a set.
5. **The trade's own bookkeeping** (`added`, `confirmed`, `cancelAt`, `offer`, `valuable`, `sale`) stays in
   `World.Trade`, as the present one, behind its accessors (`Trade.Added`, ...). The offer row type is
   `botclient.TradeOffer`, an alias of the unexported `tradeOffer` with `NewTradeOffer(row)` and `Row()`
   (`surface_trade.go`); a valuable's ledger key stays unreachable until the valuables lane exports it.
6. **`Hand()`** is the present `handoverRun` (`post, id, sent, failed, handed, sale, price, sells, rows, claim,
   customer, recipe, scroll, readyAt, traded, forced, pays, takes, buys`), exported as fields of `trade.Run`. A nil
   `Trade` returns a `Run` nothing reads, so a writer needs no check. `Arrived()` sets `Post`; `BoardTown`,
   `DropHandover`, `HandoverHanded`, `ClaimLive` and `HandoverHolds` are the other readers the party, the project and
   the store call.
7. **The customer's walk** is `errand.Player.Turn`: a trade open or a request out (`Run.Sent`) holds the turn; the
   request's expiry (`RequestTimeout`, 15 s) is `Unanswered`; no player in sight walks to where the crafter stands
   ready; within `InviteArrive` (100) one request; a walk that gave up is `Unreachable`.

## A party leader's sale (#1722), a member's (#1720)

`Trade.SalesOver` keeps one clock a town visit (`Run.LedSale`) for a bot whose party slot is lead: past
`leaderSaleWait` rule `handover` withdraws an unclaimed sale and returns no decision, `postScrollSale` posts
nothing and the market's `PostItemSale` ends the visit's sales. A join member away from its bot leader has a
clock of its own (`Run.AwaySale`, `memberSaleWait`). Rules and numbers: [market](market.md), "A party leader's
sale" and "A member away from its leader".

## Senders and their bounds

One `TradeRequest` per claim (awaited `RequestTimeout`, the server's request book), one add per row (each once the
one before is in `Trade.Own`), one confirm per side, one cancel (forgotten after `TradeForget`, 10 s). The server has
no gate on trade packets but its busy and store refusals; the bot's frame pacer bounds the rest. No goroutine is
started; everything is the brain's goroutine's.

## Specs

The specs whose tags are all on the new brain are registered in `spec_brains_trade_test.go` and pass unchanged:
the sale, the answers, the range, the cancels, the exempt partner's trade, the errands' trade request (the hunter's
rows play with `FeatureTrade` named: a set that names features answers a request only when it names trade), the
prompts' session and the bot party's state. The twelve fare and crafting-gift specs (`party, trade`) were retagged
`party, trade, fares`, and the party-fares lane added `fares` to the party entry's tags with its rows `fare` and
`craftgive` (registered in `spec_brains_partyfare_test.go`). The hand-over's specs (`market`, `workshop`, `store`, `project`,
`supplytrip`) and the valuables' are registered now (`spec_brains_<feature>_test.go`).

## Rewrite rate

Present `trade.go` 485 + `handover.go` 661 lines; new `trade` package about 1,370 lines (the hooks 145 of them),
`errand/player.go` 80, `feature_trade.go` 62 and about 1,700 of tests.

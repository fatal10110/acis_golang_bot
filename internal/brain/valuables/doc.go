// Package valuables is the merchant's valuables option of the new brain (docs/new-brain.md
// sections 1 and 5; docs/new-brain/valuables.md; #1164): the port of botclient's valuables.go,
// valuables_look.go, valuables_round.go, valuables_hold.go, valuables_trade.go, ads.go and
// whispers.go. A bot whose ValuablePolicy is enabled keeps a ledger of the valuables it carries
// and stores (D30-D34), looks at its private warehouse once a session, and runs rounds: it
// withdraws the stored valuables, advertises its carried ones on the Trade chat at its anchor,
// answers the whispers of buyers with a haggle, asks a whisperer who agreed a price for a trade,
// and deposits what it did not sell.
//
// It is rule "valuables" (Rule), the calls before the first rule (Sync, EndStale), the handlers
// of the server's SendTradeDone (Sold, before the world applies it), system messages and
// TradeStart (Answered), the whisper responder rule "chat" asks (Whisper, WhisperSent, Heard),
// the errand "valuables" (Errand) and the hooks the features below it read: Valuable and
// ValuableUnworn (loot, shop, warehouse, trade, clan, gear), Fees, MarkDeposited, Goods, Unit,
// AgreedDeal, Settling, InviteSent, Ledger and Held.
//
// The ledger, the round and the responder's talk are the Bot's (botclient.Valuables, which
// outlives a session and which the Bot publishes between sessions); the package works on that
// value through botclient's surface and owns what dies with a session: the look, this session's
// part of the round, the hold on the store, the reply queue and the sales budget spent.
//
// What it reads of the features above it is Hooks, each field with its off answer in its comment.
// What it reads of the features below it is Deps. Pacing: the keeper visits are the warehouse
// errand's (one open per its gap, through Step); the Trade ad lines are Say2 through the chat
// gate and the frame bucket, one per AdEvery and AdLines a round per bot, and per region and per
// hour across the process through the ad board; the replies are Say2 Tell through rule "chat"
// within the Replies caps; the trade request is one open at a time, one per partner a round,
// awaited up to the server's fifteen seconds; the walks are the walker's. Nothing here starts a
// goroutine: the brain's own owns the value, and every hook runs on it. Every exported method is
// safe on a nil receiver and answers as a feature that is off.
package valuables

// Package trade holds the trade and the hand-over of the new brain (docs/new-brain.md
// sections 1 and 5; docs/new-brain/trade.md; part of #1163), the port of botclient's trade.go
// and handover.go.
//
// The trade is rule 2's half: it answers a request (Prompts calls Trade.Rule through
// SetTrade) and runs the open trade, selling the bot's goods at fixed prices for adena a
// trade at a time, an exempt partner's (a GM's) trade by the partner's rules. The hand-over
// is the recipe scroll's (and the crafting items', the scroll sale's and the customer sale's)
// trade through the market board: the customer's rule "handover", the workshop's claim, ready
// stand and trade, and the store's check of it. A trade of the party's fares and gifts is the
// party's: Hooks sets it.
//
// Every call up into a feature above trade (the party's fares and crafting loot, the market,
// the clan, the valuables, the workshop, the project and the store) is a field of Hooks, which
// the feature sets from its own wire call; each nil field is that feature off, and answers as
// the present brain does with it off. Nothing here starts a goroutine; everything is owned by
// the brain's goroutine, and the market board is read through the registry's snapshot, which
// the registry's own lock owns. Every exported method is safe on a nil receiver and answers
// as a trade feature that is off. The senders and the limit that bounds each: one TradeRequest
// per claim or debt, awaited RequestTimeout (the server's request book); one add per row, each
// once the one before is in; one confirm per side; one cancel, forgotten after TradeForget.
package trade

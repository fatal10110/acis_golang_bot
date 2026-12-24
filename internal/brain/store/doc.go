// Package store holds the bot's private sell store of the new brain (docs/new-brain.md sections
// 1 and 5; docs/new-brain/store.md; part of #1164 and #1092), the port of botclient's store.go,
// store_iterate.go and storemsg.go. The row "store" opens a sell store of the bot's loot where it
// stands, holds the bot seated in it until it closes, quits it for an attack, a call or its
// deadline and stands the bot up, and holds a bot the server shows in a store it did not open.
//
// The row runs for every set (the always part of the entry): with FeatureStore off the store
// opens nothing, and only the rows, the stop and the fact of the store are on. Everything else
// (the handlers, the sent hook, the errand and the hooks of the features around the store) is
// wired only when the persona names the store.
//
// The buy, products and manufacture stores, the released valuables and the market's board are
// not here: Hooks are their typed seams (docs/new-brain/store.md), each nil field the feature
// off with the answer on the field. Every exported method is safe on a nil receiver and
// answers as a bot with no store.
//
// Nothing here starts a goroutine; the brain's goroutine owns the value, and the store registry
// and the market board it publishes to are owned by their own locks. The senders and the limit
// that bounds each: one RequestPrivateStoreManageSell per opening (one opening per
// StorePolicy.Retry), then the title, the list and the quit, each one frame through the frame
// pacer; every step waits for its answer or ReplyTimeout, and the server has no flood gate on
// them.
package store

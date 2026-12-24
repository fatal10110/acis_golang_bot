// Package market is the market feature of the new brain (docs/new-brain/market.md, #1163):
// the bot's visits to other players' private stores and workshops. It buys the wanted rows
// of a sell store, sells junk to a buy store, orders the customer chain's crafts at a
// workshop, peeks at stores to fill the listing cache the gear plan prices by, and
// withdraws the chain's stored materials. It is the present brain's market.go,
// market_listing.go, market_trip.go (without the demand), market_peek.go, market_sell.go,
// market_order.go and chain_withdraw.go, ported by docs/new-brain.md sections 1, 4 and 5.
//
// The package builds Actions only; the kernel's one writer sends them, through the frame
// pacer. What bounds each sender: a store click is one selection or talk a decision, at most
// six a visit, an owner once per MarketPolicy.Cooldown; RequestPrivateStoreBuy and Sell go
// once per window the server opened; a craft order goes CraftGap plus a jitter after the
// last, at most MarketPolicy.MaxOrders a visit; RequestRecipeShopMakeInfo once per ten
// seconds; a peek once per MarketPolicy.PeekGap.
package market

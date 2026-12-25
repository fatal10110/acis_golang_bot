package botclient

// What the new brain's trade package takes from kept code that stays unexported here
// (docs/new-brain/trade.md): the trade's actions, the offer row a trade keeps and the
// names of the trade's server limits. Names and wrappers, no logic of their own.

// TradeRequestTimeout is how long the server keeps a trade request answerable (the
// request book's RequestTimeout), and TradeInviteArrive how near its partner the bot
// walks to send one.
const (
	TradeRequestTimeout = tradeRequestTimeout
	TradeInviteArrive   = inviteArrive
)

// TradeForget is how long after the bot cancelled a trade it waits for the server's
// SendTradeDone before it forgets the trade itself.
const TradeForget = tradeForget

// SubCategoryQuest is the item subcategory of quest items.
const SubCategoryQuest = subCategoryQuest

// TradeOffer is a row the bot offers in a trade and, of a valuable, its ledger entry
// (Trade.Offer, Trade.SetOffer).
type TradeOffer = tradeOffer

// NewTradeOffer is the offer of one plain row: no ledger entry.
func NewTradeOffer(row TradeItem) TradeOffer { return tradeOffer{row: row} }

// Row is the row the offer adds to the trade.
func (o TradeOffer) Row() TradeItem { return o.row }

// AnswerTradeAction answers the open trade request; an accepted one names partner, for
// the per-partner rate limit.
func AnswerTradeAction(accept bool, partner int32) Action { return answerTradeAction(accept, partner) }

// AddTradeItemAction adds the row to the open trade.
func AddTradeItemAction(it TradeItem) Action { return addTradeItemAction(it) }

// TradeConfirmAction confirms the open trade, and TradeCancelAction cancels it.
func TradeConfirmAction() Action { return tradeConfirmAction() }
func TradeCancelAction() Action  { return tradeCancelAction() }

// TradeRequestAction asks partner for a trade.
func TradeRequestAction(partner int32) Action { return tradeRequestAction(partner) }

// TradeRequestRefused reports whether the system message id ends the bot's own trade
// request at once (tradeRequestRefusals).
func TradeRequestRefused(id int32) bool { return tradeRequestRefusals[id] }

// ListingManufactures reports whether l is a workshop's listing.
func ListingManufactures(l MarketListing) bool { return l.kind == storeManufacture }

// ListingSells reports whether l is a sell store's listing.
func ListingSells(l MarketListing) bool { return l.kind == storeSell }

// HandoverWait is how long a workshop that claimed a hand-over stays out of any store
// waiting for the customer's trade.
const HandoverWait = handoverWait

// ListingManufacture is the kind of a workshop's listing (MarketListing.SetKind).
const ListingManufacture = storeManufacture

// HandoverScrollWait is how long a workshop's wait for the bought scroll's arrival in its bag is
// bounded (handoverScrollWait).
const HandoverScrollWait = handoverScrollWait

package trade

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Action, Item and the rest are botclient's, named here for the signatures.
type (
	Action      = botclient.Action
	Item        = botclient.Item
	TradeItem   = botclient.TradeItem
	TradeOffer  = botclient.TradeOffer
	Handover    = botclient.MarketHandover
	MarketView  = botclient.MarketView
	Listing     = botclient.MarketListing
	BuyRow      = botwire.BuyRow
	StockByItem = map[int32]int64
)

// Hooks are the answers of the features above trade, which they set in their own wire calls
// (docs/new-brain/trade.md): each nil one is that feature off, with the answer written on its
// field, which is the present brain's with that feature off.
type Hooks struct {
	// PartnerTaken reports whether partner is the debtor of a party fare or the member the
	// bot's crafting gift is for (the present fareFrom or craftGiveFrom): its request is
	// accepted. false when the party's fares are off.
	PartnerTaken func(partner int32, now time.Time) bool
	// Step is the bot's next move in the open trade when it is a fare's or a crafting gift's
	// (the present fareTrade/fareStep, craftGiveTrade/craftGiveStep); ok false for any other
	// trade. Not a fare's trade when the fares are off.
	Step func(now time.Time) (a Action, ok bool)
	// Sent tells the fares a TradeRequest to partner went out (fareSent, craftGiveSent).
	// Nothing when they are off.
	Sent func(partner int32, now time.Time)

	// PostCraft posts the party member's crafting hand-over when it has one to post
	// (postCraftHandover, which sets Hand().ID and Rows); false when the party is off.
	PostCraft func(now time.Time) bool
	// CraftHandStep and CraftTakeStep are the bot's next move in a crafting hand-over's
	// trade as its customer and as its workshop (craftHandStep, craftTakeStep): no move
	// while the party is off, which has no rows to hand over or take.
	CraftHandStep func(now time.Time) Action
	CraftTakeStep func(now time.Time) Action
	// CraftAsideStands reports whether a crafting hand-over's rows are still carried and
	// kept aside for its workshop (craftAsideStands): false when the party is off.
	CraftAsideStands func(e Handover) bool
	// CraftAsideDone ends the keeping aside of the rows a hand-over handed (craftAsideDone).
	CraftAsideDone func(rows []BuyRow)
	// TakesCraft reports whether the workshop takes a crafting hand-over's rows (takesCraft):
	// false when the party is off.
	TakesCraft func(rows []BuyRow) bool

	// ReadBoard is the market's view of the board (readBoard, which also keeps the listing
	// cache): trade reads the registry's snapshot itself while nil, as the present brain does
	// with the market off.
	ReadBoard func(now time.Time) *MarketView
	// WorkshopCovers reports whether the board workshop l could register the scroll of
	// recipe and cover its chain over inv and the private warehouse stock stock by its Create
	// Item and max MP and by listing every step but the scroll's recipe: the market's
	// boardWorkshop and workshopNeed and the project's covered in one, as the first two
	// return types botclient keeps unexported. false with the market off.
	WorkshopCovers func(l Listing, recipe int32, inv, stock StockByItem) bool
	// ChainStock is the open chain's carried and stored stock (chainStock): none with the
	// market off.
	ChainStock func() (inv, stock StockByItem)
	// WantSaleOver ends a found want claim on a sale's scroll or item (wantSaleOver):
	// nothing with the market off.
	WantSaleOver func(scroll int32)
	// ItemBuy is a customer sale's claim and its walk (ruleItemBuy, DH6): no decision with
	// the market off.
	ItemBuy func(now time.Time) (Action, bool)
	// BuysUnits are the units of posted customer sale e's item the workshop takes at its
	// price (#1595), 0 when it does not want it: 0 with the market off.
	BuysUnits func(e Handover) int32
	// PostItemSale posts a customer sale of an item the bot holds (postItemSale): false with
	// the market off.
	PostItemSale func(now time.Time) bool
	// ItemSaleStands reports whether a buyer unclaimed customer sale e names still offers its
	// price: a post none does ends. It stands with the market off.
	ItemSaleStands func(e Handover, now time.Time) bool
	// ItemSaleOver ends the posted customer sale of item: sold units of them, before the
	// world applies the trade's end, or 0 for one failed or dropped, the bot dead or out of
	// town. Nothing with the market off.
	ItemSaleOver func(item, sold int32)
	// ItemSaleUnclaimed ends the posted customer sale that expired at now with no claim, ahead
	// of the next post. Nothing with the market off.
	ItemSaleUnclaimed func(now time.Time)
	// ItemBought is the claimer's end of a bought customer sale of units of item, the trade
	// done. Nothing with the market off.
	ItemBought func(item, units int32, now time.Time)

	// MemberActive reports whether a clan crafter takes the project (memberActive): false
	// with the clan off. RecipeScrolls is the recipe scrolls by the scroll they register
	// (recipeScrolls): none then.
	MemberActive  func() bool
	RecipeScrolls func() map[int32][]int32

	// ProjectsOn reports whether the bot plays a recipe project (projectsOn): false with the
	// project off; ProjectRecipe is the open project's recipe (0 for none), ProjectScroll its
	// scroll, ProjectComplete whether its chain is complete and ProjectOrderable whether a
	// known workshop lists every step: all none with the project off.
	ProjectsOn       func() bool
	ProjectRecipe    func() int32
	ProjectScroll    func() int32
	ProjectComplete  func() bool
	ProjectOrderable func(inv, stock StockByItem, now time.Time) bool
	// BuysScroll reports whether the workshop buys recipe scroll t (buysScroll), HandoverOrder
	// orders the posted hand-overs a workshop claims from (handoverOrder: a shot recipe's
	// sale first) and PostScrollSale posts the visit's scroll sale (postScrollSale): false,
	// the board's order and false with the project off.
	BuysScroll     func(t int32) bool
	HandoverOrder  func(hs []Handover) []Handover
	PostScrollSale func(now time.Time) bool

	// WorkshopSessions reports whether the bot is a workshop in its town spell's sessions
	// step (workshops, workshopCycle.town and .step): false with the workshop off.
	// ScrollRefused reports whether the server refused to learn scroll (workshopCycle.refused),
	// ForceWorkshop makes the next session a workshop one (sessionSelector.forceWorkshop) and
	// Learnable whether the workshop could register recipe now (learnable): false, false,
	// nothing and false with it off.
	WorkshopSessions func() bool
	ScrollRefused    func(scroll int32) bool
	ForceWorkshop    func()
	Learnable        func(recipe int32) bool

	// Valuable reports whether carried item it is a valuable (valuable): false with the
	// valuables off. ValuableGoods are the rows of rows a round's valuables offer partner
	// (valuableGoods: every entry the partner agreed a price for): none. ValuableUnit is the
	// unit price of one offer to partner (valuableUnit): 0. AgreedDeal reports whether the
	// partner agreed a price in the round (agreedDeal): false. RoundSettle reports whether
	// the round is settling (round.phase == roundSettle): false. InviteSent tells the round
	// its TradeRequest to partner went out (inviteSent): nothing.
	Valuable      func(it Item) bool
	ValuableGoods func(partner int32, rows []TradeItem) []TradeOffer
	ValuableUnit  func(partner int32, o TradeOffer) int64
	AgreedDeal    func(partner int32) bool
	RoundSettle   func() bool
	InviteSent    func(partner int32, now time.Time)

	// StoreActive reports whether a private store is opening or open (storeState.active):
	// false with the store off. StorePrice is the unit price its list holds for a template
	// (storeState.prices): none. LootPrice is the store's unit price of loot template id of
	// reference price ref, at its lowered markup once a store listed it unsold (lootPrice):
	// with the store off the session's markup, drawn once from the persona's Store range.
	// StoreLoot reports whether the store sells carried item it (storeLoot), which the store
	// off does not gate: Trade answers it itself while nil. EndSession ends the store's
	// session at once (endSession): nothing. StoreStands reports whether the store's step
	// is the stand after a quit (storeState.step == storeStand): false.
	StoreActive func() bool
	StorePrice  func(id int32) (int32, bool)
	LootPrice   func(id, ref int32) int32
	StoreLoot   func(it Item) bool
	EndSession  func()
	StoreStands func() bool
}

package store

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Names of botclient's types, for the signatures.
type (
	Action = botclient.Action
	Item   = botclient.Item
	// Row is a row of a sell list.
	Row = botwire.StoreRow
	// Listing is a store's listing on the market board.
	Listing = botclient.MarketListing
)

// Kind is what a store session does: sell, buy or craft.
type Kind uint8

const (
	Sell Kind = iota
	Buy
	Manufacture
)

// Packets is what one store kind sends and the store types it expects (the present storeKindSpec).
// A nil field is the sell store's own. Each packet is one frame through the frame pacer.
type Packets struct {
	// Manage asks for the manage list that starts an opening; Quit takes the store down.
	Manage, Quit func() []byte
	// Title and List build the title and list packets, nil for none to send.
	Title, List func() []byte
	// Open are the store types the server shows once the store is open.
	Open []uint8
}

// Hooks are the answers and the work of the features the store does not hold: the buy,
// products and manufacture stores, the released valuables and the market. Each is set by that
// feature's own wire call (store-sessions-port for the stores and the valuables, the market's
// entry for Leave); each nil one is that feature off, with the answer written on its field.
type Hooks struct {
	// Valuable reports whether carried item it is a valuable (valuable): false with the valuables
	// off. Released reports whether it is a valuable of a released entry (releasedValuable), which
	// the store sells: false.
	Valuable, Released func(it Item) bool
	// ValuablesLeft is the valuables budget left (valuablesLeft): 0, so a store opens for loot only.
	ValuablesLeft func() int64
	// ValuableRows are the released valuables' rows of an opening (valuableStoreRows): each
	// candidate of a released entry at the entry's floor, at most MaxRows, the listed value
	// taken off *room. It is called with the opening's candidates and the room the adena
	// carried leaves under the largest int32; none.
	ValuableRows func(candidates []botclient.StoreItem, room *int64) []Row
	// ValuablesSold tells the valuables budget what the valuable rows of a closed store sold:
	// adena of them in rows rows, each of which counts one store sale (countSold): nothing.
	ValuablesSold func(adena int64, rows int)
	// Held reports whether the bot's own trade request awaits its answer or a pending
	// valuables round or release withdrawal keeps the store from opening at now
	// (ownTradeRequest, storeHeld): false.
	Held func(now time.Time) bool

	// Leave is the market's part of the store row's stop (leaveMarket): the customer's demand
	// the bot dropped as it left the board (b.demand = customerDemand{}). Nothing.
	Leave func()

	// Start is the opening of a session of another kind than the loot sell store: the buy
	// store, the workshop and the sell store of its products (startBuy, startManufacture,
	// startProducts), which call Open. No decision.
	Start func(now time.Time) (Action, bool)
	// Packets is what a session of kind k (products: the sell store of the workshop's
	// products) sends: the sell store's own for the loot sell store, and for a nil hook.
	Packets func(k Kind, products bool) Packets
	// Idle reports whether a workshop idles with too little MP, which ends its session
	// (workshopIdle): false.
	Idle func(now time.Time) bool
	// Deadline is the session's deadline of the workshop kinds and the products store
	// (workshopDeadline): the one drawn from the store's policy.
	Deadline func(d time.Time) time.Time
	// Listed tells a list went out at now (the manufacture session's lastOrder): nothing.
	Listed func(now time.Time)
	// Counted counts what a closed or listed buy store or workshop session did (countBought,
	// the craft fees): nothing; called for a kind other than the sell store.
	Counted func(k Kind)
	// Ended ends a session of another kind (craft.end, the buy session, the products' markup):
	// nothing.
	Ended func()
	// Publish adds what a buy store's or workshop's listing holds beyond the sell rows, and
	// sets the listing's kind (publishListing): nothing.
	Publish func(l *Listing)
}

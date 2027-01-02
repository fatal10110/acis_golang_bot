package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/chat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/clan"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/inspect"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// The valuables' entry (docs/new-brain.md sections 1 and 5, docs/new-brain/valuables.md): the row
// "valuables" of the play table (after "loot", before "store"), the errand "valuables" (a counted
// one: the status does not name it), the calls before the first rule that derive the ledger's units
// and end a round an earlier session left open (syncValuables, endStaleRound), the handlers of the
// trade's end (valuableSale, before the world applies SendTradeDone) and of the answers to the
// round's own trade request (invite), the wake source of the whisper replies, and the responder
// rule "chat" asks.
//
// It sets what the packages around it read of it: loot's, the shop's, the warehouse's, trade's and
// clan's valuable tests, the shop's and the warehouse's deposit fees, the warehouse's deposit marks,
// trade's goods, unit, agreed deal, settling round and sent request, the status's ledger, the
// inspect's held valuables, the orders' whisper hook and the chat's responder. What it reads of the
// store and the project, which are not on the new brain, is its Hooks, each off.
func init() {
	register(featureEntry{place: "valuables", feature: botclient.FeatureValuables, tags: []string{"valuables"}, wire: wireValuables})
}

func wireValuables(b *Brain) {
	wh, g := peek[*warehouse.Warehouse](b, "warehouse"), peek[*gear.Gear](b, "gear")
	sh, cl := peek[*shop.Shop](b, "shop"), peek[*clan.Clan](b, "clan")
	or, cb := peek[*orders.Orders](b, "orders"), peek[*combat.Combat](b, "combat")
	book := b.cfg.Valuables()
	if book == nil {
		book = botclient.NewValuables()
		b.cfg.SetValuables(book)
	}
	// The gear the bot would wear, or keep to wear or for a set: what the valuable test leaves out.
	var wears func(it botclient.Item) bool
	if g != nil {
		wears = func(it botclient.Item) bool {
			w := g.Worn()
			return g.Upgrade(it, &w) || g.FallsBack(it) || g.KeepsForSet(it)
		}
	}
	// The persona's own keep hook, never the clan member's that wraps it.
	ownHold := func(it botclient.Item) botclient.Hold { return view.Hold(b.world, &b.cfg.Persona, it) }
	if cl != nil {
		ownHold = cl.OwnHold
	}
	var keepPass func() func(id int32) bool
	if sh != nil {
		keepPass = func() func(id int32) bool { return sh.KeepPass().Keeps }
	}
	v := valueOf(b, "valuables", func() *valuables.Valuables {
		return valuables.New(valuables.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Book: book,
			Walker: b.walker(), Warehouse: wh, Metrics: b.metrics, Rand: b.rng,
			Gate:     func(now time.Time) bool { return b.pace.Allow(botclient.GateChat, now) },
			KeepPass: keepPass, OwnHold: ownHold, Wears: wears, CastPending: cb.CastPending,
			Followed: or.Followed, Assisted: or.Assisted, LeaderCalls: or == nil, Errand: b.errandActive,
		})
	})
	v.Wire()
	b.addErrand(v.Errand())
	b.supplyRule(botclient.FeatureValuables, "valuables", rule{run: v.Rule})
	b.supplyCall("syncValuables", v.Sync)
	b.supplyCall("endStaleRound", v.EndStale)
	handleKind(b, "valuableSale", func(e botclient.SendTradeDone, _ time.Time) { v.Done(e) })
	b.handle("invite", func(ev any, _ time.Time) { v.Answered(ev.(botclient.Event)) }, botclient.SystemMessage{}, botclient.TradeStart{})
	b.wakes = append(b.wakes, wakeSource{name: "whisper", due: v.Due, spend: v.Spend})

	peek[*chat.Chat](b, "chat").SetResponder(v.Whisper, v.WhisperSent)
	if h := peek[*orders.Orders](b, "orders").Hooks(); h != nil {
		h.WhisperHeard = v.Heard
	}
	if h := peek[*loot.Loot](b, "loot").Hooks(); h != nil {
		h.Valuable = v.Valuable
	}
	if h := sh.Hooks(); h != nil {
		h.Valuable, h.ValuableFees = v.Valuable, v.Fees
	}
	if h := wh.Hooks(); h != nil {
		h.Valuable, h.ValuableFees, h.MarkDeposited = v.Valuable, v.Fees, book.MarkDeposited
	}
	if h := cl.Hooks(); h != nil {
		h.Valuable, h.ValuableUnworn = v.Valuable, v.ValuableUnworn
	}
	if h := peek[*trade.Trade](b, "trade").Hooks(); h != nil {
		h.Valuable, h.ValuableGoods, h.ValuableUnit = v.Valuable, v.Goods, v.Unit
		h.AgreedDeal, h.RoundSettle, h.InviteSent = v.AgreedDeal, v.Settling, v.InviteSent
	}
	if h := peek[*status.Status](b, "status").Hooks(); h != nil {
		h.Ledger = v.Ledger
	}
	if h := peek[*inspect.Inspect](b, "inspect").Hooks(); h != nil {
		h.Valuables = v.Held
	}
}

// errandActive reports whether the errand called name of the kernel's list is under way: what the
// valuables' state checks read of the errands below it (docs/new-brain/valuables.md).
func (b *Brain) errandActive(name string) bool {
	for _, e := range b.errands {
		if e.Name() == name && e.Active() {
			return true
		}
	}
	return false
}

package dyes

import (
	"log/slog"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/henna"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Action is botclient's, named here for the signatures.
type Action = botclient.Action

// ErrandName is the errand's name, which the kernel's list takes (errandOrder)
// and the status shows.
const ErrandName = "dyes"

// replyTimeout is how long the errand waits for the answer to its last request: the
// draw window for the Symbol Maker's Draw link, and HennaInfo then the InventoryUpdate
// for a draw or a removal. The server drops a draw of an unknown symbol and a removal of
// a symbol not worn in silence (network/henna.go drawHenna, deleteHenna). A second copy
// of botclient's dyeReplyTimeout, the one the present brain keeps.
const replyTimeout = 5 * time.Second

// drawCommand is the Symbol Maker page's link that opens the draw window
// (data/html/symbolmaker/SymbolMaker.htm; npc/folk_bypass.go answers it with
// HennaEquipList).
const drawCommand = "Draw"

// drawDyes is how many of a symbol's dye one draw takes.
const drawDyes int32 = henna.DrawAmount

// adenaID is the template of adena.
const adenaID int32 = 57

// The system messages of the Symbol Maker that refuse a draw or a removal
// (serverpackets/henna.go, systemmessage.go): second copies of botclient's.
const (
	msgNotEnoughAdena = 279
	msgNotEnoughItems = 351
	msgCantDrawSymbol = 899
	msgSymbolsFull    = 900
)

// Deps is what New takes.
type Deps struct {
	World *botclient.World
	// Persona is the bot's persona: the table, the makers, the reach and the rest are read
	// from its Dyes policy when the rule runs.
	Persona *botclient.Persona
	// Cfg holds the travel map the symbols, the dyes' prices and the makers' spawns are read
	// from (nil: nothing is planned).
	Cfg *botclient.BrainConfig
	// Build is the bot's build, the kit's dye table and the stats it values (nil: none).
	Build func() facts.Build
	// Visitor picks the maker and takes the visit on to its page.
	Visitor  *errand.Visitor
	Recorder *errand.Recorder
	// Shop answers the adena the bot may spend (Reserve, Floor); nil is the shop off, which
	// answers 0.
	Shop *shop.Shop
	// Gear values the symbols by the gear model (ModelDyes, DyeGain); nil is the gear off,
	// which has no model: the table is drawn.
	Gear *gear.Gear
	Log  *slog.Logger
}

// Dyes is the Symbol Maker errand of one bot, owned by the brain's goroutine.
type Dyes struct {
	d Deps
	v errand.Visit
	// listed is set once the draw window came for the Draw link, list holding its symbols.
	listed bool
	list   []botclient.HennaRow
	// asked is the kind of the request whose answer is awaited (ActBypass for the Draw
	// link, ActHennaEquip, ActHennaUnequip), ActHold for none, and waitUntil when it is
	// given up on. answered is set once a draw's or a removal's HennaInfo came: the visit
	// then waits for the InventoryUpdate that follows it (task/inventoryupdates.go), so its
	// dye and adena counts are current.
	asked     botclient.ActionKind
	waitUntil time.Time
	answered  bool
	// retryAt is when the next visit may start after one that could not finish.
	retryAt time.Time
}

// New is the dyes errand of the bot d describes.
func New(d Deps) *Dyes { return &Dyes{d: d} }

// on reports whether the errand can run.
func (d *Dyes) on() bool { return d != nil && d.d.World != nil && d.d.Persona != nil }

// Active reports whether a visit to a maker runs. Off: false.
func (d *Dyes) Active() bool { return d != nil && d.v.Active() }

// end ends the visit.
func (d *Dyes) end() {
	d.v, d.listed, d.list = errand.Visit{}, false, nil
	d.asked, d.waitUntil, d.answered = botclient.ActHold, time.Time{}, false
}

// backOff ends the visit and leaves the makers alone for dur.
func (d *Dyes) backOff(now time.Time, dur time.Duration) {
	d.end()
	d.retryAt = now.Add(dur)
}

// giveUp records that the visit stopped at s, and why.
func (d *Dyes) giveUp(s errand.Step, why errand.Reason) {
	d.d.Recorder.GiveUp(errand.Dyes, s, why)
}

// Teleported ends the visit a loading-screen teleport cut short (the handler dyesWarp),
// its maker not shunned: the bot is far from it, and a removal or a draw goes out only
// from a new visit to a maker near where it landed (#1310). Off: nothing.
func (d *Dyes) Teleported() {
	if d != nil {
		d.end()
	}
}

// Sent records a packet of the visit that went out at now (the sent hook dyesSent): the
// Draw link awaits the draw window, a draw or a removal its HennaInfo. Off: nothing.
func (d *Dyes) Sent(a Action, now time.Time) {
	if !d.Active() {
		return
	}
	switch {
	case a.Kind() == botclient.ActBypass && a.Object() != 0 && a.Object() == d.v.Obj():
		d.asked, d.waitUntil, d.listed, d.list = botclient.ActBypass, now.Add(replyTimeout), false, nil
	case a.Kind() == botclient.ActHennaEquip || a.Kind() == botclient.ActHennaUnequip:
		d.asked, d.waitUntil, d.answered = a.Kind(), now.Add(replyTimeout), false
	}
	d.v.Sent(a, now)
}

// Rule is rule "dyes", a town errand (D15): with a worn symbol its class no longer uses,
// or the dyes and the fee of a symbol of its table in hand, the bot walks to a Symbol
// Maker and talks to it, as a player does, although the server does not require one. It
// removes the inactive symbols (RequestHennaUnequip), follows the page's Draw link and
// draws the table's symbols the window offers into its free slots (RequestHennaEquip).
// One request per answer: the draw window, or HennaInfo then the InventoryUpdate after
// it, waited for replyTimeout (HennaInfo alone settles the request at the timeout: the
// update may have come first).
// A refusal (CantDrawSymbol, SymbolsFull, YouNotEnoughAdena, NotEnoughItems), a silence, a
// page without the link or a maker not found ends the visit for RetryAfter. Since the
// server takes the adena before the dyes and answers a missing dye like a class refusal,
// the bot checks the class list, its dyes and its adena past the reserve before it sends.
// The Draw link passes the bypass gate; legs and clicks the frame pacer, a visit spending
// at most the visit clicks. Off: no match.
func (d *Dyes) Rule(now time.Time) (Action, bool) {
	if !d.on() {
		return Action{}, false
	}
	p := &d.d.Persona.Dyes
	if d.d.World.Self.InCombat || (!d.v.Active() && !d.start(now)) {
		return Action{}, false
	}
	if d.asked != botclient.ActHold {
		if now.Before(d.waitUntil) {
			return Action{}, true
		}
		if !d.answered {
			// Unanswered: the server dropped the request in silence.
			step := errand.StepRequest
			if d.asked == botclient.ActBypass {
				step = errand.StepLink
			}
			d.giveUp(step, errand.ReasonUnanswered)
			d.backOff(now, p.RetryAfter)
			return Action{}, false
		}
		// HennaInfo came but no InventoryUpdate after it: the server flushes inventory
		// updates from its own 333 ms ticker, so the update can come before HennaInfo
		// (task/inventoryupdates.go).
		d.asked, d.waitUntil, d.answered = botclient.ActHold, time.Time{}, false
	}
	v := &d.v
	if !v.Opened() && !d.listed {
		a, ok := d.d.Visitor.Approach(v, now)
		if !ok {
			d.giveUp(errand.StepTalk, v.Why())
			d.backOff(now, p.RetryAfter)
			return Action{}, false
		}
		return a, true
	}
	remove, draw := d.plan()
	if id, ok := d.nextRemoval(remove); ok {
		return unequipAction(id), true
	}
	if _, ok := d.nextDraw(draw, nil); !ok {
		// Nothing left to draw this visit.
		d.end()
		return Action{}, false
	}
	if !d.listed {
		if cmd := errand.NPCBypass(v.Obj(), drawCommand); d.d.World.Dialog.Has(cmd) {
			return errand.BypassTo(v.Obj(), cmd), true
		}
		d.giveUp(errand.StepPage, errand.ReasonNoLink)
		d.backOff(now, p.RetryAfter)
		return Action{}, false
	}
	if id, ok := d.nextDraw(draw, d.list); ok {
		return equipAction(id), true
	}
	// The window does not offer the symbol: the server does not let the class draw it.
	d.giveUp(errand.StepList, errand.ReasonNotOffered)
	d.backOff(now, p.RetryAfter)
	return Action{}, false
}

// due reports whether a visit has work: a removal or a draw the bot can pay for now.
func (d *Dyes) due() bool {
	remove, draw := d.plan()
	_, r := d.nextRemoval(remove)
	_, w := d.nextDraw(draw, nil)
	return r || w
}

// start starts a visit when one is due, at the nearest maker in sight, else at the
// nearest maker spawn within Reach, reporting whether it did.
func (d *Dyes) start(now time.Time) bool {
	p := &d.d.Persona.Dyes
	if now.Before(d.retryAt) || !d.due() {
		return false
	}
	v, ok := d.d.Visitor.Pick(p.Makers, p.Reach, now)
	if !ok {
		return false
	}
	d.end()
	d.v = v
	return true
}

// travel is the travel map, nil for none.
func (d *Dyes) travel() *botclient.TravelMap {
	if d.d.Cfg == nil {
		return nil
	}
	return d.d.Cfg.Travel
}

// carried is how many of item template id the bot carries.
func (d *Dyes) carried(id int32) int32 { return view.Carried(d.d.World, id) }

// adena is the adena the bot may spend at a Symbol Maker: its adena past the reserve (the
// trip home). Without a shop the reserve is 0.
func (d *Dyes) adena() int64 {
	return int64(d.carried(adenaID)) - d.d.Shop.Reserve()
}

// nextRemoval is the first symbol of remove whose removal, a fifth of its draw price, the
// bot can pay.
func (d *Dyes) nextRemoval(remove []datapack.Henna) (int32, bool) {
	for _, h := range remove {
		if int64(h.RemovePrice()) <= d.adena() {
			return int32(h.SymbolID), true
		}
	}
	return 0, false
}

// nextDraw is the first symbol of draw the bot can draw now: it carries drawDyes of its
// dye and can pay its price, and, when list is not nil, the draw window offers it.
func (d *Dyes) nextDraw(draw []datapack.Henna, list []botclient.HennaRow) (int32, bool) {
	for _, h := range draw {
		if d.carried(h.DyeID) < drawDyes || int64(h.DrawPrice) > d.adena() {
			continue
		}
		if list != nil && !slices.ContainsFunc(list, func(r botclient.HennaRow) bool { return r.SymbolID == int32(h.SymbolID) }) {
			continue
		}
		return int32(h.SymbolID), true
	}
	return 0, false
}

// equipAction draws symbolID.
func equipAction(symbolID int32) Action {
	var a Action
	a.SetKind(botclient.ActHennaEquip)
	a.SetPayload(botwire.EncodeRequestHennaEquip(symbolID))
	a.SetItem(symbolID)
	return a
}

// unequipAction removes the worn symbolID.
func unequipAction(symbolID int32) Action {
	var a Action
	a.SetKind(botclient.ActHennaUnequip)
	a.SetPayload(botwire.EncodeRequestHennaUnequip(symbolID))
	a.SetItem(symbolID)
	return a
}

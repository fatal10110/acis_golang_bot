package sevensigns

import (
	"bytes"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/multisell"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The priest stop (X19, docs/pvp/cp-potions.md "X19, the priest trip", D43): in a
// seal validation Dusk won, a Seven Signs member short of its CP stock turns its
// seal stones into Ancient Adena at a Dusk Priestess and buys CP potions with it
// from her multisell 500.

const (
	// itemAncientAdena is Ancient Adena, what the stone exchange pays and
	// multisell 500 takes.
	itemAncientAdena int32 = 5575
	// itemCPPotion and itemGreaterCPPotion are the CP potions of multisell 500
	// (items/5500-5599.xml), copies of pvp's.
	itemCPPotion        int32 = 5591
	itemGreaterCPPotion int32 = 5592
	// adenaID is the template id of adena.
	adenaID int32 = 57
)

// Links of the validation greeting (dusk_priest_2a, 2c) and of the stone exchange
// page (signs_16_dusk) the stop follows.
const (
	priestShop     = "multisell 500"   // "Purchase consumable items."
	priestExchange = "SevenSigns 16"   // "Exchange seal stones."
	priestAllStone = "SevenSigns 17 4" // "Exchange all seal stones."
)

// priestListID is the wire id of multisell 500, "Purchase consumable items"
// (multisell/500.xml; its npcs hold every Dusk Priestess): the hash of its name,
// 52469, which MultiSellList carries and MultiSellChoose sends back, never the
// number 500.
var priestListID = botwire.MultiSellListID("500")

// priestChooses caps the MultiSellChoose of a trip: the Greater CP row, then the
// plain one.
const priestChooses = 2

// priestRows are the CP rows of multisell 500 the stop trades, in order: the
// Greater CP Potion first, then the CP Potion for what is left; the CP Potions one
// unit is worth is pvp.CPUnits.
var priestRows = []int32{itemGreaterCPPotion, itemCPPotion}

// priestStep is where the priest stop is. The zero priestStep is no stop.
type priestStep uint8

const (
	priestNone priestStep = iota
	// priestExchanging: SevenSigns 16 went out, the exchange page awaited.
	priestExchanging
	// priestExchanged: SevenSigns 17 4 went out, its answer awaited, then the
	// priest is talked to again.
	priestExchanged
	// priestGreet: the talk after the exchange went out, the greeting awaited.
	priestGreet
	// priestTrip: multisell 500 went out; the trip to it runs (s.trip).
	priestTrip
)

// priestPays are the ingredients of the CP rows of multisell 500, adena aside (the
// castle tax, multisell.Trip.Entry).
var priestPays = []int32{itemAncientAdena}

// carried is how many of item the bot carries.
func (s *SevenSigns) carried(item int32) int32 { return view.Carried(s.d.World, item) }

// sealStones is how many seal stones of any color the bot carries.
func (s *SevenSigns) sealStones() int32 {
	return s.carried(itemBlueSealStone) + s.carried(itemGreenSealStone) + s.carried(itemRedSealStone)
}

// priestDue reports whether a priest stop is due at now: a member in a validation
// Dusk won (read lately), short of its CP stock (CPShort), holding seal stones or
// Ancient Adena, its last stop over signsFresh ago.
func (s *SevenSigns) priestDue(now time.Time) bool {
	return s.mode() && s.member && s.period == validation && s.fresh(now) && !now.Before(s.stopUntil) &&
		s.d.Pvp.CPShort() > 0 && (s.sealStones() > 0 || s.carried(itemAncientAdena) > 0)
}

// priestNext is the stop's next link on the priest's open page, "" when the stop
// ends or none is due. Only a page linking both multisell 500 and the stone
// exchange (2a, 2c) starts it or goes on to the list: the bot reads links, not
// text, and any other page ends the stop. It changes no state: the stop moves on
// once the link goes out (priestSent), so a link the pacer holds is offered again.
func (s *SevenSigns) priestNext(now time.Time) string {
	d := s.d.World.Dialog
	has := func(cmd string) bool { return d.Has(errand.NPCBypass(s.v.Obj(), cmd)) }
	greeting := has(priestShop) && has(priestExchange)
	switch s.step {
	case priestExchanging:
		if has(priestAllStone) {
			return priestAllStone
		}
		return ""
	case priestNone:
		if !greeting || !s.priestDue(now) {
			return ""
		}
		if s.sealStones() > 0 {
			return priestExchange
		}
	case priestTrip:
		// The trip re-opening the list after a silent drop.
		return s.trip.Link(d)
	case priestGreet:
		// The Ancient Adena the exchange paid is counted when the list is traded,
		// past the bypass gate: the InventoryUpdate that reports it comes within
		// the server's InventoryUpdateTick.
		if !greeting {
			return ""
		}
	default:
		return ""
	}
	return priestShop
}

// priestSent moves the stop on with a packet of the visit that went out at now,
// and only then, so a link, talk or choice the pacer holds is offered again: a
// link to where it goes, the first one starting the stop (one a signsFresh,
// however it ends); the talk after the stone exchange to the greeting; multisell
// 500 to the trip to it (multisell.Trip), which every packet then moves on; a
// MultiSellChoose past its row.
func (s *SevenSigns) priestSent(a Action, now time.Time) {
	link := func(cmd string) bool {
		return a.Kind() == botclient.ActBypass && bytes.Equal(a.Payload(), botwire.EncodeRequestBypassToServer(errand.NPCBypass(s.v.Obj(), cmd)))
	}
	start := func(step priestStep) {
		if s.step == priestNone {
			s.stopUntil = now.Add(signsFresh)
		}
		s.step = step
	}
	switch {
	case a.Kind() == botclient.ActMultiSellChoose:
		s.row++
	case a.Kind() == botclient.ActTalk:
		if s.step == priestExchanged {
			s.step = priestGreet
		}
	case link(priestAllStone):
		s.step = priestExchanged
	case link(priestExchange):
		start(priestExchanging)
	case link(priestShop) && s.step != priestTrip:
		start(priestTrip)
		s.trip.Start(s.v.Obj(), priestListID, []string{priestShop})
	}
	s.trip.Sent(a, now)
}

// talkAction is a click that talks to the NPC id selected, from from: a copy of
// botclient's (trainer.go) and errand's.
func talkAction(id int32, from botclient.Point) Action {
	var a Action
	a.SetKind(botclient.ActTalk)
	a.SetPayload(botwire.EncodeAction(id, from))
	a.SetObject(id)
	return a
}

// priestTalk talks to the priest again once the stone exchange answered, or once
// the trip lost the list in silence (multisell.Talk): neither page links
// multisell 500, and the server accepts it only as a link of the last page it sent
// (bypass.go). The talk also keeps the priestess the server's last selected NPC,
// whose list a MultiSellChoose must match.
func (s *SevenSigns) priestTalk(now time.Time) (Action, bool) {
	w := s.d.World
	o := w.Object(s.v.Obj())
	if o == nil || o.Dead || w.Target != s.v.Obj() {
		s.giveUp(errand.StepTalk, errand.ReasonLost)
		s.end(now, signsFresh)
		return Action{}, false
	}
	s.d.Walker.Talking(o.Position(now), now)
	return talkAction(s.v.Obj(), w.Self.Position(now)), true
}

// priestTrade runs the trip to multisell 500 once its link went out: awaiting the
// list and each answer (Trip.Waiting), a talk to re-open the list after a silent
// drop (the dropped row offered again), then one MultiSellChoose per confirmed
// answer, the Greater CP row then the plain one, at most priestChooses a trip, each
// passing the multisell gate. A refusal, a second silent drop, or no row with an
// amount left ends the stop; the next is due no sooner than signsFresh after this
// one started (stopUntil).
func (s *SevenSigns) priestTrade(now time.Time) (Action, bool) {
	t := &s.trip
	chose := t.Step() == multisell.Chose
	if t.Waiting(now) {
		return Action{}, true
	}
	switch t.Step() {
	case multisell.Talk:
		// A dropped choice traded nothing: its row (the one before s.row,
		// priestSent) is offered again on the re-opened list, its amount counted on
		// the holdings again. A list lost before any choice keeps the rows already
		// traded behind.
		if chose && s.row > 0 {
			s.row--
		}
		return s.priestTalk(now)
	case multisell.Listed:
		for i := s.row; t.Chooses() < priestChooses && i < len(priestRows); i++ {
			if e, n := s.priestAmount(priestRows[i]); n > 0 {
				if a, ok := t.Choose(s.d.World, e, n); ok {
					// The row moves on once the choice goes out (priestSent).
					s.row = i
					return a, true
				}
			}
		}
	}
	if t.Step() == multisell.Refused {
		s.giveUp(errand.StepRequest, errand.ReasonRefused)
	}
	s.end(now, signsFresh)
	return Action{}, false
}

// priestAmount is the received row of multisell 500 trading item for Ancient Adena
// (Trip.Entry), and how many units of it the stop buys: what the CP stock lacks
// (CPLack, itself bounded by the weight under Supply.BuyLoad) in whole units worth
// pvp.CPUnits CP Potions each, bounded by every ingredient the bot holds (the
// Ancient Adena, and the adena, the castle tax included, past the supply floor: the
// server shows them per unit, multisell.Entry.prepare), by the weight left under
// the weight limit, and by the server's caps (multisell.MaxAmount, one unit of a
// non-stackable row). 0 when the list has no such row.
func (s *SevenSigns) priestAmount(item int32) (*botclient.MultiSellEntry, int32) {
	e := s.trip.Entry([]int32{item}, priestPays)
	if e == nil || e.Products[0].Count <= 0 {
		return nil, 0
	}
	per := int64(pvp.CPUnits(item)) * int64(e.Products[0].Count)
	n := int64(s.d.Pvp.CPLack()) / per
	for _, in := range e.Ingredients {
		if in.Count <= 0 {
			continue
		}
		held := int64(s.carried(in.ItemID))
		if in.ItemID == adenaID {
			held -= s.d.Shop.Floor(needs.TierSupplies)
		}
		n = min(n, max(held, 0)/int64(in.Count))
	}
	if self := &s.d.World.Self; self.MaxLoad > 0 && s.d.Cfg != nil && s.d.Cfg.Travel != nil {
		if wt := int64(s.d.Cfg.Travel.Weights()[item]) * int64(e.Products[0].Count); wt > 0 {
			n = min(n, max(int64(self.MaxLoad)-int64(self.Load), 0)/wt)
		}
	}
	if !e.Stackable {
		n = min(n, 1)
	}
	return e, int32(min(n, multisell.MaxAmount))
}

// List takes a page of a multisell list for the priest stop's trip (the handler
// signsList).
func (s *SevenSigns) List(ev botclient.MultiSellList) {
	if s.Active() && s.step == priestTrip {
		s.trip.Page(ev)
	}
}

// Inventory and Message take an InventoryUpdate and a SystemMessage for the priest
// stop's trip: the answers to its MultiSellChoose (the handlers signsInventory and
// signsMessage).
func (s *SevenSigns) Inventory(ev botclient.InventoryUpdate) {
	if s.on() {
		s.trip.Inventory(ev)
	}
}

func (s *SevenSigns) Message(id int32) {
	if s.on() {
		s.trip.Message(id)
	}
}

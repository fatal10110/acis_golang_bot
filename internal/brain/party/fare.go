package party

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// The party fare (#970, owner decision; docs/parties/rooms.md "the fare"): a bot leader carrying a
// stranded member (carrying, #946) takes its gatekeeper trip like any leader, but before it walks to
// the gatekeeper it calls the fare of each carried member whose adena does not pay the trip's fees:
// the adena it is short of, a debt on the process's PartyClaims (bots of a bot party never whisper
// each other, D29). A bot of the party with adena to spare, the leader first in practice, takes the
// debt and hands the adena over by a trade inside the party; the carried member takes adena only and
// offers nothing. The giver keeps the trip's fees for itself and its own way back from the landing
// (Trip.WayBack). Once every carried member holds the fees the party jumps together. A debt nobody
// takes in fareClaimWait while no giver hands a fare over, a trade that fails, or a call not paid in
// fareWait a debt ends the trip: the leader plans none for fareRetry and takes the far walk.
//
// This file is the port of partyfare.go (party-fares, part of #1162 and #1163): the call and its
// bounds (FareHold, the trip's hook, whose record is Trip.Fare), the giver's rule (FareRule) and the
// trade's two sides (the trade's hooks PartnerTaken, Step and Sent, set from its wire). The claim table
// is botclient's, the registry is process-wide (#1091).
//
// Pacing: one trade request per debt, sent within inviteArrive of the receiver, its answer bounded by
// the server's request expiry (tradeRequestTimeout, the request book's one pending request per
// player); one adena add and one confirm a side (the frame pacer); a failed call holds the next for
// fareRetry, so a carried member meets at most one fare request per fareRetry. The server has no trade
// flood gate (network/floodprotector.go). The brain's goroutine owns the giver's record; the debts
// are PartyClaims.mu's.

const (
	// fareClaimWait is how long a fare call waits for a bot of the party to take a debt while no
	// giver hands a fare over: a giver takes the next debt once its hand-over settled, so the wait
	// restarts then.
	fareClaimWait = 15 * time.Second
	// fareWait bounds a fare call per debt it calls: the giver's walk to the receiver, its request's
	// answer (tradeRequestTimeout) and the trade, one hand-over after another (a live hand-over took
	// 37 s).
	fareWait = 2 * time.Minute
	// fareRetry is how long the leader plans no gatekeeper trip after a fare call failed: its party
	// takes the far walk.
	fareRetry = 10 * time.Minute

	// tradeRequestTimeout is how long the server keeps a trade request answerable, inviteArrive how
	// near its partner the bot walks to send one, and adenaID the template of adena.
	tradeRequestTimeout = botclient.TradeRequestTimeout
	inviteArrive        = botclient.TradeInviteArrive
	adenaID             = 57
)

// FareDeps are the dependencies of the fares and the crafting loot (embedded in Deps). Each nil is
// that feature off, and the answer is in its comment.
type FareDeps struct {
	// Recorder records the give-ups of the fare and the crafting hand-over; nil records none.
	Recorder *errand.Recorder
	// Loot answers whether a ground item fits the bot and queues the items the keeper gives back; nil:
	// nothing fits, and nothing is queued (the loot's keeper hooks are never set then).
	Loot *loot.Loot
	// Meter gives the bot's supplies, which its crafting items do not count; nil: none.
	Meter *usemeter.Meter
}

// FareHooks are what the fares and the crafting loot read from features above (embedded in Hooks).
type FareHooks struct {
	// Trading reports whether the trade is on, set by the trade's wire: false, and the bot sends no
	// trade request for a fare or a crafting gift (the member declines it with the trade off, and the
	// call fails into the far walk).
	Trading bool
	// HandLive reports whether the bot's own crafting hand-over is posted on the market board (the
	// trade's Hand().Rows is set): its board TTLs then bound what the bot keeps aside (the present
	// hand.rows != nil): false.
	HandLive func() bool
}

// fareGive is the bot's part as the giver of a fare (#970): the debt it took, owed to name (object id
// to), of amount, from adena past keep (the trip's fees and its way back); sent is when its trade
// request went out. passed is the member whose fare the bot last could not spare, logged once. The
// brain's goroutine owns it.
type fareGive struct {
	name   string
	to     int32
	amount int64
	keep   int64
	sent   time.Time
	passed string
}

// fareSide is what the fares and the crafting loot keep of the party.
type fareSide struct {
	d    FareDeps
	give fareGive
	loot craftLoot
}

// giveUp records the give-up of errand e at step for why.
func (p *Party) giveUp(e errand.ID, step errand.Step, why errand.Reason) {
	p.fare.d.Recorder.GiveUp(e, step, why)
}

// trading reports whether the bot may send a trade request for the party.
func (p *Party) trading() bool { return p.hooks.Trading }

// PurseTick publishes a carried bot's adena to its leader (fareShorts), the kernel's call before the
// first rule. Off: nothing.
func (p *Party) PurseTick() {
	if !p.active() {
		return
	}
	if c, name := p.cfg.PartyClaims, p.w.Self.Name; c != nil && name != "" && p.side.strand.carried {
		c.SetPurse(name, view.Adena(p.w))
	}
}

// FareHold reports whether the leader, its gatekeeper trip planned, holds it for the fares of its
// carried members (#970; trip's Hooks.FareHold, D71 row 29): it calls, once a trip, the fare of each
// living carried bot member whose adena is short of the trip's fees (fareShorts), and holds until each
// holds them. A debt nobody takes in fareClaimWait while no giver hands a fare over (a giver hands the
// debts over one after another), one whose trade failed, or a call not paid in fareWait a debt ends the
// trip, and the leader plans none for fareRetry (the far walk). Off: false.
func (p *Party) FareHold(now time.Time) bool {
	if !p.active() || p.trip == nil {
		return false
	}
	tr, c := p.trip, p.cfg.PartyClaims
	if tr.Follow() || c == nil || !view.LeadsBotParty(p.w, p.slot()) || !view.Carrying(p.w, p.cfg) {
		return false
	}
	self, f, log := p.w.Self.Name, tr.Fare(), p.side.logger()
	price := max(tr.Price(), int64(tr.Dest().Price()))
	shorts := p.fareShorts(price)
	if len(shorts) == 0 {
		if !f.At.IsZero() {
			log.Info("party fare: carried members hold the trip's fees", "price", price)
			c.DropFares(self, "")
			*f = trip.Fare{}
		}
		return false
	}
	if f.At.IsZero() {
		f.At, f.Idle, f.Calls = now, now, len(shorts)
		at := tr.Goal()
		if at == (Point{}) {
			at = tr.Dest().At()
		}
		for _, d := range shorts {
			c.CallFare(d.Name(), botclient.NewFareDebt(self, d.Receiver(), d.Amount(), price, at))
			log.Info("party fare: calling a carried member's fare", "member", d.Name(), "short", d.Amount(), "price", price)
		}
		return true
	}
	failed, untaken, busy, paid := c.FareState(self)
	if busy || paid != f.Paid {
		f.Idle, f.Paid = now, paid
	}
	idle := untaken && !busy && now.Sub(f.Idle) >= fareClaimWait
	if failed || idle || now.Sub(f.At) >= fareWait*time.Duration(f.Calls) {
		log.Info("party fare: no bot of the party pays the fare, far walk", "failed", failed, "untaken", untaken,
			"price", price, "adena", view.Adena(p.w))
		c.DropFares(self, "")
		why := errand.ReasonTimeout
		if failed {
			why = errand.ReasonUnsettled
		}
		p.giveUp(errand.Fare, errand.StepPost, why)
		tr.Unpaid(now.Add(fareRetry))
		tr.End(now, 0)
		p.spots.RetryAt(now)
		return false
	}
	return true
}

// fareShorts are the living carried bot members of the party the bot leads whose adena
// (PartyClaims.Purse) is short of price, each the debt of what it lacks.
func (p *Party) fareShorts(price int64) []botclient.NamedDebt {
	c, slot := p.cfg.PartyClaims, p.slot()
	var out []botclient.NamedDebt
	for id, m := range p.w.Party.Members {
		if !slotNames(slot, m.Name) || m.HP <= 0 {
			continue
		}
		if purse, ok := c.Purse(m.Name); ok && purse < price {
			out = append(out, botclient.NewNamedDebt(m.Name, botclient.NewFareDebt("", id, price-purse, 0, Point{})))
		}
	}
	return out
}

// partyLeaderName is the name of the leader of the bot's party: its own when it leads.
func (p *Party) partyLeaderName() string {
	pt := &p.w.Party
	if pt.LeaderID == p.w.Self.ObjectID {
		return p.w.Self.Name
	}
	if m := pt.Members[pt.LeaderID]; m != nil {
		return m.Name
	}
	return ""
}

// FareRule is a bot party bot's part as a fare's giver (#970), ahead of rules "leader" and "follow"
// (the row "fare"): it takes a debt of its party it can spare (takeFare), walks within inviteArrive of
// the receiver (in sight, else where the party window last reported it) and sends one trade request;
// the trade is the trade's (TradeStep). A request unanswered in tradeRequestTimeout, refused, or a trade
// that ends unsettled fails the debt (FareEvent): the leader then falls back to the far walk. A leader
// that gives its own call and neither sees the receiver nor knows where it stands holds no turn: only the
// trip planner's FareHold enforces the call's bounds (#1484). Off: no match.
func (p *Party) FareRule(now time.Time) (Action, bool) {
	if !p.active() {
		return Action{}, false
	}
	g, c, w := &p.fare.give, p.cfg.PartyClaims, p.w
	if c == nil {
		return Action{}, false
	}
	if !view.InBotParty(w, p.slot()) {
		if g.name != "" {
			p.fareFailed("left the party")
		}
		return Action{}, false
	}
	if g.name == "" && !p.takeFare() {
		return Action{}, false
	}
	d, ok := c.Fare(g.name)
	if !ok || d.Giver() != w.Self.ObjectID || d.Paid() || d.Failed() {
		*g = fareGive{}
		return Action{}, false
	}
	switch {
	case w.Trade.Open():
		return Action{}, true
	case !g.sent.IsZero():
		if now.Sub(g.sent) < tradeRequestTimeout {
			return Action{}, true
		}
		p.giveUp(errand.Fare, errand.StepRequest, errand.ReasonUnanswered)
		p.fareFailed("no answer")
		return Action{}, false
	case w.Self.InCombat:
		return Action{}, false
	case !p.trading():
		p.fareFailed("the trade is off")
		return Action{}, false
	}
	var to Point
	if o := w.Objects[g.to]; o != nil && o.Kind == botclient.KindPlayer {
		to = o.Position(now)
	} else if m := w.Party.Members[g.to]; m != nil && !m.PosAt.IsZero() {
		to = m.Pos
	} else {
		// Neither in sight nor reported yet: the call's fareWait bounds the wait, which FareHold
		// enforces from the leader's trip. A leader that gives its own call must not hold the turn,
		// or that trip never runs (#1484); a member holds it, its leader's call ends it.
		return Action{}, !view.LeadsBotParty(w, p.slot())
	}
	walker := p.follow.d.Walker
	if walker == nil {
		return Action{}, false
	}
	a, st := walker.GoTo(to, inviteArrive, walk.Place, now)
	switch st {
	case walk.Walking:
		return a, true
	case walk.Arrived:
		if w.Objects[g.to] != nil {
			return botclient.TradeRequestAction(g.to), true
		}
		// At the reported place and still out of sight: the same wait, bounded the same way.
		return Action{}, !view.LeadsBotParty(w, p.slot())
	}
	p.giveUp(errand.Fare, errand.StepWalk, errand.ReasonUnreachable)
	p.fareFailed("no walk to the member")
	return Action{}, false
}

// takeFare takes the first debt of the bot's party whose amount the bot's adena past the trip's fees
// and its own way back from the landing (Trip.WayBack) covers. A carried bot, one in a store or with
// karma (the server may refuse its trade, and it takes no gatekeeper) takes none. It reports whether it
// took one.
func (p *Party) takeFare() bool {
	c, w, h := p.cfg.PartyClaims, p.w, &p.hooks
	if p.side.strand.carried || w.Self.Dead || w.Self.InCombat || w.Self.Karma > 0 ||
		h.StoreOpen != nil && h.StoreOpen() || w.Self.StoreType != 0 {
		return false
	}
	leader := p.partyLeaderName()
	if leader == "" {
		return false
	}
	g, log, adena := &p.fare.give, p.side.logger(), view.Adena(w)
	for _, d := range c.OpenFares(leader) {
		back, ok := p.trip.WayBack(d.At())
		keep := d.Price() + back
		if !ok || adena-keep < d.Amount() {
			if g.passed != d.Name() {
				g.passed = d.Name()
				log.Info("party fare: cannot spare a carried member's fare", "member", d.Name(), "amount", d.Amount(),
					"adena", adena, "price", d.Price(), "way_back", back, "way_back_known", ok)
			}
			continue
		}
		if !c.TakeFare(d.Name(), leader, w.Self.ObjectID) {
			continue
		}
		*g = fareGive{name: d.Name(), to: d.Receiver(), amount: d.Amount(), keep: keep}
		log.Info("party fare: handing a carried member its fare", "member", d.Name(), "amount", d.Amount(),
			"adena", adena, "keeps", keep)
		return true
	}
	return false
}

// fareFailed fails the bot's debt and forgets it.
func (p *Party) fareFailed(why string) {
	g := &p.fare.give
	if c := p.cfg.PartyClaims; c != nil {
		c.SettleFare(g.name, p.w.Self.ObjectID, false)
	}
	p.side.logger().Info("party fare: hand-over failed", "member", g.name, "why", why)
	*g = fareGive{}
}

// fareSent records the giver's trade request to partner at now.
func (p *Party) fareSent(partner int32, now time.Time) {
	if g := &p.fare.give; g.name != "" && g.to == partner && g.sent.IsZero() {
		g.sent = now
	}
}

// FareEvent moves the giver's hand-over on with ev, before the world applies it (the handler "fare"): a
// settled trade with its receiver pays the debt, an unsettled one or a refusal of its request fails it.
// The give-up it records reads no time. Off: nothing.
func (p *Party) FareEvent(ev botclient.Event) {
	if !p.active() {
		return
	}
	g := &p.fare.give
	if g.name == "" || g.sent.IsZero() {
		return
	}
	switch e := ev.(type) {
	case botclient.SendTradeDone:
		if !e.Success || p.w.Trade.PartnerID != g.to {
			p.giveUp(errand.Fare, errand.StepRequest, errand.ReasonUnsettled)
			p.fareFailed("trade not settled")
			return
		}
		p.cfg.PartyClaims.SettleFare(g.name, p.w.Self.ObjectID, true)
		p.side.logger().Info("party fare: handed", "member", g.name, "amount", g.amount)
		*g = fareGive{}
	case botclient.SystemMessage:
		if !p.w.Trade.Open() && botclient.TradeRequestRefused(e.ID) {
			p.giveUp(errand.Fare, errand.StepRequest, errand.ReasonRefused)
			p.fareFailed("request refused")
		}
	}
}

// fareFrom reports whether partner is the giver of the fare owed to the bot: the bot accepts its trade
// request.
func (p *Party) fareFrom(partner int32) bool {
	c := p.cfg.PartyClaims
	if c == nil || !p.side.strand.carried {
		return false
	}
	d, ok := c.Fare(p.w.Self.Name)
	return ok && d.Giver() == partner && !d.Paid() && !d.Failed()
}

// PartnerTaken reports whether partner is the debtor of a party fare or the member the bot's crafting
// gift is for (the trade's Hooks.PartnerTaken): its request is accepted. Off: false.
func (p *Party) PartnerTaken(partner int32, now time.Time) bool {
	if !p.active() {
		return false
	}
	return p.fareFrom(partner) || view.CraftGiveFrom(p.w, p.cfg, partner, now)
}

// fareTrade reports whether the open trade hands a fare over, and whether the bot gives it.
func (p *Party) fareTrade() (giver, ok bool) {
	partner := p.w.Trade.PartnerID
	if g := &p.fare.give; g.name != "" && g.to == partner {
		return true, true
	}
	return false, p.fareFrom(partner)
}

// TradeStep is the bot's next move in the open trade when it is a fare's or a crafting gift's (the
// trade's Hooks.Step); ok is false for any other trade. Off: not a fare's trade.
func (p *Party) TradeStep(now time.Time) (Action, bool) {
	if !p.active() {
		return Action{}, false
	}
	if giver, ok := p.fareTrade(); ok {
		return p.fareStep(giver, now), true
	}
	if giver, ok := p.craftGiveTrade(now); ok {
		return p.craftGiveStep(giver, now), true
	}
	return Action{}, false
}

// TradeSent tells the fares and the crafting gift a TradeRequest to partner went out at now (the trade's
// Hooks.Sent). Off: nothing.
func (p *Party) TradeSent(partner int32, now time.Time) {
	if !p.active() {
		return
	}
	p.fareSent(partner, now)
	p.craftGiveSent(partner, now)
}

// fareStep is the bot's next move in a fare's trade. The giver adds the debt's adena in one row, from
// adena past what it keeps, takes nothing, and confirms once its row is in; the receiver offers nothing,
// takes adena only, and confirms after the giver did. Each confirms only within range. Anything else, a
// timeout or a fight cancels the trade.
func (p *Party) fareStep(giver bool, now time.Time) Action {
	t, w := &p.w.Trade, p.w
	if (p.p.Trade.Timeout > 0 && now.Sub(t.At) >= p.p.Trade.Timeout) || w.Self.InCombat {
		return botclient.TradeCancelAction()
	}
	if !giver {
		for _, it := range t.Other {
			if it.TemplateID != adenaID {
				return botclient.TradeCancelAction()
			}
		}
		if len(t.Own) > 0 {
			return botclient.TradeCancelAction()
		}
		if t.OwnOk || t.Confirmed() || !t.OtherOk || len(t.Other) == 0 || !view.InTradeRange(w, t.PartnerID, now) {
			return Action{}
		}
		return botclient.TradeConfirmAction()
	}
	g := &p.fare.give
	if len(t.Other) > 0 || len(t.Own) > 1 || len(t.Own) == 1 && (t.Own[0].TemplateID != adenaID || int64(t.Own[0].Count) != g.amount) {
		return botclient.TradeCancelAction()
	}
	if t.Added() == 0 {
		if t.OtherOk || view.Adena(w)-g.keep < g.amount {
			return botclient.TradeCancelAction()
		}
		for _, row := range t.Offerable {
			if row.TemplateID == adenaID && int64(row.Count) >= g.amount {
				return botclient.AddTradeItemAction(botclient.TradeItem{ObjectID: row.ObjectID, TemplateID: adenaID, Count: int32(g.amount)})
			}
		}
		return botclient.TradeCancelAction()
	}
	if t.OwnOk || t.Confirmed() || len(t.Own) == 0 {
		return Action{}
	}
	if !view.InTradeRange(w, t.PartnerID, now) {
		return p.fareCloser(t.PartnerID, now)
	}
	return botclient.TradeConfirmAction()
}

// fareCloser walks the giver back within inviteArrive of its receiver, which stands beyond the trade's
// range: a receiver that accepts while it still walks after its leader ends its walk out of range, and
// the server refuses a confirm past it (network/trade.go handleTradeDone) but cancels no trade for a
// move. A receiver out of sight holds the giver until the trade's timeout cancels it.
func (p *Party) fareCloser(partner int32, now time.Time) Action {
	o := p.w.Objects[partner]
	if o == nil || p.follow.d.Walker == nil {
		return Action{}
	}
	if a, st := p.follow.d.Walker.GoTo(o.Position(now), inviteArrive, walk.Place, now); st == walk.Walking {
		return a
	}
	return Action{}
}

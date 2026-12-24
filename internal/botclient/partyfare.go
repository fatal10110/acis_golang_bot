package botclient

import "time"

// The party fare (#970, owner decision): a bot leader carrying a stranded
// member (carrying, #946) takes its gatekeeper trip like any leader, but
// before it walks to the gatekeeper it calls the fare of each carried
// member whose adena does not pay the trip's fees: the adena it is short
// of, a debt on the process's PartyClaims (bots of a bot party never
// whisper each other, D29). A bot of the party with adena to spare, the
// leader first in practice, takes the debt and hands the adena over by a
// trade inside the party; the carried member takes adena only and offers
// nothing. The giver keeps the trip's fees for itself and its own way back
// from the landing (wayBack). Once every carried member holds the fees the
// party jumps together (partyTripEvent asks a carried member the fee only).
// A debt nobody takes in fareClaimWait while no giver hands a fare over,
// a trade that fails, or a call not paid in fareWait a debt ends the trip: the leader plans none for fareRetry and
// takes the far walk on a route safe for its lowest member (claimFar).
//
// Pacing: one trade request per debt, sent within inviteArrive of the
// receiver, its answer bounded by the server's request expiry
// (tradeRequestTimeout, the request slot of one pending request per player,
// request/book.go); one adena add and one confirm a side (the frame pacer);
// a failed call holds the next for fareRetry, so a carried member meets at
// most one fare request per fareRetry. The server has no trade flood gate
// (network/floodprotector.go).

const (
	// fareClaimWait is how long a fare call waits for a bot of the party to
	// take a debt while no giver hands a fare over: a giver takes the next
	// debt once its hand-over settled, so the wait restarts then.
	fareClaimWait = 15 * time.Second
	// fareWait bounds a fare call per debt it calls: the giver's walk to
	// the receiver, its request's answer (tradeRequestTimeout) and the
	// trade, one hand-over after another (a live hand-over took 37 s).
	fareWait = 2 * time.Minute
	// fareRetry is how long the leader plans no gatekeeper trip after a fare
	// call failed: its party takes the far walk.
	fareRetry = 10 * time.Minute
)

// fareDebt is the fare a bot party owes a carried member (#970): called by
// its leader, taken by a giver. PartyClaims.mu owns it.
type fareDebt struct {
	// leader is the calling leader's name; receiver the carried member's
	// object id.
	leader   string
	receiver int32
	// amount is the adena the giver hands over; price is the trip's fees,
	// which the giver keeps for its own jumps, and at where the trip ends
	// (the spot the party heads for, else its first landing), from which
	// it keeps its way back (wayBack).
	amount, price int64
	at            Point
	// giver is the taker's object id, 0 while none took it; paid and
	// failed end it.
	giver        int32
	paid, failed bool
}

// namedDebt is a debt and its receiver's name.
type namedDebt struct {
	name string
	fareDebt
}

// Purse is the adena the carried bot named name carries, and whether it is
// carried.
func (c *PartyClaims) Purse(name string) (int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a, ok := c.carried[name]
	return a, ok
}

// SetPurse records the adena of the carried bot named name.
func (c *PartyClaims) SetPurse(name string, adena int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.carried[name]; ok {
		c.carried[name] = adena
	}
}

// CallFare posts d, owed to the bot named name.
func (c *PartyClaims) CallFare(name string, d fareDebt) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fares[name] = d
}

// Fare is the debt owed to the bot named name.
func (c *PartyClaims) Fare(name string) (fareDebt, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.fares[name]
	return d, ok
}

// OpenFares are leader's debts nobody took yet.
func (c *PartyClaims) OpenFares(leader string) []namedDebt {
	c.mu.Lock()
	defer c.mu.Unlock()
	var open []namedDebt
	for name, d := range c.fares {
		if d.leader == leader && d.giver == 0 && !d.failed {
			open = append(open, namedDebt{name: name, fareDebt: d})
		}
	}
	return open
}

// TakeFare gives the debt owed to name, called by leader, to giver; false
// when it is gone or taken.
func (c *PartyClaims) TakeFare(name, leader string, giver int32) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.fares[name]
	if !ok || d.leader != leader || d.giver != 0 || d.failed {
		return false
	}
	d.giver = giver
	c.fares[name] = d
	return true
}

// SettleFare ends giver's debt owed to name, paid or failed.
func (c *PartyClaims) SettleFare(name string, giver int32, paid bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if d, ok := c.fares[name]; ok && d.giver == giver {
		d.paid, d.failed = paid, !paid
		c.fares[name] = d
	}
}

// FareState reports whether one of leader's debts failed, whether one is
// untaken, whether one is in a giver's hands, taken and not settled, and
// how many are paid.
func (c *PartyClaims) FareState(leader string) (failed, untaken, busy bool, paid int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, d := range c.fares {
		if d.leader == leader {
			failed = failed || d.failed
			untaken = untaken || d.giver == 0
			busy = busy || d.giver != 0 && !d.paid && !d.failed
			if d.paid {
				paid++
			}
		}
	}
	return failed, untaken, busy, paid
}

// DropFares drops leader's debts, or the one owed to name with name set.
func (c *PartyClaims) DropFares(leader, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for n, d := range c.fares {
		if d.leader == leader && (name == "" || n == name) {
			delete(c.fares, n)
		}
	}
}

// fareGive is the bot's part as the giver of a fare (#970): the debt it
// took, owed to name (object id to), of amount, from adena past keep (the
// trip's fees and its way back); sent is when its trade request went out.
// passed is the member whose fare the bot last could not spare, logged
// once. The brain loop owns it.
type fareGive struct {
	name   string
	to     int32
	amount int64
	keep   int64
	sent   time.Time
	passed string
}

// purseTick publishes a carried bot's adena to its leader (fareShorts).
func (b *Brain) purseTick() {
	if c, name := b.cfg.PartyClaims, b.world.Self.Name; c != nil && name != "" && b.partyStrand.carried {
		c.SetPurse(name, b.adena())
	}
}

// fareHold reports whether the leader, its gatekeeper trip planned, holds
// it for the fares of its carried members (#970): it calls, once a trip,
// the fare of each living carried bot member whose adena is short of the
// trip's fees (fareShorts), and holds until each holds them. A debt nobody
// takes in fareClaimWait while no giver hands a fare over (a giver hands
// the debts over one after another), one whose trade failed, or a call
// not paid in fareWait a debt ends the trip, and the leader plans none for
// fareRetry (claimSpot takes the far walk, claimFar).
func (b *Brain) fareHold(now time.Time) bool {
	tr, c := &b.trip, b.cfg.PartyClaims
	if tr.follow || c == nil || !b.leadsBotParty() || !b.carrying() {
		return false
	}
	self := b.world.Self.Name
	price := max(tr.price, int64(tr.dest.price))
	shorts := b.fareShorts(price)
	if len(shorts) == 0 {
		if !tr.fareAt.IsZero() {
			b.log.Info("party fare: carried members hold the trip's fees", "price", price)
			c.DropFares(self, "")
			tr.fareAt, tr.fareIdle, tr.fares, tr.farePaid = time.Time{}, time.Time{}, 0, 0
		}
		return false
	}
	if tr.fareAt.IsZero() {
		tr.fareAt, tr.fareIdle, tr.fares = now, now, len(shorts)
		for _, d := range shorts {
			d.leader, d.price, d.at = self, price, tr.goal
			if d.at == (Point{}) {
				d.at = tr.dest.at
			}
			c.CallFare(d.name, d.fareDebt)
			b.log.Info("party fare: calling a carried member's fare", "member", d.name, "short", d.amount, "price", price)
		}
		return true
	}
	failed, untaken, busy, paid := c.FareState(self)
	if busy || paid != tr.farePaid {
		tr.fareIdle, tr.farePaid = now, paid
	}
	idle := untaken && !busy && now.Sub(tr.fareIdle) >= fareClaimWait
	if failed || idle || now.Sub(tr.fareAt) >= fareWait*time.Duration(tr.fares) {
		b.log.Info("party fare: no bot of the party pays the fare, far walk", "failed", failed, "untaken", untaken,
			"price", price, "adena", b.adena())
		c.DropFares(self, "")
		why := reasonTimeout
		if failed {
			why = reasonUnsettled
		}
		b.giveUp(errandFare, stepPost, why, now)
		tr.unpaidUntil = now.Add(fareRetry)
		tr.end(now, 0)
		b.spot.retryAt = now
		return false
	}
	return true
}

// fareShorts are the living carried bot members of the party the bot leads
// whose adena (PartyClaims.purse) is short of price, each the debt of what
// it lacks.
func (b *Brain) fareShorts(price int64) []namedDebt {
	c, slot := b.cfg.PartyClaims, b.cfg.link.party
	var out []namedDebt
	for id, m := range b.world.Party.Members {
		if !slotNames(slot, m.Name) || m.HP <= 0 {
			continue
		}
		if purse, ok := c.Purse(m.Name); ok && purse < price {
			out = append(out, namedDebt{name: m.Name, fareDebt: fareDebt{receiver: id, amount: price - purse}})
		}
	}
	return out
}

// partyLeaderName is the name of the leader of the bot's party: its own
// when it leads.
func (b *Brain) partyLeaderName() string {
	p := &b.world.Party
	if p.LeaderID == b.world.Self.ObjectID {
		return b.world.Self.Name
	}
	if m := p.Members[p.LeaderID]; m != nil {
		return m.Name
	}
	return ""
}

// ruleFare is a bot party bot's part as a fare's giver (#970), ahead of
// rules "leader" and "follow": it takes a debt of its party it can spare
// (takeFare), walks within inviteArrive of the receiver (in sight, else
// where the party window last reported it) and sends one trade request;
// the trade is rule 2's (fareStep). A request unanswered in
// tradeRequestTimeout, refused, or a trade that ends unsettled fails the
// debt (fareEvent): the leader then falls back to the far walk.
func (b *Brain) ruleFare(now time.Time) (Action, bool) {
	g, c, w := &b.give, b.cfg.PartyClaims, b.world
	if c == nil {
		return Action{}, false
	}
	if !b.inBotParty() {
		if g.name != "" {
			b.fareFailed("left the party")
		}
		return Action{}, false
	}
	if g.name == "" && !b.takeFare() {
		return Action{}, false
	}
	d, ok := c.Fare(g.name)
	if !ok || d.giver != w.Self.ObjectID || d.paid || d.failed {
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
		b.giveUp(errandFare, stepRequest, reasonUnanswered, now)
		b.fareFailed("no answer")
		return Action{}, false
	case w.Self.InCombat:
		return Action{}, false
	}
	var to Point
	if o := w.Objects[g.to]; o != nil && o.Kind == KindPlayer {
		to = o.Position(now)
	} else if m := w.Party.Members[g.to]; m != nil && !m.PosAt.IsZero() {
		to = m.Pos
	} else {
		// Neither in sight nor reported yet: the call's fareWait bounds the
		// wait, which fareHold enforces from the leader's trip. A leader that
		// gives its own call must not hold the turn, or that trip never runs
		// (#1484); a member holds it, its leader's call ends it.
		return Action{}, !b.leadsBotParty()
	}
	a, st := b.goTo(to, inviteArrive, walkPlace, now)
	switch st {
	case walkWalking:
		return a, true
	case walkArrived:
		if b.world.Objects[g.to] != nil {
			return tradeRequestAction(g.to), true
		}
		// At the reported place and still out of sight: the same wait, bounded
		// the same way.
		return Action{}, !b.leadsBotParty()
	}
	b.giveUp(errandFare, stepWalk, reasonUnreachable, now)
	b.fareFailed("no walk to the member")
	return Action{}, false
}

// takeFare takes the first debt of the bot's party whose amount the bot's
// adena past the trip's fees and its own way back from the landing
// (wayBack) covers. A carried bot, one in a store or with karma (the
// server may refuse its trade, and it takes no gatekeeper) takes none. It
// reports whether it took one.
func (b *Brain) takeFare() bool {
	c, w := b.cfg.PartyClaims, b.world
	if b.partyStrand.carried || w.Self.Dead || w.Self.InCombat || w.Self.Karma > 0 || b.store.active() || w.Self.StoreType != 0 {
		return false
	}
	leader := b.partyLeaderName()
	if leader == "" {
		return false
	}
	for _, d := range c.OpenFares(leader) {
		back, ok := b.wayBack(d.at)
		keep := d.price + back
		if !ok || b.adena()-keep < d.amount {
			if b.give.passed != d.name {
				b.give.passed = d.name
				b.log.Info("party fare: cannot spare a carried member's fare", "member", d.name, "amount", d.amount,
					"adena", b.adena(), "price", d.price, "way_back", back, "way_back_known", ok)
			}
			continue
		}
		if !c.TakeFare(d.name, leader, w.Self.ObjectID) {
			continue
		}
		b.give = fareGive{name: d.name, to: d.receiver, amount: d.amount, keep: keep}
		b.log.Info("party fare: handing a carried member its fare", "member", d.name, "amount", d.amount,
			"adena", b.adena(), "keeps", keep)
		return true
	}
	return false
}

// fareFailed fails the bot's debt and forgets it.
func (b *Brain) fareFailed(why string) {
	g := &b.give
	if c := b.cfg.PartyClaims; c != nil {
		c.SettleFare(g.name, b.world.Self.ObjectID, false)
	}
	b.log.Info("party fare: hand-over failed", "member", g.name, "why", why)
	*g = fareGive{}
}

// fareSent records the giver's trade request to partner at now.
func (b *Brain) fareSent(partner int32, now time.Time) {
	if g := &b.give; g.name != "" && g.to == partner && g.sent.IsZero() {
		g.sent = now
	}
}

// fareEvent moves the giver's hand-over on with ev, before the world
// applies it: a settled trade with its receiver pays the debt, an unsettled
// one or a refusal of its request fails it. The give-up it records reads no
// time (giveUp).
func (b *Brain) fareEvent(ev Event) {
	g := &b.give
	if g.name == "" || g.sent.IsZero() {
		return
	}
	switch e := ev.(type) {
	case SendTradeDone:
		if !e.Success || b.world.Trade.PartnerID != g.to {
			b.giveUp(errandFare, stepRequest, reasonUnsettled, time.Time{})
			b.fareFailed("trade not settled")
			return
		}
		b.cfg.PartyClaims.SettleFare(g.name, b.world.Self.ObjectID, true)
		b.log.Info("party fare: handed", "member", g.name, "amount", g.amount)
		*g = fareGive{}
	case SystemMessage:
		if !b.world.Trade.Open() && tradeRequestRefusals[e.ID] {
			b.giveUp(errandFare, stepRequest, reasonRefused, time.Time{})
			b.fareFailed("request refused")
		}
	}
}

// fareFrom reports whether partner is the giver of the fare owed to the
// bot: the bot accepts its trade request.
func (b *Brain) fareFrom(partner int32) bool {
	c := b.cfg.PartyClaims
	if c == nil || !b.partyStrand.carried {
		return false
	}
	d, ok := c.Fare(b.world.Self.Name)
	return ok && d.giver == partner && !d.paid && !d.failed
}

// fareTrade reports whether the open trade hands a fare over, and whether
// the bot gives it.
func (b *Brain) fareTrade() (giver, ok bool) {
	partner := b.world.Trade.PartnerID
	if g := &b.give; g.name != "" && g.to == partner {
		return true, true
	}
	return false, b.fareFrom(partner)
}

// fareStep is the bot's next move in a fare's trade. The giver adds the
// debt's adena in one row, from adena past what it keeps, takes nothing,
// and confirms once its row is in; the receiver offers nothing, takes
// adena only, and confirms after the giver did. Each confirms only within
// range. Anything else, a timeout or a fight cancels the trade.
func (b *Brain) fareStep(giver bool, now time.Time) Action {
	t, p := &b.world.Trade, &b.persona.Trade
	if (p.Timeout > 0 && now.Sub(t.At) >= p.Timeout) || b.world.Self.InCombat {
		return tradeCancelAction()
	}
	if !giver {
		for _, it := range t.Other {
			if it.TemplateID != adenaID {
				return tradeCancelAction()
			}
		}
		if len(t.Own) > 0 {
			return tradeCancelAction()
		}
		if t.OwnOk || t.confirmed || !t.OtherOk || len(t.Other) == 0 || !b.inTradeRange(t.PartnerID, now) {
			return Action{}
		}
		return tradeConfirmAction()
	}
	g := &b.give
	if len(t.Other) > 0 || len(t.Own) > 1 || len(t.Own) == 1 && (t.Own[0].TemplateID != adenaID || int64(t.Own[0].Count) != g.amount) {
		return tradeCancelAction()
	}
	if t.added == 0 {
		if t.OtherOk || b.adena()-g.keep < g.amount {
			return tradeCancelAction()
		}
		for _, row := range t.Offerable {
			if row.TemplateID == adenaID && int64(row.Count) >= g.amount {
				return addTradeItemAction(TradeItem{ObjectID: row.ObjectID, TemplateID: adenaID, Count: int32(g.amount)})
			}
		}
		return tradeCancelAction()
	}
	if t.OwnOk || t.confirmed || len(t.Own) == 0 {
		return Action{}
	}
	if !b.inTradeRange(t.PartnerID, now) {
		return b.fareCloser(t.PartnerID, now)
	}
	return tradeConfirmAction()
}

// fareCloser walks the giver back within inviteArrive of its receiver,
// which stands beyond the trade's range: a receiver that accepts while it
// still walks after its leader ends its walk out of range, and the server
// refuses a confirm past it (network/trade.go handleTradeDone) but cancels
// no trade for a move. A receiver out of sight holds the giver until the
// trade's timeout cancels it.
func (b *Brain) fareCloser(partner int32, now time.Time) Action {
	o := b.world.Objects[partner]
	if o == nil {
		return Action{}
	}
	if a, st := b.goTo(o.Position(now), inviteArrive, walkPlace, now); st == walkWalking {
		return a
	}
	return Action{}
}

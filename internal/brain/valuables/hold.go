package valuables

import "time"

// storeHold is the count of a pending round's hold on the store (docs/valuables/round.md "The store
// waits for a pending round"), owned by the brain goroutine: the town it runs in and the first
// decision that held the store there, zero for none. A running look pauses it from paused on.
type storeHold struct {
	town   int
	since  time.Time
	paused time.Time
}

// pause stops a running count at now while the look runs.
func (h *storeHold) pause(now time.Time) {
	if !h.since.IsZero() && h.paused.IsZero() {
		h.paused = now
	}
}

// resume restarts a paused count at now, the pause not counted.
func (h *storeHold) resume(now time.Time) {
	if !h.paused.IsZero() {
		h.since = h.since.Add(now.Sub(h.paused))
		h.paused = time.Time{}
	}
}

// trackHold resets the count once town finds no town or another one where the bot stands; during
// the rule's own keeper visits and walks back the anchor's town counts.
func (v *Valuables) trackHold(now time.Time) {
	h := &v.held
	if h.since.IsZero() {
		return
	}
	at := v.d.World.Self.Position(now)
	switch r := v.d.Book.Round(); {
	case v.look.phase != lookIdle:
		at = v.look.anchor
	case r.Open():
		at = r.Anchor()
	case v.round.phase != roundIdle:
		at = v.round.anchor
	}
	if t, ok := v.d.Cfg.Stores.Town(at); !ok || t != h.town {
		*h = storeHold{}
	}
}

// roundPending reports whether a round or a release withdrawal is pending at now, and whether it
// waits on timers only, no errand running (docs/valuables/round.md "The store waits for a pending
// round"). A round is when roundDue's conditions all hold but its short waits (the ad board, the
// open, the errand checks, the look not done); none within RoundGap of the latest start or with no
// valuable carried. A release withdrawal is when releaseDue's hold but the open and the errand
// checks. With the budget spent neither is.
func (v *Valuables) roundPending(now time.Time) (pending, timers bool) {
	book, p := v.d.Book, v.policy()
	if !v.armed() || book.Round().Open() || v.round.phase != roundIdle {
		return false, false
	}
	if v.Left() <= 0 || !v.tradeReady(now) {
		return false, false
	}
	at := v.d.World.Self.Position(now)
	if _, ok := v.d.Cfg.Stores.Town(at); !ok || !v.privateKeeper(at) {
		return false, false
	}
	last := book.LastStart()
	round := (last.IsZero() || now.Sub(last) >= p.RoundGap) && book.Carried() && v.travel().RestartRegion(at.X, at.Y) >= 0
	release := v.d.Warehouse.Private().Known && v.look.phase == lookIdle && book.ReleasedStored()
	if !round && !release {
		return false, false
	}
	return true, !v.errandRunning()
}

// holding reports whether the hold of a pending round still runs at now: under StoreHold from the
// first decision it held the store in this town, which it records.
func (v *Valuables) holding(now time.Time) bool {
	h := &v.held
	if h.since.IsZero() {
		t, _ := v.d.Cfg.Stores.Town(v.d.World.Self.Position(now))
		*h = storeHold{town: t, since: now}
	}
	return now.Before(h.since.Add(v.policy().StoreHold))
}

// StoreHeld reports whether a pending round keeps the store from opening at now: for StoreHold at
// most, then the store opens and the valuables wait for it to close or the round to be ready (the
// store's storeHeld). Off: false.
func (v *Valuables) StoreHeld(now time.Time) bool {
	if !v.on() {
		return false
	}
	pending, _ := v.roundPending(now)
	return pending && v.holding(now)
}

// holdTurn reports whether rule "valuables" holds the turn at now for a round pending on timers
// only (the board, the open), so no later rule walks the bot away, StoreHold at most. Pending on an
// errand it lets the errand's rule step it.
func (v *Valuables) holdTurn(now time.Time) bool {
	pending, timers := v.roundPending(now)
	return pending && v.holding(now) && timers
}

// HoldsStore reports whether the valuables hold the store's opening at now: the bot's own trade request
// awaits its answer (OwnTradeRequest), or a pending round holds the store (StoreHeld). It is the
// store's Hooks.Held. Off: false.
func (v *Valuables) HoldsStore(now time.Time) bool {
	return v.OwnTradeRequest(now) || v.StoreHeld(now)
}

// OwnTradeRequest reports whether the bot's own trade request awaits its answer at now: sent under
// the trade request timeout ago, no TradeStart or refusal since (Answered). The server refuses a
// store's set-up meanwhile (network/privatestore.go storeOpenState, ProcessingRequest). The store
// reads it (ownTradeRequest). Off: false.
func (v *Valuables) OwnTradeRequest(now time.Time) bool {
	if v == nil {
		return false
	}
	r := v.round.request
	return !r.IsZero() && now.Sub(r) < tradeRequestTimeout
}

// offRoundDue reports whether the budget-spent deposit runs at now (docs/valuables/round-end.md
// "Off-round errands"): the policy enabled, the session's look done, the valuables budget spent,
// valuables carried with one picked up since the last deposit tried (NewFind), and the look's
// conditions (lookReady). The ad board never holds it.
func (v *Valuables) offRoundDue(now time.Time) bool {
	if !v.armed() || !v.d.Warehouse.Private().Known || v.look.phase != lookIdle {
		return false
	}
	if v.Left() > 0 {
		return false
	}
	return v.d.Book.NewFind(v.carriedRows()) && v.lookReady(now)
}

// releaseDue reports whether the off-round release withdrawal runs at now (docs/valuables/
// round-end.md "Off-round errands"): the policy enabled, the session's look done, the valuables
// budget not spent, a released entry stored, and the look's conditions (lookReady). The ad board
// never holds it.
func (v *Valuables) releaseDue(now time.Time) bool {
	if !v.armed() || !v.d.Warehouse.Private().Known || v.look.phase != lookIdle {
		return false
	}
	return v.Left() > 0 && v.d.Book.ReleasedStored() && v.lookReady(now)
}

// startOffRound starts the off-round errand of phase, anchored where the bot stands, at the keeper a
// round's request takes: the deposit of every carried valuable, which once started waits for a new
// find (the request marks the rows as it starts), or the release withdrawal of the released stored
// ones. It reports whether the request runs.
func (v *Valuables) startOffRound(phase roundPhase, now time.Time) bool {
	v.round = session{anchor: v.d.World.Self.Position(now), request: v.round.request, offRound: true}
	if !v.queueRound(phase, now) {
		v.round = session{request: v.round.request}
		return false
	}
	v.round.phase = phase
	return true
}

// Rule is rule "valuables" (docs/valuables/round.md "The rule"): the session's look at its private
// warehouse (lookTurn), then the valuables round. Once roundDue holds it opens a round anchored where
// the bot stands and runs it (roundStep), holding the turn on every decision while it runs, so no
// later rule walks the bot away. With the budget spent it runs the off-round deposit instead
// (offRoundDue); with no round due and released valuables stored, the off-round release withdrawal
// (releaseDue); each holds the turn while it and its walk back run. A round or release withdrawal
// pending on timers only holds the turn with a wait for StoreHold at most (holdTurn).
//
// Pacing: the look's, the round's and the off-round errands' private requests as rule "warehouse"'s
// (one open per the errand's open gap, OpenDue); the walks' segments as every walk; the ad lines as
// adTurn's; the trade requests as inviteTurn's; one round per RoundGap; one off-round deposit per
// new find. Off: no decision.
func (v *Valuables) Rule(now time.Time) (Action, bool) {
	if !v.on() {
		return Action{}, false
	}
	v.trackHold(now)
	if a, ok := v.lookTurn(now); ok {
		v.held.pause(now)
		return a, true
	}
	v.held.resume(now)
	if v.round.phase == roundIdle && !v.d.Book.Round().Open() {
		switch {
		case v.offRoundDue(now):
			if !v.startOffRound(roundDeposit, now) {
				return Action{}, false
			}
		case v.roundDue(now):
			v.startRound(now)
		case v.releaseDue(now):
			if !v.startOffRound(roundWithdraw, now) {
				return Action{}, false
			}
		default:
			return Action{}, v.holdTurn(now)
		}
	}
	return v.roundStep(now)
}

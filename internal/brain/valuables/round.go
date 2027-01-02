package valuables

import (
	"cmp"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// roundPhase is where this session's part of a valuables round stands (docs/valuables/round.md,
// round-end.md).
type roundPhase uint8

const (
	// roundIdle: none of the round's keeper visits, walks back or closing runs; with the round
	// open it advertises at its anchor.
	roundIdle roundPhase = iota
	// roundWithdraw: the withdrawal's private request runs (step 1).
	roundWithdraw
	// roundReturn: the walk back to the anchor after the withdrawal.
	roundReturn
	// roundSettle: the round ended; the deposit waits for the pending trade requests (step 5).
	roundSettle
	// roundDeposit: the deposit's private request runs (step 5).
	roundDeposit
	// roundLeave: the walk back to the anchor after the end (step 6).
	roundLeave
	// roundHold: cut off with the request sent; it is stepped to its answer or the warehouse
	// reply timeout, the bot not moving.
	roundHold
)

// session is this session's part of the valuables round: what dies with the session (its keeper
// visits are the session's warehouse errand) while the round's own state outlives it (the Bot's
// value).
type session struct {
	phase roundPhase
	// anchor is the round's anchor, kept past the round's end for the closing's walk back.
	anchor Point
	// request is when the round's own TradeRequest went out, carried past the round's end until
	// answered (Answered) or the trade request timeout old; zero for none.
	request time.Time
	// stale is set when the session started with an earlier session's round open, for its first
	// decision to end (EndStale).
	stale bool
	// offRound is set for an off-round errand (docs/valuables/round-end.md "Off-round errands"):
	// the release withdrawal or the budget-spent deposit, no round open.
	offRound bool
}

// roundReady reports whether a round may start at now as far as the bot's state goes
// (docs/valuables/round.md "Start"): lookReady's checks, a restart region and the ad board free
// there.
func (v *Valuables) roundReady(now time.Time) bool {
	if !v.lookReady(now) {
		return false
	}
	pos := v.d.World.Self.Position(now)
	region := v.travel().RestartRegion(pos.X, pos.Y)
	return region >= 0 && v.d.Cfg.Ads.Free(region, now)
}

// roundDue reports whether a round starts at now (docs/valuables/round.md "Start"): the policy
// enabled, the session's look done and none running, a valuable not released carried, RoundGap past
// the latest start, the valuables budget not spent, and roundReady. Stored valuables alone start
// none, nor released ones (docs/valuables/ledger.md "Released entries").
func (v *Valuables) roundDue(now time.Time) bool {
	book, p := v.d.Book, v.policy()
	if !v.armed() || !v.d.Warehouse.Private().Known || v.look.phase != lookIdle {
		return false
	}
	if last := book.LastStart(); !last.IsZero() && now.Sub(last) < p.RoundGap || v.Left() <= 0 {
		return false
	}
	return book.Carried() && v.roundReady(now)
}

// startRound opens a round at now anchored where the bot stands and queues its withdrawal of the
// stored valuables (step 1, storedRows). A withdrawal that does not start leaves them stored: the
// round advertises what it carries.
func (v *Valuables) startRound(now time.Time) {
	anchor := v.d.World.Self.Position(now)
	v.d.Book.OpenRound(anchor, now)
	v.round = session{anchor: anchor}
	if v.queueRound(roundWithdraw, now) {
		v.round.phase = roundWithdraw
	}
}

// storedRows are the withdrawal's rows, each private warehouse row that passes the warehouse row
// test, named by its object (docs/valuables/round-end.md step 1, "Off-round errands"): a round's
// takes the entries not released, and the released ones while the valuables budget is not spent;
// the off-round release withdrawal's takes the released ones only.
func (v *Valuables) storedRows() []Row {
	spent := v.Left() <= 0
	var rows []Row
	for _, r := range v.d.Warehouse.Private().Contents {
		if r.Count <= 0 || !v.row(r) {
			continue
		}
		rel := v.d.Book.Released(botclient.NewValuableKey(r.TemplateID, r.Enchant))
		if rel && spent || !rel && v.round.offRound {
			continue
		}
		rows = append(rows, Row{TemplateID: r.TemplateID, Count: r.Count, Object: r.ObjectID})
	}
	return rows
}

// carriedRows are the rows of every valuable the bot carries, released or not, named by its object,
// in object order: the budget-spent deposit's (docs/valuables/round-end.md "Off-round errands").
func (v *Valuables) carriedRows() []Row { return v.valuableRows(true) }

// keptRows are a round's deposit rows: carriedRows but the released entries, which stay carried for
// the store (docs/valuables/round-end.md step 5).
func (v *Valuables) keptRows() []Row { return v.valuableRows(false) }

// valuableRows are the rows of the valuables the bot carries, the released entries' with released
// set, in object order.
func (v *Valuables) valuableRows(released bool) []Row {
	var rows []Row
	keeps := v.keepPass()
	for _, it := range v.d.World.Inventory.Items {
		if !v.valuable(it, keeps) || !released && v.d.Book.Released(botclient.NewValuableKey(it.TemplateID, it.Enchant)) {
			continue
		}
		rows = append(rows, Row{TemplateID: it.TemplateID, Count: it.Count, Object: it.ObjectID})
	}
	slices.SortFunc(rows, func(a, c Row) int { return cmp.Compare(a.Object, c.Object) })
	return rows
}

// queueRound queues and starts the private request of phase: the withdrawal of the stored
// valuables (storedRows) or the deposit of the carried ones (keptRows in a round, carriedRows
// off-round), at the nearest unmarked keeper within RoundReach of the anchor. It reports whether
// one runs; one that does not leaves nothing queued. A deposit marks its rows (the warehouse's
// Hooks.MarkDeposited) when it starts, not before.
func (v *Valuables) queueRound(phase roundPhase, now time.Time) bool {
	req := botclient.WarehouseRequest{Private: true, Anchor: v.round.anchor, Reach: v.policy().RoundReach}
	if phase == roundWithdraw {
		req.Withdraw = v.storedRows()
	} else {
		req.Deposit = v.keptRows()
		if v.round.offRound {
			req.Deposit = v.carriedRows()
		}
	}
	return v.d.Warehouse.StartPrivate(warehouse.SourceValuables, req, now)
}

// stepPrivate steps the round's running private request and reports whether it holds the turn. A
// request ended on a new noPrivate mark is queued again at once from where the bot stands while an
// unmarked keeper remains in reach of the anchor (docs/valuables/round.md "Back to the anchor").
func (v *Valuables) stepPrivate(now time.Time) (Action, bool) {
	w := v.d.Warehouse
	if !w.Running() {
		return Action{}, false
	}
	marks := v.marks()
	if a, ok := w.Step(now); ok || w.Running() {
		return a, true
	}
	if v.marks() > marks && v.privateKeeper(v.round.anchor) && v.queueRound(v.round.phase, now) {
		if a, ok := w.Step(now); ok || w.Running() {
			return a, true
		}
	}
	return Action{}, false
}

// roundStep runs the round at now (docs/valuables/round-end.md "Steps"): the withdrawal and the
// walk back, the ad lines, answers and trade requests at the anchor until roundOver, then the
// count, the deposit and the walk back, after which the rule lets go. Called away it ends the round
// as a cut-off (cutOff).
func (v *Valuables) roundStep(now time.Time) (Action, bool) {
	s := &v.round
	if s.phase == roundHold {
		return v.holdStep(now)
	}
	if v.called() {
		return v.cutOff(now)
	}
	switch s.phase {
	case roundWithdraw:
		if v.d.World.Self.InCombat {
			return Action{}, false
		}
		if a, ok := v.stepPrivate(now); ok {
			return a, true
		}
		s.phase = roundReturn
		fallthrough
	case roundReturn:
		a, st := v.backTo(s.anchor, now)
		switch st {
		case walk.Walking:
			return a, true
		case walk.Unreachable:
			return v.endCut(now)
		}
		if s.offRound {
			*s = session{request: s.request}
			return Action{}, false
		}
		s.phase = roundIdle
		v.d.Book.Round().SetBack(now)
		return v.advertise(now)
	case roundSettle, roundDeposit, roundLeave:
		return v.closeStep(now)
	}
	return v.advertise(now)
}

// advertise is the open round at its anchor (steps 2-4): it ends the round once roundOver holds,
// runs a trade request under way, walks back to the anchor, says the next ad line there (adTurn;
// none from RoundWait after the first, in the Grace) and asks a whisperer for a trade (startInvite),
// holding the turn while it waits. An unreachable walk back after a buyer walk ends the round as a
// cut-off.
func (v *Valuables) advertise(now time.Time) (Action, bool) {
	r := v.d.Book.Round()
	if over, counted := v.roundOver(now); over {
		v.endOpen(now, counted)
		v.round.phase = roundSettle
		return v.closeStep(now)
	}
	if a, ok := v.inviteTurn(now); ok {
		return a, true
	}
	a, st := v.backTo(r.Anchor(), now)
	switch st {
	case walk.Walking:
		return a, true
	case walk.Unreachable:
		return v.endCut(now)
	}
	if r.Ads() == 0 || now.Before(r.First().Add(v.policy().RoundWait)) {
		if a, ok := v.adTurn(now); ok {
			return a, true
		}
	}
	if v.startInvite(now) {
		if a, ok := v.inviteTurn(now); ok {
			return a, true
		}
	}
	return Action{}, true
}

// roundOver reports whether the open round ends at now, and whether it counts as run (step 4): at
// once when the trades brought the session's sales to the budget; with no ad line FirstLineWait
// after the walk back from the withdrawal (or the start), not counted; else at roundEnd, put off
// once up to Grace while a trade is open or a whisperer with an agreed price is in sight.
func (v *Valuables) roundOver(now time.Time) (over, counted bool) {
	r, p := v.d.Book.Round(), v.policy()
	if v.Left() <= 0 {
		return true, r.Ads() > 0
	}
	if r.Ads() == 0 {
		from := r.Back()
		if from.IsZero() {
			from = r.Start()
		}
		return !now.Before(from.Add(p.FirstLineWait)), false
	}
	end := r.First().Add(p.RoundWait)
	if now.Before(end) {
		return false, true
	}
	if now.Before(end.Add(p.Grace)) && (v.d.World.Trade.Open() || v.agreedInSight()) {
		r.SetExtended(true)
		return false, true
	}
	return true, true
}

// agreedInSight reports whether a whisperer the bot agreed a price with this round stands in sight
// as a player.
func (v *Valuables) agreedInSight() bool {
	for dl, d := range v.d.Book.Talk().Deals() {
		if o := v.d.World.Objects[dl.Partner()]; d.Agreed() && o != nil && o.Kind == botclient.KindPlayer {
			return true
		}
	}
	return false
}

// countRound steps every entry not released the bot carries as an unsold round: rounds + 1 and the
// ask RoundStep points of its reference price lower, never below its floor (docs/valuables/
// whispers.md "Prices").
func (v *Valuables) countRound() {
	p, m := v.policy(), v.travel()
	if m == nil {
		return
	}
	for k, e := range v.d.Book.Entries() {
		if e.Carried() == 0 || e.Released() {
			continue
		}
		e.SetRounds(e.Rounds() + 1)
		e.SetAsk(p.Lowered(e.Ask(), m.ValueScore(*p, k.Template(), int(k.Enchant())).Ref(), v.floor(k)))
	}
}

// ranRound counts a round run to its end and runs the cap (docs/valuables/round-end.md step 5):
// before the deposit, so the deposit leaves the released entries carried.
func (v *Valuables) ranRound() {
	v.countRound()
	if m := v.travel(); m != nil {
		v.d.Metrics.ValuablesReleased(v.d.Book.CapEntries(*v.policy(), m.Stackable()))
	}
}

// endOpen ends the open round at now, counted as run or not, keeping its own trade request under
// way for the deposit to wait on.
func (v *Valuables) endOpen(now time.Time, counted bool) {
	book := v.d.Book
	if counted {
		v.ranRound()
	}
	r := book.Round()
	v.round.anchor = r.Anchor()
	if sent := r.Invite().Sent(); !sent.IsZero() && now.Sub(sent) < botclient.TradeRequestTimeout {
		v.round.request = sent
	}
	book.EndRound(now)
}

// closeStep is the closing of an ended round (steps 5 and 6): once the bot's own trade request is
// answered or the trade request timeout old and no player's request awaits its answer, it deposits
// the carried valuables the cap did not release (keptRows) when an open is due, then walks back to
// the anchor and lets go. With no open due, or a deposit that does not start, they stay carried.
func (v *Valuables) closeStep(now time.Time) (Action, bool) {
	s, w, wh := &v.round, v.d.World, v.d.Warehouse
	switch s.phase {
	case roundSettle:
		if len(v.keptRows()) > 0 && wh.OpenDue(now) && !now.Before(wh.RetryAt()) && !wh.Running() {
			if !s.request.IsZero() && now.Sub(s.request) < botclient.TradeRequestTimeout || w.Prompts.Trade.Pending(now) || w.Trade.Open() {
				return Action{}, true
			}
			s.request = time.Time{}
			if v.queueRound(roundDeposit, now) {
				s.phase = roundDeposit
				return v.closeStep(now)
			}
		}
		s.phase = roundLeave
		return v.closeStep(now)
	case roundDeposit:
		if w.Self.InCombat {
			return Action{}, false
		}
		if a, ok := v.stepPrivate(now); ok {
			return a, true
		}
		s.phase = roundLeave
	}
	if a, st := v.backTo(s.anchor, now); st == walk.Walking {
		return a, true
	}
	*s = session{request: s.request}
	return Action{}, false
}

// endCut ends the round at now as a cut-off without a request to stop (docs/valuables/round-end.md
// "Cut-off"): counted as run after its first ad line (ranRound), nothing deposited, the valuables
// carried; the rule lets go.
func (v *Valuables) endCut(now time.Time) (Action, bool) {
	if r := v.d.Book.Round(); r.Open() {
		if r.Ads() > 0 {
			v.ranRound()
		}
		v.d.Book.EndRound(now)
	}
	v.round = session{}
	return Action{}, false
}

// cutOff ends the round at now for a bot called away (endCut), with its running private request:
// cancelled before the request went out, else stepped to its answer, the bot not moving (holdStep).
// No walk back.
func (v *Valuables) cutOff(now time.Time) (Action, bool) {
	running := v.round.phase == roundWithdraw || v.round.phase == roundDeposit
	v.endCut(now)
	if w := v.d.Warehouse; running && w.Running() && w.From() == warehouse.SourceValuables && !w.CancelPrivate() {
		v.round.phase = roundHold
		return v.holdStep(now)
	}
	return Action{}, false
}

// holdStep steps a cut-off round's sent request to its answer or the warehouse reply timeout,
// holding the turn without moving, then lets go.
func (v *Valuables) holdStep(now time.Time) (Action, bool) {
	if a, ok := v.d.Warehouse.Step(now); ok || v.d.Warehouse.Running() {
		return a, true
	}
	v.round = session{}
	return Action{}, false
}

// EndStale ends at the session's first decision a round an earlier session left open
// (docs/valuables/ledger.md "The valuables value"): a cut-off, its reply queue, partners and trade
// request dropped, nothing deposited. Cut after its first line its entries step at once, and its
// cap runs once the session's look is done (docs/valuables/release.md "Tests"): the cap counts the
// stored units the look reads. The kernel's call endStaleRound. Off: nothing.
func (v *Valuables) EndStale(now time.Time) {
	if !v.on() {
		return
	}
	book := v.d.Book
	if v.round.stale {
		v.round.stale = false
		if r := book.Round(); r.Open() {
			if r.Ads() > 0 {
				v.countRound()
				book.SetCapDue(true)
			}
			book.EndRound(now)
			v.round = session{}
		}
	}
	if book.CapDue() && v.d.Warehouse.Private().Known && v.look.phase == lookIdle && v.travel() != nil {
		book.SetCapDue(false)
		v.d.Metrics.ValuablesReleased(book.CapEntries(*v.policy(), v.travel().Stackable()))
	}
}

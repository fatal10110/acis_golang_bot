package valuables

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// lookPhase is where the session's look at its private warehouse stands.
type lookPhase uint8

const (
	// lookIdle: no look runs; the next runs once lookReady holds, until the private status is
	// known.
	lookIdle lookPhase = iota
	// lookRunning: the look's private request runs.
	lookRunning
	// lookBack: the request ended; the walk back to the anchor runs.
	lookBack
)

// look is the session's look at its private warehouse (docs/valuables/ledger.md "Every session
// looks first"). The look is done once the private status is known (Private().Known), which dies
// with the session; a cancelled or failed look leaves it unknown and runs again.
type look struct {
	phase lookPhase
	// anchor is where the bot stood when the look started: the request's Anchor and the end of
	// the walk back.
	anchor Point
}

// called reports whether the bot follows or assists another player (a GM order or its party
// leader): it stays with that player, and a seated store would leave it behind. The store reads it
// too. With the panel orders off (LeaderCalls) it is the party leader, as the store's called.
func (v *Valuables) called() bool {
	if v.d.LeaderCalls {
		p := &v.d.World.Party
		return p.In() && p.LeaderID != v.d.World.Self.ObjectID
	}
	var followed, assisted int32
	if v.d.Followed != nil {
		followed = v.d.Followed()
	}
	if v.d.Assisted != nil {
		assisted = v.d.Assisted()
	}
	return (followed != 0 && followed != v.d.World.Self.ObjectID) || assisted != 0
}

// Called reports whether the bot follows or assists another player (the store's called). Off:
// false.
func (v *Valuables) Called() bool { return v.on() && v.called() }

// errand reports whether the errand called name is under way.
func (v *Valuables) errand(name string) bool { return v.d.Errand != nil && v.d.Errand(name) }

// tradeReady holds the state checks a store opening and the valuables errands share
// (docs/valuables/round.md "Start"): a registry and travel map, alive, out of combat and PvP flag,
// not casting, still, no trade prompt or window, no shop, trip, newbie, class, dyes or train visit,
// and not called away.
func (v *Valuables) tradeReady(now time.Time) bool {
	if f := v.hooks.TradeReady; f != nil {
		return f(now)
	}
	w := v.d.World
	s := &w.Self
	if v.d.Cfg.Stores == nil || v.travel() == nil {
		return false
	}
	if s.Dead || s.InCombat || s.PvPFlag != 0 || s.Casting(now) || v.castPending(now) || s.Moving(now) {
		return false
	}
	if w.Prompts.Trade.Pending(now) || w.Trade.Open() {
		return false
	}
	for _, name := range visits {
		if v.errand(name) {
			return false
		}
	}
	return !v.called()
}

// TradeReady holds the state checks a store opening and the valuables errands share (the store's
// tradeReady, D71 row 32). Off: false.
func (v *Valuables) TradeReady(now time.Time) bool { return v.on() && v.tradeReady(now) }

func (v *Valuables) castPending(now time.Time) bool {
	return v.d.CastPending != nil && v.d.CastPending(now)
}

// errandRunning reports whether an errand tradeReady does not check runs: a warehouse request, a
// market visit, a gear UseItem, a crafter cycle, an enchant exchange, an unsettled clan visit, or a
// store opening or open (docs/valuables/round.md "Start", condition 4).
func (v *Valuables) errandRunning() bool {
	if v.d.Warehouse.Running() || v.d.World.Self.StoreType != 0 || v.storeActive() {
		return true
	}
	for _, name := range running {
		if v.errand(name) {
			return true
		}
	}
	return false
}

func (v *Valuables) storeActive() bool {
	f := v.hooks.StoreActive
	return f != nil && f()
}

// lookReady reports whether the session's look may start at now (docs/valuables/round.md "Start",
// conditions 1, 2, 4 and 5): the state checks a store opening has (tradeReady), a registry town, an
// unmarked private keeper within RoundReach, no errand running, and an open due. It reads no
// region, ad board, RoundGap or budget.
func (v *Valuables) lookReady(now time.Time) bool {
	if !v.tradeReady(now) || v.errandRunning() {
		return false
	}
	if w := v.d.Warehouse; !w.OpenDue(now) || now.Before(w.RetryAt()) {
		return false
	}
	at := v.d.World.Self.Position(now)
	if _, ok := v.d.Cfg.Stores.Town(at); !ok {
		return false
	}
	return v.privateKeeper(at)
}

// privateKeeper reports whether a keeper spawn not marked noPrivate stands within RoundReach of at.
func (v *Valuables) privateKeeper(at Point) bool {
	m := v.travel()
	reach := int64(v.policy().RoundReach)
	for npcID := range m.Keepers() {
		if v.d.Warehouse.NoPrivate(npcID) {
			continue
		}
		for _, s := range m.Spawns()[npcID] {
			if dist2(at, s) <= reach*reach {
				return true
			}
		}
	}
	return false
}

// startLook starts the look's private request at the nearest unmarked keeper within RoundReach of
// anchor. It reports whether one runs; one that does not leaves nothing queued.
func (v *Valuables) startLook(anchor Point, now time.Time) bool {
	return v.d.Warehouse.StartPrivate(warehouse.SourceLook,
		botclient.WarehouseRequest{Look: true, Anchor: anchor, Reach: v.policy().RoundReach}, now)
}

// marks is how many keeper templates are marked noPrivate.
func (v *Valuables) marks() int { return len(v.d.Book.NoPrivate()) }

// lookTurn is rule "valuables"'s turn for the session's look (docs/valuables/ledger.md "Every
// session looks first"). Before the private status is known and once lookReady holds, it starts the
// look and steps it, holding the turn. A request ended on a new noPrivate mark is started again at
// once from where the bot stands while an unmarked keeper remains. Then it walks back to within
// AnchorArrive of where the look started and lets go. Called away, it ends the look as the round's
// cut-off does (docs/valuables/round-end.md "Cut-off"): CancelPrivate, no walk back; a request
// already sent is stepped to its answer.
//
// Pacing: one look a session, its open within the errand's open gap (OpenDue); legs and clicks as
// rule "warehouse"'s.
func (v *Valuables) lookTurn(now time.Time) (Action, bool) {
	l, w := &v.look, v.d.Warehouse
	switch l.phase {
	case lookIdle:
		if !v.policy().Enabled || w.Private().Known || !v.lookReady(now) {
			return Action{}, false
		}
		l.anchor = v.d.World.Self.Position(now)
		if !v.startLook(l.anchor, now) {
			return Action{}, false
		}
		l.phase = lookRunning
		fallthrough
	case lookRunning:
		if v.called() && (w.CancelPrivate() || !w.Running()) {
			l.phase = lookIdle
			return Action{}, false
		}
		if v.d.World.Self.InCombat {
			return Action{}, false
		}
		if w.Running() {
			marks := v.marks()
			if a, ok := w.Step(now); ok || w.Running() {
				return a, true
			}
			if v.called() {
				l.phase = lookIdle
				return Action{}, false
			}
			if v.marks() > marks && v.privateKeeper(l.anchor) && v.startLook(l.anchor, now) {
				if a, ok := w.Step(now); ok || w.Running() {
					return a, true
				}
			}
		}
		l.phase = lookBack
		fallthrough
	default:
		if v.called() {
			l.phase = lookIdle
			return Action{}, false
		}
		if a, st := v.backTo(l.anchor, now); st == walk.Walking {
			return a, true
		}
		l.phase = lookIdle
		return Action{}, false
	}
}

// backTo is the round's walk back to within AnchorArrive of anchor (a walk for a place); arrived at
// once with the bot already there.
func (v *Valuables) backTo(anchor Point, now time.Time) (Action, walk.Status) {
	if dist2(v.d.World.Self.Position(now), anchor) <= botclient.AnchorArrive*botclient.AnchorArrive {
		return Action{}, walk.Arrived
	}
	return v.d.Walker.GoTo(anchor, botclient.AnchorArrive, walk.Place, now)
}

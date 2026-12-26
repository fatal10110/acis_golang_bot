package workshop

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
)

// inTown reports whether the bot stands in a town of the travel map (view.TownOf).
func (w *Workshop) inTown(now time.Time) bool {
	m := w.d.Cfg.Travel
	if w.towns == nil && m != nil {
		w.towns = m.Towns()
	}
	_, ok := view.TownOf(m, w.towns, w.d.World.Self.Position(now))
	return ok
}

// nearestTown is the travel map's town nearest to at, nil for none.
func (w *Workshop) nearestTown(at Point) *Point {
	if w.towns == nil && w.d.Cfg.Travel != nil {
		w.towns = w.d.Cfg.Travel.Towns()
	}
	var best *Point
	for i := range w.towns {
		if best == nil || botclient.Dist2D(at, w.towns[i]) < botclient.Dist2D(at, *best) {
			best = &w.towns[i]
		}
	}
	return best
}

// Rotate advances the workshop's rotation at now and reports whether the bot is in its town
// spell (workshopRotate; spots' Hooks.WorkshopRotate). The first decision starts a town spell in
// town, else a hunting spell; a town spell over starts the hunting spell (without a spot registry
// the next town spell); a hunting spell over with the bot in town starts the town spell. A
// workshop on the farm path (Farms) ends its town spell at the sessions step once no store
// session has work. A posted sale that calls the workshop (saleCalls) ends its hunting spell at
// once (#1005). Every call keeps its roster entry (publishRoster). False for a brain that plays
// no workshop.
func (w *Workshop) Rotate(now time.Time) bool {
	if !w.workshops() {
		return false
	}
	w.publishRoster(now)
	p := &w.d.Persona.Workshop
	spots := w.d.Cfg.Spots
	switch {
	case w.until.IsZero():
		if spots == nil || w.inTown(now) {
			w.townSpell(now)
		} else {
			w.until = now.Add(w.spell(p.HuntMin, p.HuntMax))
		}
	case !w.town && spots != nil && now.Before(w.until) && w.saleCalls(now):
		// A sale names it (#1005): the hunting spell's end sends it home on the workshop supply
		// trip (HuntOver) to claim it.
		w.until = now
		w.info("workshop hunting spell cut for a scroll sale")
	case w.town && spots != nil && w.step == stepSessions && w.Farms(now) && w.sessionsIdle() && !w.d.Trade.ClaimLive(now):
		// An empty book with nothing left to sell or buy: the farm path (#901) cuts the town spell
		// short.
		w.huntSpell(now)
	case w.town && !now.Before(w.until) && !w.d.Trade.ClaimLive(now):
		// A live hand-over claim holds the town spell's end, the claim TTL at most.
		if spots == nil {
			w.townSpell(now)
			break
		}
		w.huntSpell(now)
	case !w.town && !now.Before(w.until) && w.inTown(now):
		w.townSpell(now)
	}
	return w.town
}

// huntSpell ends the town spell at now and starts the hunting spell, whose walk back to a spot is
// the trip's return leg.
func (w *Workshop) huntSpell(now time.Time) {
	p := &w.d.Persona.Workshop
	w.town, w.until = false, now.Add(w.spell(p.HuntMin, p.HuntMax))
	w.errand().Put(warehouse.SourceWorkshop, Request{})
	w.endCraft()
}

// townSpell starts a town spell at now: no spot, and its steps from the look.
func (w *Workshop) townSpell(now time.Time) {
	w.endCraft()
	p := &w.d.Persona.Workshop
	w.town, w.until = true, now.Add(w.spell(p.TownMin, p.TownMax))
	w.step, w.anchor, w.deadline, w.queued, w.waitsLogged = stepLook, w.d.World.Self.Position(now), now.Add(stepTimeout), false, false
	w.againBase, w.againSeen, w.agains = nil, false, 0
	w.backBy = time.Time{}
	w.errand().Put(warehouse.SourceWorkshop, Request{})
	w.d.Spots.Leave()
}

// HuntOver reports whether a workshop's hunting spell is over at now: the supply trip's workshop
// cause (supplytrip's Hooks.HuntOver, D71 row 25). A workshop on the farm path (Farms) takes no
// such trip: it goes home as a farmer does. Off: false.
func (w *Workshop) HuntOver(now time.Time) bool {
	return w.workshops() && w.d.Cfg.Spots != nil && !w.town && !w.until.IsZero() && !now.Before(w.until) && !w.Farms(now)
}

// Call reports whether a workshop's town spell holds the bot at now: its town spell, before its
// first spell, or with its hunting spell over (party's Hooks.WorkshopCall). Off: false.
func (w *Workshop) Call(now time.Time) bool {
	return w.workshops() && (w.town || w.until.IsZero() || w.HuntOver(now))
}

// Farms reports whether the workshop takes the farm path at now (#901, docs/crafter-market.md
// section 1): its book holds no recipe of a target (the keep sets' products) and no scroll of a
// recipe it can register is within its reach (scrollInReach). Its hunting spell's end then sends
// it home on no supply trip (HuntOver), and a town spell whose store sessions have nothing to
// sell or buy (sessionsIdle) ends there (Rotate): it farms and levels like a farmer, its craft
// levels bringing its targets' scrolls within reach, instead of idling in town. Its town visits
// (a supply trip, a death) still run the look, the stock and the craft step and any store session
// with work. Off: false.
func (w *Workshop) Farms(now time.Time) bool {
	if !w.workshops() || w.d.Cfg.Travel.Recipes() == nil || len(w.keepSets(now).products) > 0 {
		return false
	}
	return !w.scrollInReach(now)
}

// scrollInReach reports whether a recipe scroll the workshop can register now (learnable), not
// refused this session, is carried or stored in its private warehouse, or whether a posted
// hand-over names it that it would claim (TakesHandover): a sale's scroll at its next craft level
// counts, as the claim does.
func (w *Workshop) scrollInReach(now time.Time) bool {
	scrolls := w.scrollsOf()
	reach := func(t int32) bool {
		return !w.refused[t] && slices.ContainsFunc(scrolls[t], w.learnable)
	}
	for _, it := range w.d.World.Inventory.Items {
		if it.Count > 0 && reach(it.TemplateID) {
			return true
		}
	}
	for _, r := range w.errand().Private().Contents {
		if reach(r.TemplateID) {
			return true
		}
	}
	if w.d.Cfg.Market == nil {
		return false
	}
	self := w.d.World.Self.ObjectID
	for _, e := range w.d.Market.Board(now).Handovers() {
		if e.State() == botclient.HandoverPosted && e.Customer() != self && slices.Contains(e.Crafters(), self) && w.d.Trade.TakesHandover(e) {
			return true
		}
	}
	return false
}

// saleCalls reports whether a posted sale hand-over names the workshop in its roster town that it
// would claim (TakesHandover): the sale that cuts its hunting spell (Rotate) and so keeps it off
// the farm path (scrollInReach) until it claims in its town spell.
func (w *Workshop) saleCalls(now time.Time) bool {
	self := w.d.World.Self.ObjectID
	if w.d.Cfg.Market == nil || !w.rostered {
		return false
	}
	for _, e := range w.d.Market.Board(now).Handovers() {
		if e.State() == botclient.HandoverPosted && e.Price() > 0 && e.Town() == w.roster.Town() && e.Customer() != self && slices.Contains(e.Crafters(), self) && w.d.Trade.TakesHandover(e) {
			return true
		}
	}
	return false
}

// sessionsIdle reports whether the town spell's store sessions have nothing to do: no store
// opening or open, none picked, and no session kind with work.
func (w *Workshop) sessionsIdle() bool {
	h := &w.hooks
	active := h.Active != nil && h.Active()
	return !active && w.d.World.Self.StoreType == 0 && w.plain() && w.sessions.Idle()
}

// pickSession picks the town spell's next store session at now (the session selector) when none
// runs, none is picked and the store may open again: the kind it picks is the store's next
// opening, which rule "store" starts; the sell kind is a sell store of the workshop's products.
// A claimed hand-over holds the pick (the claim's own session is the workshop's).
func (w *Workshop) pickSession(now time.Time) {
	h := &w.hooks
	if h.Ready == nil || !h.Ready(now) || w.d.World.Self.StoreType != 0 || w.d.Trade.HandoverHolds(now) {
		return
	}
	if k, ok := w.sessions.Next(); ok && h.Pick != nil {
		h.Pick(k, now)
	}
}

// endCraft ends the craft step: the cycle back to idle, the spell on to its store sessions. The
// products and leftovers stay carried: the sessions sell the products (#789), the next stock
// request deposits the materials no craft takes (endWorkshopCraft). It is crafting's
// Hooks.OwnEnd.
func (w *Workshop) endCraft() {
	if w == nil {
		return
	}
	w.d.Crafting.OwnReset()
	if w.step == stepCraft {
		w.step = stepSessions
	}
}

// plain reports whether the store's session is the loot sell store's: the kind sell and not the
// workshop's products.
func (w *Workshop) plain() bool {
	h := &w.hooks
	return (h.Kind == nil || h.Kind() == Sell) && (h.Products == nil || !h.Products())
}

package supplytrip

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// prep is the town preparation gate (docs/items.md section 7): from a farmer's
// arrival in town on a supply trip, its respawn or its login until it is ready to
// leave, it claims no spot (rule "spot") and the shop errand buys its supplies up to
// their trip targets (refills), not only once they fall under Supply.Refill
// percent. The brain goroutine owns it.
type prep struct {
	armed bool
	// rounds is the shop errand's rounds when the gate was armed: one more opens it.
	rounds int
}

// Arm arms the preparation gate of a farmer (a spot registry, a travel map, and the
// supply trip and the shop in its features: without the shop no visit would ever
// open the gate) and lets the shop errand start a visit at once: a miss far from
// town held the next one off. It is the kernel's start, unless a spot is held, and
// death's Hooks.Revived. Off: nothing.
func (s *SupplyTrip) Arm(time.Time) {
	if !s.on() || s.d.Cfg == nil || s.d.Cfg.Spots == nil || s.d.Cfg.Travel == nil || s.d.Shop == nil {
		return
	}
	s.prep = prep{armed: true, rounds: s.d.Shop.Rounds()}
	s.d.Shop.DueNow()
}

// Start is the supply trip's start of the session: a login prepares before it leaves
// for a spot, unless a spot is held (orders' start ran first and a standing order to
// a spot ended the gate through ToSpot: the gate is not armed after it). Off:
// nothing.
func (s *SupplyTrip) Start(now time.Time) {
	if !s.on() {
		return
	}
	if f := s.d.Spots.Farm(); f.Held || f.Beside {
		return
	}
	s.Arm(now)
}

// Arrival is a supply trip's arrival in town: it arms the preparation gate, tells the
// features that start their town work (the half-speed stash, the recipe project's
// visit, the customer chain's withdrawal, the second armor set's fetch, the
// hand-over) through Deps.Arrived, then calls the trip in town hook
// (SupplyPolicy.InTown), once per arrival. Off: nothing.
func (s *SupplyTrip) Arrival(now time.Time) {
	if !s.on() {
		return
	}
	s.Arm(now)
	if s.d.Arrived != nil {
		s.d.Arrived(now)
	}
	if f := s.d.Persona.Supply.InTown; f != nil {
		f(s.d.World)
	}
}

// Preparing reports whether the preparation gate holds the bot in town: it is armed
// and a supply is short of its trip target (prepShort). The gate opens, until armed
// again, once the targets are met, nothing short is sold within reach or paid by the
// budget (a broke bot still goes and farms), or the shop errand ended a round since it
// was armed: a visit over, so the budget spent what it may, or a search that found no
// merchant within reach. It is spots' Hooks.Preparing (status reads PrepArmed: a status must not open
// the gate). Off: false.
func (s *SupplyTrip) Preparing() bool {
	if !s.on() {
		return false
	}
	v := &s.prep
	if v.armed && (s.d.Shop.Rounds() != v.rounds || !s.prepShort()) {
		v.armed = false
	}
	return v.armed
}

// PrepArmed reports whether the gate is armed, whether or not a supply is short
// now: usemeter buys up to the trip targets while it is (Hooks.PrepArmed). Off:
// false.
func (s *SupplyTrip) PrepArmed() bool { return s != nil && s.prep.armed }

// ToSpot is orders' Hooks.ToSpot: an order moved the bot to a spot, which ends the
// gate; a gate left armed would top the bot up in town instead of walking there. Off:
// nothing.
func (s *SupplyTrip) ToSpot(time.Time) {
	if s != nil {
		s.prep = prep{}
	}
}

// prepShort reports whether a supply of the bot's own is short of its trip target
// (the shots, the HP potion, Scrolls of Escape and cures, the reagents: the Extra
// ones count not) and a spawned merchant within reach sells it (view.SoldNear) at a
// base price the adena past the supplies tier's floor pays.
func (s *SupplyTrip) prepShort() bool {
	w, p := s.d.World, s.d.Persona
	if s.d.Cfg == nil || s.d.Cfg.Travel == nil {
		return false
	}
	t := s.d.Cfg.Travel
	adena := view.Adena(w) - s.d.Shop.Floor(needs.TierSupplies)
	cheapest := t.Cheapest()
	short := func(item int32) bool {
		price, ok := cheapest[item]
		return ok && int64(price) <= adena && view.SoldNear(w, p, t, item)
	}
	for _, r := range s.d.Shots.Wants() {
		if short(r.Item) {
			return true
		}
	}
	for _, r := range s.d.Meter.Wants() {
		if short(r.Item) {
			return true
		}
	}
	for _, r := range s.d.Shop.ReagentWants() {
		if short(r.Item) {
			return true
		}
	}
	return false
}

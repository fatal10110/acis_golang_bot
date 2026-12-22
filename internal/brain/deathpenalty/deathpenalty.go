package deathpenalty

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// Action is botclient's, named here for the signatures.
type Action = botclient.Action

const (
	// recoveryReuse is how long the bot reads no Scroll: Recovery after one: the
	// scroll's reuse_delay is 10 s, whether or not the last one lifted a level,
	// and the server drops a use still cooling in silence (live.ItemDisabled,
	// network/inventory.go). It is a second copy of botclient's.
	recoveryReuse = 11 * time.Second
	// adena is the template of adena.
	adena int32 = 57
)

// Hooks are what deathpenalty reads from the features above it (docs/new-brain.md
// section 5, the upward pairs of deathpenalty). Each is a fact of the feature
// that owns it, set by the kernel when that feature is on and read when it is
// called; a nil one is that feature off, and its comment gives the answer.
type Hooks struct {
	// Floor is the adena the supplies tier's budget keeps back (shop's floor of
	// the tier supplies): the shop is off and buys no scroll, so Trip is false.
	Floor func() int64
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Travel is the travel map, nil for none: no merchant is known, and no trip
	// or purchase is wanted.
	Travel *botclient.TravelMap
	// Combat gives the attackers the rule waits out and the record of the
	// scroll's last use; nil is combat off, and the rule never matches.
	Combat *combat.Combat
	// TripStart is the town a supply trip planned now starts at (trip's
	// TripStart: where the bot's Scroll of Escape lands, else the town it walks
	// to), nil for none; nil is trip off, and no trip is wanted.
	TripStart func() *botclient.Point
	Hooks     Hooks
}

// Deathpenalty is the death penalty feature of one bot.
type Deathpenalty struct{ d Deps }

// New returns the death penalty feature of a bot.
func New(d Deps) *Deathpenalty { return &Deathpenalty{d: d} }

// Hooks are the hooks of the value, which the features above set in their own
// wire calls; nil on a nil receiver, the feature off, where there is nothing to
// set.
func (p *Deathpenalty) Hooks() *Hooks {
	if p == nil {
		return nil
	}
	return &p.d.Hooks
}

func (p *Deathpenalty) on() bool {
	return p != nil && p.d.World != nil && p.d.Persona != nil
}

// lifts reports whether the bot lifts its death penalty with Scrolls: Recovery
// (FeatureDeathPenalty, RecoverPolicy.LiftDeathPenalty) and has one to lift.
func (p *Deathpenalty) lifts() bool {
	return p.on() && p.d.Persona.Has(botclient.FeatureDeathPenalty) && p.d.Persona.Recover.LiftDeathPenalty &&
		p.d.World.Self.DeathPenalty > 0
}

// Rule is rule "recover": it reads a Scroll: Recovery of the bot's level band
// while it has a death penalty level, carries one, and stands out of combat
// with no attacker and no cast of its own running. One UseItem goes out per
// recoveryReuse, the scroll's own reuse; the frame pacer bounds the rest. Off:
// no match, and none without combat, whose record of the last use paces it.
func (p *Deathpenalty) Rule(now time.Time) (Action, bool) {
	if !p.lifts() || p.d.Combat == nil {
		return Action{}, false
	}
	s := &p.d.World.Self
	if s.Dead || s.InCombat || s.Sitting || s.Casting(now) || len(p.d.Combat.Attackers(now)) > 0 {
		return Action{}, false
	}
	id := view.RecoveryScroll(s.Level)
	if at, used := p.d.Combat.UsedAt(id); used && now.Sub(at) < recoveryReuse {
		return Action{}, false
	}
	it, ok := p.d.World.Inventory.ByTemplate(id)
	if !ok || it.Count <= 0 {
		return Action{}, false
	}
	var a Action
	a.SetKind(botclient.ActUseItem)
	a.SetPayload(botwire.EncodeUseItem(it.ObjectID))
	a.SetItem(it.TemplateID)
	return a, true
}

// Trip reports whether the bot's death penalty sends it home (supply trip
// causePenalty, #491): it lifts its penalty, has the shop (FeatureShop, which
// buys the scroll), carries no Scroll: Recovery of its band, and a merchant of
// the town the trip reaches sells one (soldInTown) at a base price its adena
// past the supplies tier's floor pays, so the town visit buys it (Wants, first
// in that tier). A bot that cannot buy one there farms on with its penalty
// rather than walk to a town that sells it none: the Scroll: Recovery of levels
// 61 and up is not sold in every town. Off: false, and false while no shop has
// set Hooks.Floor.
func (p *Deathpenalty) Trip() bool {
	if !p.lifts() || !p.d.Persona.Has(botclient.FeatureShop) || p.d.Travel == nil || p.d.Hooks.Floor == nil {
		return false
	}
	w := p.d.World
	id := view.RecoveryScroll(w.Self.Level)
	price, sold := p.d.Travel.Cheapest()[id]
	if !sold || view.Carried(w, id) > 0 || !p.soldInTown(id) {
		return false
	}
	return int64(price) <= int64(view.Carried(w, adena))-p.d.Hooks.Floor()
}

// soldInTown reports whether a merchant spawned within Shop.Reach of the town a
// supply trip planned now starts at (Trip.TripStart: where the bot's Scroll of
// Escape lands, else the town it walks to) sells item: the trip's shop errand
// looks for one there (startShop).
func (p *Deathpenalty) soldInTown(item int32) bool {
	if p.d.TripStart == nil {
		return false
	}
	t := p.d.TripStart()
	return t != nil && view.SoldWithin(p.d.Persona, p.d.Travel, item, *t)
}

// Wants is the supplies tier's Scroll: Recovery purchase: one of the bot's level
// band per death penalty level, less those it carries, when a merchant sells
// it. It comes first in the tier (#491). Off: none.
func (p *Deathpenalty) Wants() []usemeter.Row {
	if !p.lifts() || p.d.Travel == nil {
		return nil
	}
	w := p.d.World
	id := view.RecoveryScroll(w.Self.Level)
	if _, sold := p.d.Travel.Cheapest()[id]; !sold {
		return nil
	}
	if n := w.Self.DeathPenalty - view.Carried(w, id); n > 0 {
		return []usemeter.Row{{Item: id, Count: n}}
	}
	return nil
}

// Keeps reports whether template id is the Scroll: Recovery of the bot's level
// band while it lifts its death penalty: the keep set holds it. A scroll of
// another band is of no use to the bot and is sold. Off: false.
func (p *Deathpenalty) Keeps(id int32) bool {
	return p.on() && view.KeepsRecovery(p.d.World, p.d.Persona, id)
}

package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// The spots feature's entry (docs/new-brain.md section 1): the value that the
// fit and value half built (what fits, what a kill and a spot are worth, the
// farming spot's type, read by the features above through
// peek[*spots.Spots](b, "spots")) and the claim and rule half: rule "spot", its
// stop, the handlers of the spot (the spot weight on every event, the earning
// window, the own death, the own warp) and the walker's dry hook. The hooks the
// claim and the rule read from features above them are set by the features that
// own them, in their own wire calls (spots.Hooks); a nil one is that feature
// off.
func init() {
	register(featureEntry{place: "spots", feature: botclient.FeatureSpots, tags: []string{"spots"}, always: alwaysSpots, wire: wireSpots})
}

// spotsOf is the value of the place: built by the always part for every
// set (the stop of rule "spot" gives a claim back whatever the persona holds,
// as the present brain's Run does), and found by wire, which sets the walker,
// combat and the hooks of the features below it, none of which the always part
// may build.
func spotsOf(b *Brain) *spots.Spots {
	return valueOf(b, "spots", func() *spots.Spots {
		return spots.New(spots.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Log: b.log, Clock: b.clock,
			Build: func() facts.Build { return b.built },
		})
	})
}

// alwaysSpots supplies the stop of rule "spot": the claim the bot holds is
// given back when Run ends, for a persona that does not name spots too.
func alwaysSpots(b *Brain) {
	b.supplyStop(botclient.FeatureSpots, "spot", spotsOf(b).Leave)
}

func wireSpots(b *Brain) {
	s := spotsOf(b)
	s.SetWalker(b.walker())
	s.SetCombat(peek[*combat.Combat](b, "combat"))
	var reported botclient.Reported
	s.Hooks().Profile = func() charmodel.Profile { return reported.Of(b.world, b.cfg.Travel) }
	b.walkHooks().Dry = s.Dry
	b.walkHooks().WayFrom, b.walkHooks().GateFrom = s.WayFrom, s.GateFrom
	// The row has no stop of its own: alwaysSpots supplied it.
	b.supplyRule(botclient.FeatureSpots, "spot", rule{run: s.Rule})
	b.handleEvery("reweighSpot", func(botclient.Event, time.Time) { s.Reweigh() })
	b.handle("earn", func(ev any, now time.Time) { s.Earn(ev.(botclient.Event), now) },
		botclient.Attack{}, botclient.MagicSkillUse{}, botclient.Die{}, botclient.DeleteObject{})
	handleKind(b, "spotDied", func(e botclient.Die, now time.Time) {
		if e.ObjectID == b.world.Self.ObjectID {
			s.Died(now)
		}
	})
	handleKind(b, "spotArrived", func(e facts.OwnWarp, _ time.Time) { s.Warped(e) })
}

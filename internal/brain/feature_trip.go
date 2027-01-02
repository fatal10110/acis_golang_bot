package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// The gatekeeper trip's entry (docs/new-brain.md section 1): rule "travel", the
// handler of the gatekeeper's page, the sent hook of the clicks and links, the
// two handlers of the bot's own warp (the gatekeeper flag the others read, then
// the trip's end) and the handler of the derived event of a spot claimed after
// a landing. It sets what the packages below read of it: the spots' trip
// planners and fare wait, and the status's trip. The hooks of the features
// above the trip (party, townhops, supplytrip, gear, market, project,
// sevensigns) are set by those features in their own wire calls
// (peek[*trip.Trip](b, "trip").Hooks()); a nil one is that feature off.
func init() {
	register(featureEntry{place: "trip", feature: botclient.FeatureGatekeeperTrip, tags: []string{"trip"}, wire: wireTrip})
}

func wireTrip(b *Brain) {
	sp := peek[*spots.Spots](b, "spots")
	st := peek[*status.Status](b, "status")
	or := peek[*orders.Orders](b, "orders")
	w := b.walker()
	tr := valueOf(b, "trip", func() *trip.Trip {
		return trip.New(trip.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Walker: w, Spots: sp, Status: st,
			Visitor: b.visitor(errand.Config{
				World: b.world, Walker: w, Cfg: &b.cfg, Stand: b.sitStand().Action,
				AppearedAt: func() time.Time { return b.appearedAt },
				Following:  func() bool { return or.Following() != 0 },
			}),
			Recorder: errand.NewRecorder(b.world, b.log, b.metrics), Log: b.log,
		})
	})
	b.addErrand(tr.Errand(b.clock.Now))
	b.supplyRule(botclient.FeatureGatekeeperTrip, "travel", rule{run: tr.Rule})
	handleKind(b, "tripPage", func(e botclient.NpcHtmlMessage, now time.Time) { tr.Page(e, now) })
	b.supplySent("tripSent", []botclient.ActionKind{botclient.ActSelect, botclient.ActTalk, botclient.ActBypass}, tr.Sent)
	// The flag is read before tripWarp ends the trip, by the handlers of the
	// features that answer the teleport a gatekeeper trip asked (the arena, the
	// supply trip, the trainer's hop).
	handleKind(b, "gatekeeperFlag", func(e facts.OwnWarp, _ time.Time) {
		if !e.Fast {
			b.rec.Gatekeeper = tr.Gone()
		}
	})
	handleKind(b, "tripWarp", func(e facts.OwnWarp, now time.Time) {
		if !e.Fast {
			tr.Warped(now)
		}
	})
	// A spot claimed after a landing ends the path the trip was on.
	handleKind(b, "onwardEnd", func(facts.SpotClaimed, time.Time) { tr.EndOnward() })
	if h := sp.Hooks(); h != nil {
		h.PlanTrip, h.StarterTrip, h.LowerTrip, h.SpotTrip = tr.PlanTrip, tr.StarterTrip, tr.LowerTrip, tr.SpotTrip
		h.TripActive, h.Onward, h.UnpaidUntil = tr.Active, tr.Onward, tr.UnpaidUntil
		h.Claimed = func() { b.emit(facts.SpotClaimed{}, b.clock.Now()) }
	}
	if h := st.Hooks(); h != nil {
		h.TripActive = tr.Active
	}
}

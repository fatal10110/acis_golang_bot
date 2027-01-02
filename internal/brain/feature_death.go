package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// The death feature's entry (docs/new-brain.md section 1 and section 5): rule
// "dead" in both tables, rule "leave" of a raised bot (#1701), the handlers of the death's records (enteredDead,
// deathMark, deathLog, recordDeath, trail, penaltyLog, revived, and the
// leader watch "leader"), the calls after a decision (entrySettled,
// trailRuled, standDieCheck), the hooks of a sent restart, resurrection
// answer, /unstuck and use of an item, the breaker's two facts it hands spots
// (Hooks.DeathBars, Hooks.DeathsBroke) and the watch's reset it hands orders
// (Hooks.DropWatch).
//
// The row "leader" is the party's (docs/new-brain.md section 1, the rows of
// party): the party entry supplies it with Death.Leader, sets death's Hooks
// from its own wire (peek[*death.Death](b, "death").Hooks()) and writes the
// leader watch through ResetWatch and MarkBroke. Farming reads Shuns.
//
// Trip comes before death in layerOrder and cannot read it down: this entry
// sets trip's Hooks.LeaderTeleported from Watch().Teleported.

func init() {
	register(featureEntry{place: "death", feature: botclient.FeatureDeath, tags: []string{"death"}, wire: wireDeath})
}

func wireDeath(b *Brain) {
	d := valueOf(b, "death", func() *death.Death {
		return death.New(death.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Log: b.log,
			Build:    func() facts.Build { return b.built },
			Decision: func() string { return b.rules.decision.Rule },
			Errand:   func() string { return b.errandFact().Name },
			Allow:    func(a botclient.Action, now time.Time) bool { return b.pace.Allow(a.Gate(), now) },
			Stand:    b.sitStand(), Escape: b.walker().Escape(),
			Walker: b.walker(), StoodAt: b.stoodAt,
			NearestTown: func(at botclient.Point) *botclient.Point {
				return peek[*status.Status](b, "status").NearestTown(at)
			},
			Combat: peek[*combat.Combat](b, "combat"), Spots: peek[*spots.Spots](b, "spots"),
			Pvp: peek[*pvp.Pvp](b, "pvp"), Orders: peek[*orders.Orders](b, "orders"),
		})
	})
	r := rule{run: d.Rule}
	b.supplyRule(botclient.FeatureDeath, "dead", r)
	b.supplyRule(botclient.FeatureDeath, "leave", rule{run: d.Leave})
	b.supplyStoreRule(botclient.FeatureDeath, "dead", r)

	// The repeated-death breaker is spots' fact, and farming reads Shuns.
	if h := peek[*spots.Spots](b, "spots").Hooks(); h != nil {
		h.DeathBars, h.DeathsBroke = d.Bars, d.Broke
	}
	// The leader watch is death's: orders resets it when a withdrawal is found
	// in no party and when an invitation is answered with one waiting.
	if h := peek[*orders.Orders](b, "orders").Hooks(); h != nil {
		h.DropWatch = d.ResetWatch
	}
	// Trip is below death and cannot read the watch down, so death hands it the
	// fact: the leader was seen teleporting.
	if h := peek[*trip.Trip](b, "trip").Hooks(); h != nil {
		h.LeaderTeleported = func() bool { return d.Watch().Teleported }
	}

	// Before the world applies an event: the Die as the bot entered the world
	// with it, then the penalty it had; the death's record and the breaker's
	// read the attackers the Die clears.
	b.handleEvery("enteredDead", func(ev botclient.Event, _ time.Time) { b.rec.EnteredDie = d.EnteredDead(ev) })
	b.handleEvery("deathMark", func(botclient.Event, time.Time) { b.rec.Penalty = d.PenaltyMark() })
	handleKind(b, "deathLog", d.Died)
	handleKind(b, "recordDeath", d.Record)
	// After it: the trail samples the life, the penalty's log compares the
	// level with the mark, and the leader watch reads the applied party.
	b.handleEvery("trail", func(_ botclient.Event, now time.Time) { d.Observe(now) })
	b.handleEvery("penaltyLog", func(botclient.Event, time.Time) { d.PenaltyLog(b.rec.Penalty) })
	b.handle("leader", func(ev any, now time.Time) { d.Event(ev.(botclient.Event), now) },
		botclient.SystemMessage{}, botclient.TeleportToLocation{}, botclient.CharInfo{},
		botclient.PartySmallWindowAll{}, botclient.PartySmallWindowAdd{},
		botclient.PartySmallWindowDelete{}, botclient.PartySmallWindowDeleteAll{})
	handleKind(b, "revived", d.Revived)
	handleKind(b, "raisedCut", d.CastCut)
	handleKind(b, "raisedWarp", d.Warped)

	// After a decision: the entry settles, the trail records the rule, the
	// stand-and-die line counts the decision.
	b.supplyAfter("entrySettled", func(string, botclient.Action, time.Time) { d.Settled() })
	b.supplyAfter("trailRuled", func(rule string, _ botclient.Action, now time.Time) { d.Ruled(rule, now) })
	b.supplyAfter("standDieCheck", func(rule string, a botclient.Action, now time.Time) { d.StandDie(rule, a, now) })

	// After a frame went out: the restart's record and retry clock, the
	// resurrection answer's offer, the rule's /unstuck, a Scroll of Escape read
	// after the leader.
	b.supplySent("restartSent", []botclient.ActionKind{botclient.ActRestart},
		func(_ botclient.Action, now time.Time) { d.RestartSent(now) })
	b.supplySent("dlgAnswerSent", []botclient.ActionKind{botclient.ActDlgAnswer},
		func(_ botclient.Action, now time.Time) { d.DlgAnswerSent(now) })
	b.supplySent("escapeSent", []botclient.ActionKind{botclient.ActUserCommand}, d.EscapeSent)
	b.supplySent("escapeScrollSent", []botclient.ActionKind{botclient.ActUseItem}, d.ScrollSent)
}

package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/outcome"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
)

// The pvp feature's entry (docs/new-brain.md section 1): the world model of the players in sight (the template's slot "pvp"),
// MayFight's fight rule, the duel, the arenas, the bystander rule and the facts
// combat reads of them (Combat.Hooks), and the guards, the break-off and the
// karma (the rule "guard", the call "karmaTick", the handlers "karma" and
// "castCool", the sent hooks of the guards, the counters, the interrupts and the
// cures, the PvP cast order combat runs against a player), and the duel ground,
// the CP stock and the gear's mix table (the last third: pvp.Wire sets their
// hooks, and the market, the priest and the gear model call the readers).

func init() {
	register(featureEntry{place: "pvp", feature: botclient.FeaturePvPGuards, tags: []string{"pvp", "guard"}, wire: wirePvP})
}

func wirePvP(b *Brain) {
	c := peek[*combat.Combat](b, "combat")
	// The run's duel tally is the panel link's; with no link it is kept nowhere.
	var duels func() botclient.DuelTally
	var setDuels func(botclient.DuelTally)
	if l := b.cfg.Link(); l != nil {
		duels, setDuels = l.Duels, l.SetDuels
	}
	p := valueOf(b, "pvp", func() *pvp.Pvp {
		return pvp.New(pvp.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Combat: c, Walker: b.walker(), Rand: b.rng,
			Build: func() facts.Build { return b.built }, Metrics: b.metrics,
			Duels: duels, SetDuels: setDuels,
			WakeBy: b.wakeBy, EnteredDie: func() bool { return b.rec.EnteredDie },
			Meter: peek[*usemeter.Meter](b, "usemeter"),
		})
	})
	// The world model keeps every event after the world applied it; the
	// reaction it asks for is the record's PvPAt, which the kernel arms
	// after the lists (a PvP event's reaction moves one armed later earlier,
	// never later: D35).
	b.handleEvery("pvp", func(ev botclient.Event, now time.Time) {
		if at := p.Keep(ev, now); !at.IsZero() {
			b.rec.PvPAt = at
		}
	})
	if h := c.Hooks(); h != nil {
		// The duel's state is read at the clock's now, as the decision
		// that asks for it is: the stale duel it drops is the same one.
		h.Duel = func() facts.Duel {
			now := b.clock.Now()
			return facts.Duel{Active: p.InDuel(now), Foe: p.DuelFoe(now)}
		}
		h.Fight = p.Fight
		h.StandIn = p.StandIn
		h.MoveOK = p.MoveOK
		h.SameArena = p.SameArena
		h.CastInRange = p.CastInRange
		h.StepHeld = p.StepHeld
		h.LongCastHeld = p.LongCastHeld
		h.Archetype = p.Archetype
		h.SupportAllowed = p.SupportAllowed
		h.PoleHeld = p.PoleHeld
		h.PoleReposition = p.PoleReposition
		h.PvPFoe = p.PvPFoe
		h.FirstSummon = p.FirstSummon
		h.PkFightBack = p.PkFightBack
		h.PvPCast = p.PvPCast
		h.SelectPending = p.SelectPending
		h.SwingHeld = p.SwingHeld
		h.MeleeInRange = p.MeleeInRange
		h.KarmaLine = p.KarmaLine
	}
	wirePvPGuards(b, p)
	wirePvPBuffs(b, p)
}

// wirePvPGuards is the guards', the break-off's, the karma's, the duel ground's
// and the mix table's part of the entry (the second and last thirds of pvp): the rule "guard" between "escape" and "heal", the
// call "karmaTick", the handlers "karma" (the bot's death before the world clears
// its attackers, and the victim's) and "castCool", the interrupts due at the top
// of a wake, the guards' wake and the edge wake after a decision's frame, the sent
// hooks (guard before fight, as the send list orders them), the walker's karma
// area, and the hooks of the features below it that read pvp: spots' failed walk
// and its karma lift, outcome's summon owner and status' PvP view.
func wirePvPGuards(b *Brain, p *pvp.Pvp) {
	p.Wire()
	p.AddWake(p.GuardWake)
	b.edge = p.EdgeCross
	b.wakeFirst = append(b.wakeFirst, func(now time.Time) error {
		p.InterruptsDue(now)
		return nil
	})
	b.supplyRule(botclient.FeaturePvPGuards, "guard", rule{run: p.GuardRule})
	b.supplyCall("karmaTick", p.KarmaTick)
	b.handle("karma", func(ev any, now time.Time) { p.KarmaEvent(ev.(botclient.Event), now) },
		botclient.Die{}, botclient.DeleteObject{})
	handleKind(b, "castCool", func(e facts.OwnCastAnswered, now time.Time) { p.CastCool(e.Use, now) })
	b.supplySentEvery("guardSent", p.GuardSent)
	b.supplySentEvery("fightSent", p.FightSent)
	b.supplySent("duelAnswerSent", []botclient.ActionKind{botclient.ActDuelAnswer}, p.DuelAnswerSent)
	b.supplySent("interruptSent", []botclient.ActionKind{botclient.ActCast}, p.InterruptSent)
	b.supplySent("cureSent", []botclient.ActionKind{botclient.ActUseItem}, p.CureSent)
	b.walkHooks().KarmaArea = p.KarmaArea
	if h := peek[*spots.Spots](b, "spots"); h != nil {
		h.Hooks().KarmaWalkFailed = p.KarmaWalkFailed
		p.Hooks().KarmaLifted = h.Forgive
	}
	if h := peek[*outcome.Outcome](b, "outcome").Hooks(); h != nil {
		h.SummonOwner = p.OwnerName
	}
	if h := peek[*status.Status](b, "status").Hooks(); h != nil {
		h.PvP = p.Status
	}
}

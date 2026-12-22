package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

// The pvp feature's entry (docs/new-brain.md section 1), its first third: the
// world model of the players in sight (the template's slot "pvp"), MayFight's
// fight rule, the duel, the arenas, the bystander rule and the facts combat
// reads of them (Combat.Hooks). The guards, the break-off and the karma, and
// the gear and the duel ground are the next two thirds, which set the hooks of
// pvp.Hooks through peek[*pvp.Pvp](b, "pvp").Hooks().

func init() {
	register(featureEntry{place: "pvp", feature: botclient.FeaturePvPGuards, tags: []string{"pvp"}, wire: wirePvP})
}

func wirePvP(b *Brain) {
	c := peek[*combat.Combat](b, "combat")
	p := valueOf(b, "pvp", func() *pvp.Pvp {
		return pvp.New(pvp.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Combat: c, Walker: b.walker(), Rand: b.rng,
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
	}
	wirePvPBuffs(b, p)
}

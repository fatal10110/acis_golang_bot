package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// The combat feature's entry (docs/new-brain.md section 1): the engagement
// and casting half (the handlers of the arm's inline writes, the own-cast
// derived event, the send hooks, the walker and the sit/stand toggle it takes
// from the kernel) and the rows critical, heal, outnumbered and attacked, with
// the fight and the flee they run, the cast refusal and the record of the
// items used.

func init() {
	register(featureEntry{place: "combat", feature: botclient.FeatureCombat, tags: []string{"combat"}, wire: wireCombat})
}

func wireCombat(b *Brain) {
	c := valueOf(b, "combat", func() *combat.Combat {
		return combat.New(combat.Deps{
			World: b.world, Persona: &b.cfg.Persona, Travel: b.cfg.Travel, Markers: b.cfg.Markers(),
			Build:  func() facts.Build { return b.built },
			Walker: b.walker(), Stand: b.sitStand(), Rand: b.rng,
			Hooks: combat.Hooks{Slot: func() botclient.Command { return view.Slot(&b.cfg) }},
		})
	})
	b.handle("engaged", func(ev any, _ time.Time) { c.Engaged(ev.(botclient.Event)) },
		botclient.ActionFailed{}, botclient.MyTargetSelected{}, botclient.TargetUnselected{}, botclient.AutoAttackStop{}, botclient.Die{})
	b.handle("once", func(ev any, _ time.Time) { c.Once(ev.(botclient.Event)) },
		botclient.MyTargetSelected{}, botclient.TargetUnselected{})
	// The object a Die or a DeleteObject is about: a respawn is given a dead
	// NPC's object id, so what the bot kept of it goes.
	gone := func(forget func(id int32)) anyHandler {
		return func(ev any, _ time.Time) {
			switch e := ev.(type) {
			case botclient.Die:
				forget(e.ObjectID)
			case botclient.DeleteObject:
				forget(e.ObjectID)
			}
		}
	}
	b.handle("opened", gone(c.ForgetOpened), botclient.Die{}, botclient.DeleteObject{})
	b.handle("forgetOnce", gone(c.ForgetOnce), botclient.Die{}, botclient.DeleteObject{})
	b.handle("forgetSide", gone(c.ForgetSide), botclient.Die{}, botclient.DeleteObject{})
	handleKind(b, "tries", func(e botclient.DeleteObject, _ time.Time) { c.ForgetTries(e.ObjectID) })
	handleKind(b, "swingLanded", c.SwingLanded)
	// The bot's own cast answered: the derived event runs the list of its
	// handlers, combat's and the other features' that name it.
	handleKind(b, "ownCast", func(e botclient.MagicSkillUse, now time.Time) {
		if c.Own(e) {
			b.emit(facts.OwnCastAnswered{Use: e}, now)
		}
	})
	handleKind(b, "standCaster", func(e facts.OwnCastAnswered, _ time.Time) { c.StandCaster(e.Use) })
	handleKind(b, "onceCast", func(e facts.OwnCastAnswered, now time.Time) { c.OnceCast(e.Use, now) })
	handleKind(b, "castAt", func(facts.OwnCastAnswered, time.Time) { c.CastAnswered() })
	handleKind(b, "unseen", func(e facts.OwnCastAnswered, _ time.Time) { c.Seen(e.Use) })
	handleKind(b, "castLanded", func(e facts.OwnCastAnswered, now time.Time) { c.CastLanded(e.Use, now) })
	// The cast in flight a system message refuses ends at once, and its skill
	// is held for castRefusedHold: the handler works the refusal out, and the
	// derived event runs the list of those that end the cast.
	handleKind(b, "castOutcome", func(e botclient.SystemMessage, now time.Time) {
		if c.RefusesCast(e.ID, now) {
			b.emit(facts.CastRefused{ID: e.ID}, now)
		}
	})
	handleKind(b, "castRefused", func(e facts.CastRefused, now time.Time) { c.CastRefused(e.ID, now) })
	// The rows, in the play table's order (rules.go names it).
	b.supplyRule(botclient.FeatureCombat, "critical", rule{run: c.RuleCritical})
	b.supplyRule(botclient.FeatureCombat, "heal", rule{run: c.RuleHeal})
	b.supplyRule(botclient.FeatureCombat, "outnumbered", rule{run: c.RuleOutnumbered})
	b.supplyRule(botclient.FeatureCombat, "attacked", rule{run: c.RuleAttacked})
	b.supplySent("attackSent", []botclient.ActionKind{botclient.ActAttack}, c.AttackSent)
	b.supplySent("castSent", []botclient.ActionKind{botclient.ActCast}, c.CastSent)
	b.supplySent("usedAtSent", []botclient.ActionKind{botclient.ActUseItem}, c.ItemSent)
	b.supplySent("moveSent", []botclient.ActionKind{botclient.ActMove, botclient.ActSitStand}, c.MoveSent)
}

package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
)

// The loot feature's entry (docs/new-brain.md section 1 and section 5): the
// rows "overweight", "overweight hold" and "loot" of the play table, the
// handler "loot" of the creatures fought and the items seen (Attack,
// MagicSkillUse, SpawnItem, DropItem, GetItem, DeleteObject and the bot's own
// warp), the handlers of the server's refusals ("lootFailed", "lootRefused"),
// the send hook "lootSent" (every kind: a frame that is no pickup ends the
// pending answer) and the call "groundLogTick" before the first rule.
//
// It sets combat's Hooks.LootQueued (a stance with nothing to fight holds the
// turn while a queued item waits) and orders' Hooks.StayLeavesMateDrops. The
// features above (party, shop, gear, valuables) set loot's Hooks from their own
// wire calls (peek[*loot.Loot](b, "loot").Hooks()); party calls Fits, Own and
// Requeue down. The per-object forgetting the loot does is its own handler's:
// pvp's Forget hooks are not used.
//
// The loot counters (loot.Deps.Metrics) and the session's line of what became of
// the scrolls and wanted items (the end call) are the loot's own, #1550.
//
// The ground-pile line is written at every decision of a set that names loot,
// which is every set: every persona is composed from the hunting part, which
// holds Loot (TestEverySetNamesLoot, #1421), so the new brain writes it where
// the present one does.

func init() {
	register(featureEntry{place: "loot", feature: botclient.FeatureLoot, tags: []string{"loot"}, wire: wireLoot})
}

func wireLoot(b *Brain) {
	c := peek[*combat.Combat](b, "combat")
	l := valueOf(b, "loot", func() *loot.Loot {
		return loot.New(loot.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Log: b.log, Metrics: b.metrics,
			Walker: b.walker(), Stand: b.sitStand(),
			Combat: c, Pvp: peek[*pvp.Pvp](b, "pvp"), Servitor: peek[*servitor.Servitor](b, "servitor"),
			Build: func() facts.Build { return b.built },
			Meter: peek[*usemeter.Meter](b, "usemeter"), Shots: peek[*shots.Shots](b, "shots"),
			Allow:   func(a botclient.Action, now time.Time) bool { return b.pace.Allow(a.Gate(), now) },
			StoodAt: b.stoodAt,
			// A queued drop arms the reaction delay once, so the pickup follows
			// the kill; one already armed is kept.
			React: func(now time.Time) {
				if b.reactAt.IsZero() {
					b.reactAt = now.Add(b.reactDelay())
				}
			},
		})
	})
	if h := c.Hooks(); h != nil {
		h.LootQueued = l.Queued
	}
	if h := peek[*orders.Orders](b, "orders").Hooks(); h != nil {
		h.StayLeavesMateDrops = l.StayLeavesMateDrops
	}
	b.supplyRule(botclient.FeatureLoot, "overweight", rule{run: l.Overweight})
	b.supplyRule(botclient.FeatureLoot, "overweight hold", rule{run: l.OverweightHold})
	b.supplyRule(botclient.FeatureLoot, "loot", rule{run: l.Rule})
	b.supplyCall("groundLogTick", l.GroundLog)
	b.handle("loot", func(ev any, now time.Time) { l.Event(ev.(botclient.Event), now) },
		botclient.Attack{}, botclient.MagicSkillUse{}, botclient.SpawnItem{}, botclient.DropItem{},
		botclient.GetItem{}, botclient.DeleteObject{}, botclient.TeleportToLocation{})
	handleKind(b, "lootFailed", func(_ botclient.ActionFailed, now time.Time) { l.Failed(now) })
	handleKind(b, "lootRefused", func(e botclient.SystemMessage, now time.Time) { l.Refused(e.ID, now) })
	b.supplySentEvery("lootSent", l.Sent)
	// The session's line of the recipe scrolls and wanted items the loot met.
	b.ends = append(b.ends, l.End)
}

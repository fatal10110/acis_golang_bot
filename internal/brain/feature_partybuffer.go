package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/buffs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/rest"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
)

// The party buffer's entry (docs/new-brain.md sections 1 and 5; docs/new-brain/
// partybuffer.md): the rows "combat rebuff" and "buff reach" of the play table,
// the filter "bufferStays" (the errands a buffer staying with its bot party
// skips), the handlers "buffLapse" (PartySpelled, before Apply) and "leaderHit"
// (Attack and MagicSkillUse), and the plan's alarm as a wake source.
//
// It sets what the features below read of it: combat's BuffsMembers and
// AssistTarget, rest's BuffsMembers, RebuffCost and LeaderEngaged, status'
// BuffsMissing and BuffsLapsed, orders' AssistTarget and DropPlans (the
// assist plan's drop; party chains its own after it), and buffs' MateAt. Its own
// hooks (PartyTrip, TownOf) are the party's, set from its wire call
// (peek[*partybuffer.PartyBuffer](b, "partybuffer").Hooks()); with no party the
// buffer's Stays holds nothing back. Row "assist" and the defended target are
// party's.

func init() {
	register(featureEntry{place: "partybuffer", feature: botclient.FeaturePartyBuffer, tags: []string{"partybuffer"}, wire: wirePartyBuffer})
}

func wirePartyBuffer(b *Brain) {
	pb := valueOf(b, "partybuffer", func() *partybuffer.PartyBuffer {
		return partybuffer.New(partybuffer.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Build: func() facts.Build { return b.built },
			Combat: peek[*combat.Combat](b, "combat"), Buffs: peek[*buffs.Buffs](b, "buffs"),
			Rest: peek[*rest.Rest](b, "rest"), Orders: peek[*orders.Orders](b, "orders"),
			Walker: b.walker(), Stand: b.sitStand(), Metrics: b.metrics, Rand: b.rng,
			OnErrand: func() bool { return b.errandFact().Active },
		})
	})
	if h := peek[*combat.Combat](b, "combat").Hooks(); h != nil {
		h.BuffsMembers = pb.BuffsMembers
		h.AssistTarget = pb.AssistTarget
	}
	if h := peek[*rest.Rest](b, "rest").Hooks(); h != nil {
		h.BuffsMembers = pb.BuffsMembers
		h.RebuffCost = pb.RebuffCost
		h.LeaderEngaged = pb.LeaderEngaged
	}
	if h := peek[*status.Status](b, "status").Hooks(); h != nil {
		h.BuffsMissing = pb.BuffsMissing
		h.BuffsLapsed = pb.BuffsLapsed
	}
	if h := peek[*orders.Orders](b, "orders").Hooks(); h != nil {
		h.AssistTarget = pb.Target
		prev := h.DropPlans
		h.DropPlans = func() {
			pb.Drop()
			if prev != nil {
				prev()
			}
		}
	}
	if h := peek[*buffs.Buffs](b, "buffs").Hooks(); h != nil {
		h.MateAt = func(id int32, now time.Time) (botclient.Point, bool) {
			at, _, ok := pb.MateAt(id, now)
			return at, ok
		}
	}
	b.supplyRule(botclient.FeaturePartyBuffer, "combat rebuff", rule{run: pb.CombatRebuff})
	b.supplyRule(botclient.FeaturePartyBuffer, "buff reach", rule{run: pb.BuffReach})
	b.supplyFilter("bufferStays", func(now time.Time) skipSet {
		if pb.Stays(now) {
			return staysRows
		}
		return nil
	})
	handleKind(b, "buffLapse", pb.LapseEvent)
	b.handle("leaderHit", func(ev any, now time.Time) { pb.Event(ev.(botclient.Event), now) },
		botclient.Attack{}, botclient.MagicSkillUse{})
	b.wakes = append(b.wakes, wakeSource{name: "buffer", due: pb.Due, spend: pb.Spend})
}

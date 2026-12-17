package view

import (
	"math"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// tradeRange is how close a trade partner must stand and tradeRangeMargin how
// much of it the bot keeps back, as botclient's.
const (
	tradeRange       = 150
	tradeRangeMargin = 30
)

// dist2 is the squared horizontal distance between a and b.
func dist2(a, b botclient.Point) int64 {
	dx, dy := int64(a.X-b.X), int64(a.Y-b.Y)
	return dx*dx + dy*dy
}

// MayFlee reports whether a run away at now could end the fight: always, but
// with FleeOutrun while a live creature attacking the bot runs as fast as it
// or faster (effective run speeds, NPCInfo and CharInfo against UserInfo). It
// replaces Brain.mayFlee.
func MayFlee(w *botclient.World, p *botclient.Persona, now time.Time) bool {
	if !p.FleeOutrun {
		return true
	}
	run := w.Self.RunSpeed
	for id := range w.Attackers {
		if o := w.Object(id); o != nil && !o.Dead && w.Attacking(id, now) && o.RunSpeed >= run {
			return false
		}
	}
	return true
}

// SafeToEscape reports whether the bot may read its Scroll of Escape at now:
// nothing attacks it. Only an attacker can spoil the read: the recall (item
// skill 2013) is not a magic cast, so a hit cannot break it
// (cast/controller.go InterruptOnDamage), and what aborts it is the bot's
// death or a stun, sleep or paralysis a fight lands (skill/effect/hooks_cc.go).
// A monster that would attack on sight within its aggro range but has not
// does not block it: at a starter spot nearly every monster has one (#251),
// and one that closes in during the read only deals damage. It replaces
// Brain.safeToEscape.
func SafeToEscape(w *botclient.World, now time.Time) bool {
	for id := range w.Attackers {
		if w.Attacking(id, now) {
			return false
		}
	}
	return true
}

// Immobile reports whether Ultimate Defense (110, an ImobileBuff) locks the
// bot in place at now (docs/pvp/layer.md "Ultimate Defense"): its own effect
// list shows it still running. While it is on no walk starts: the server
// idles a player that cannot move on any move, dropping every intention
// (network/movement.go startLiveMove, live_player.go tryToIdle). It replaces
// Brain.immobile.
func Immobile(w *botclient.World, now time.Time) bool {
	end, ok := w.Buffs[botclient.SkillUltimateDefense]
	return ok && (end.IsZero() || now.Before(end))
}

// NearestNPC is the object id of the live NPC of template npcID in sight
// nearest to at, 0 when none is in sight. It replaces Brain.nearestNPC.
func NearestNPC(w *botclient.World, npcID int32, at botclient.Point, now time.Time) int32 {
	var best int32
	var bestDist int64
	for id, o := range w.Objects {
		if o.Kind != botclient.KindNPC || o.NPCID != npcID || o.Dead {
			continue
		}
		if d := dist2(at, o.Position(now)); best == 0 || d < bestDist {
			best, bestDist = id, d
		}
	}
	return best
}

// InTradeRange reports whether the player partner is in sight and within
// tradeRange-tradeRangeMargin of the bot at now. It replaces
// Brain.inTradeRange.
func InTradeRange(w *botclient.World, partner int32, now time.Time) bool {
	o := w.Objects[partner]
	if o == nil {
		return false
	}
	a, c := w.Self.Position(now), o.Position(now)
	dz := int64(a.Z - c.Z)
	const r = tradeRange - tradeRangeMargin
	return dist2(a, c)+dz*dz <= r*r
}

// SignsMode reports whether the bot plays Seven Signs member mode: its
// character is named in Persona.SevenSigns.Members. It replaces
// Brain.signsMode.
func SignsMode(w *botclient.World, p *botclient.Persona) bool {
	return p.SevenSigns.Member(w.Self.Name)
}

// TakesDuels reports whether the persona takes duel challenges: it has the
// feature and its policy says so (PvPPolicy.Duels). It replaces
// Brain.takesDuels.
func TakesDuels(p *botclient.Persona) bool {
	return p.Has(botclient.FeatureDuels) && p.PvP.Duels
}

// ProjectShare is the most a visit spends on the project tier with left
// adena past its floor: ProjectPolicy.Share percent of it, 0 for none. It
// replaces Brain.projectShare.
func ProjectShare(p *botclient.Persona, left int64) int64 {
	return max(left, 0) * int64(p.Project.Share) / 100
}

// Reaches reports whether left adena has a goal costing price within reach:
// it is at least GearPolicy.SaveFrom percent of the price, so the bot saves
// for the goal. It replaces Brain.reaches.
func Reaches(p *botclient.Persona, price, left int64) bool {
	from := int64(p.Gear.SaveFrom)
	return from > 0 && left > 0 && left*100 >= price*from
}

// RecipeWorth is the planner's capped value of recipe target t's scroll: the
// target's value (craftplan.Target.Value) up to SpotPolicy.RecipeValueMax. It
// replaces Brain.recipeWorth.
func RecipeWorth(p *botclient.Persona, t craftplan.Target) int64 {
	return min(t.Value, p.Spots.RecipeValueMax)
}

// RestockOf is the Restock row of the bot's class for template id, the
// explicit override of its trip target. It replaces Brain.restockOf.
func RestockOf(w *botclient.World, p *botclient.Persona, id int32) (botclient.Restock, bool) {
	for _, r := range p.Shop.Restock {
		if r.Item == id && r.For.Fits(w.Self.ClassID) {
			return r, true
		}
	}
	return botclient.Restock{}, false
}

// TripCount is a trip's worth of rate per minute of fighting, margin
// included. It replaces Brain.tripCount.
func TripCount(p *botclient.Persona, rate float64) int32 {
	s := &p.Supply
	return int32(math.Ceil(rate * float64(s.TripMinutes) * float64(100+s.Margin) / 100))
}

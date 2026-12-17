package walk

import (
	"time"

	actorplayer "github.com/fatal10110/acis_golang/shared/model/actor/player"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// What a follower's swim is budgeted on (#1276). The server drowns a swimmer
// once a second past its breath: the countdown starts when the player enters
// water and restarts on a water exit (acis_golang network/taskeffects.go
// breathTime, keepBreath, Drown, drownDamage; task/water.go), and the damage
// of a second is
//
//	max HP x race breath multiplier x rate
//
// with rate 0.001724 for a fighter and 0.002698 for a mage. The breath is 60 s
// times the multiplier (Race.BreathMultiplier), so with HP the swimmer has
// left, HP / (max HP x multiplier x rate) seconds outlast it: 250 to 725 s
// from full HP, ignoring regeneration.
const (
	// breathSeconds is the base breath, before the race multiplier.
	breathSeconds = 60.0
	// drownFighter and drownMage are drownDamage's rates per second of the
	// race-scaled max HP.
	drownFighter = 0.001724
	drownMage    = 0.002698
	// swimBreathMargin is the share of the breath a swim counts on: the
	// bot cannot see a Breath stat change, and it learns of the water at its
	// next stop. Half is the old swimBreath of 24 s for the dwarf's 48 s.
	swimBreathMargin = 0.5
	// swimHPReserve is the share of max HP a swim never spends on
	// drowning: damage from monsters, the latency, the regeneration the
	// formula ignores, and the damage a bot that leaves the water and comes
	// back keeps (only the breath restarts).
	swimHPReserve = 0.5
	// swimMonsterReserve is the further share of max HP kept for each
	// attackable monster standing in water in sight: what it deals the
	// swimmer is no drowning.
	swimMonsterReserve = 0.1
)

// swimBudget is how long a follower's swim may last from now: what is left
// of the breath, scaled by swimBreathMargin, plus the time the HP above the
// reserve outlasts drowning. wet is how long the bot has been in water,
// mobs the monsters in water in sight. A bot whose HP or max HP is unknown
// (before its first StatusUpdate) or is gone gets the old fixed swimBreath.
func swimBudget(s *botclient.SelfState, wet time.Duration, mobs int) time.Duration {
	if s.MaxHP <= 0 || s.HP <= 0 {
		return swimBreath
	}
	mult := actorplayer.Race(s.Race).BreathMultiplier()
	rate := drownFighter
	if isMystic(s.ClassID) {
		rate = drownMage
	}
	left := max(0, breathSeconds*mult-wet.Seconds())
	spare := float64(s.HP)/float64(s.MaxHP) - swimHPReserve - float64(mobs)*swimMonsterReserve
	secs := swimBreathMargin * left
	if spare > 0 {
		// HP / (max HP x mult x rate), the fraction first.
		secs += spare / (mult * rate)
	}
	return time.Duration(secs * float64(time.Second))
}

// isMystic reports whether class id classID is one of the mystic classes, the
// server's mage test (every class whose root is a mystic base class).
func isMystic(classID int32) bool {
	return botclient.MysticClasses.Fits(classID)
}

// trackWet follows how long the bot has stood in water, from the stops of a
// walk (walkStep), which are where it can see: a bot that comes upon water
// within a segment has been in it since its last stop in the dry at the
// latest, so that is the start counted, the server's countdown restarting
// on a water exit (breathTime).
func (w *Walker) trackWet(now time.Time) {
	s := &w.world.Self
	p := s.Position(now)
	if w.nav == nil || !w.nav.Water.Contains(int(p.X), int(p.Y), int(p.Z)) {
		w.wet.since, w.wet.dry = time.Time{}, now
		return
	}
	if w.wet.since.IsZero() {
		w.wet.since = w.wet.dry
		if w.wet.since.IsZero() {
			w.wet.since = now
		}
	}
}

// WetFor is how long the bot has stood in water at now by trackWet.
func (w *Walker) WetFor(now time.Time) time.Duration {
	if w.wet.since.IsZero() {
		return 0
	}
	return max(0, now.Sub(w.wet.since))
}

// swimMonsters counts the attackable monsters in sight that stand in water
// (swimMonsterReserve).
func (w *Walker) swimMonsters(now time.Time) int {
	if w.nav == nil {
		return 0
	}
	n := 0
	for _, o := range w.world.Objects {
		if o.Kind != botclient.KindNPC || !o.Attackable || o.Dead {
			continue
		}
		p := o.Position(now)
		if w.nav.Water.Contains(int(p.X), int(p.Y), int(p.Z)) {
			n++
		}
	}
	return n
}

// FollowSwim is the longest stretch of water, in world units, a follower's
// plan may swim at now: its swim speed times swimBudget. Any other walk keeps
// one breath (walker.breath).
func (w *Walker) FollowSwim(now time.Time) float64 {
	s := &w.world.Self
	return float64(s.SwimSpeed) * swimBudget(s, w.WetFor(now), w.swimMobs).Seconds()
}

// followWater counts and logs, at INFO, a follow plan from pos that just ended
// unreachable because of water (#1276): its swim was refused with water near
// the way (walker.swimRefused: no swim speed, or the swim budget does not
// cover the way), the leader stands in water, or the bot does and no landing
// is in reach. Once per episode, from the first such plan to the next follow
// plan that finds a route (walker.wetGiveUp): a moving leader starts a walk
// every move. The DEBUG "follow plan" line says every follow plan's reason.
func (w *Walker) followWater(pos botclient.Point, ok bool, now time.Time) {
	if ok {
		w.wetGiveUp = false
		return
	}
	if w.status != Unreachable || w.wetGiveUp || w.nav == nil {
		return
	}
	switch w.reason {
	case reasonNoRoute, reasonBudget, reasonIsolated:
	default:
		return
	}
	s := &w.world.Self
	p := s.Position(now)
	botWet := w.nav.Water.Contains(int(p.X), int(p.Y), int(p.Z))
	leaderWet := w.nav.Water.Contains(int(w.dest.X), int(w.dest.Y), int(w.dest.Z))
	if !w.swimRefused && !leaderWet && !botWet {
		return
	}
	w.wetGiveUp = true
	w.metrics.NavFollowWater()
	w.log.Info("follow unreachable by water", "from", pos, "to", w.dest, "reason", w.reason,
		"swim_speed", s.SwimSpeed, "swim_limit", int(w.plan.Swim), "wet_s", int(w.WetFor(now).Seconds()),
		"hp", s.HP, "max_hp", s.MaxHP, "mobs", w.swimMobs, "leader_wet", leaderWet, "bot_wet", botWet)
}

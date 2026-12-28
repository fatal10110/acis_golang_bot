package party

import (
	"maps"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// The walk of a raiser to a corpse in sight that the server would not walk it to
// (#1277). The server walks a cast or a scroll asked out of range in a straight
// line, MoveToPawn, never around anything, and drops it where the geodata closes
// that line, with msgCastTooFar (network/targeting.go onPlayerArrivedBlocked). A
// raiser that only asked again every cast timeout stood there for the dead bot's
// whole wait, its claim keeping every other raiser off the corpse.
const (
	// msgCastTooFar is SystemMessage 748 (DIST_TOO_FAR_CASTING_STOPPED), the
	// server's answer to a walk to a cast target that ended blocked.
	msgCastTooFar = 748
	// raiseSightHeight is a corpse's collision height for the sight check, the
	// one the fight rules take for a cast's target.
	raiseSightHeight = 25
)

// raiseNeedsWalk reports whether the bot walks its own way to the corpse id before
// it raises it by skill: the corpse is out of cast range or out of the bot's sight,
// and either the straight line to it is closed or the server has already cut a walk
// to it (cut, RaiseProposed). Without geodata every line is open.
func (p *Party) raiseNeedsWalk(id, skill int32, now time.Time) bool {
	wk, o := p.follow.d.Walker, p.w.Object(id)
	if wk == nil || o == nil {
		return false
	}
	r, approach := p.follow.d.Combat.CastReach(skill)
	if !approach {
		return false
	}
	w := wk.Size()
	from, to := p.w.Self.Position(now), o.Position(now)
	if r.Holds(from, to) && w.SightOpen(from, to, raiseSightHeight) {
		return false
	}
	return p.follow.raise.cut[id] || !w.LineOpen(from, to)
}

// raiseWalkBar is why the bot does not set out for the corpse id in sight at now,
// "" when it may: the gates of a walk to a corpse out of sight (raiseWalk), and an
// aggressive monster there that it could not take (deadlyAt).
func (p *Party) raiseWalkBar(id int32, now time.Time) string {
	s := &p.w.Self
	switch {
	case p.PartyTrip() || p.townErrand(now):
		return "trip"
	case below(s.HP, s.MaxHP, raiseWalkHP) || !view.SafeToEscape(p.w, now):
		return "unsafe"
	case p.deadlyAt(p.w.Object(id).Position(now), now):
		return "danger"
	}
	return ""
}

// deadlyAt reports whether a live aggressive monster in sight whose level is over
// the bot's plus what its spots allow (SpotPolicy.AggroAboveOf, the bound a far
// walk to a spot and a walk to ground loot keep) has at within its aggro range:
// the one that lies there would have company. Without a travel map nothing is
// known.
func (p *Party) deadlyAt(at Point, now time.Time) bool {
	t := p.cfg.Travel
	if t == nil {
		return false
	}
	level := int(p.w.Self.Level)
	bound := level + p.p.Spots.AggroAboveOf(level)
	for _, o := range p.w.Objects {
		if o.Kind != botclient.KindNPC || o.Dead || o.Summon || !o.Attackable {
			continue
		}
		r := int64(t.AggroOf(o.NPCID))
		if r > 0 && t.LevelOf(o.NPCID) > bound && horizontal2(o.Position(now), at) <= r*r {
			return true
		}
	}
	return false
}

// raiseApproach is the next move of the bot's own routed walk to the corpse id in
// sight ("walking"), which Raise leaves for the cast once the line to it opens or
// it is in range and sight (raiseNeedsWalk). Where no route leads on, or the walk
// arrives and the cast still is not to be had from there, the bot leaves the
// corpse alone for raiseWalkHold, gives up its claim so another raiser may try
// ("no_route") and reports false. The walker stands the bot up first. One move
// per decision (MoveBackwardToLocation, the frame pacer's limit).
func (p *Party) raiseApproach(id int32, now time.Time) (Action, bool) {
	s := &p.w.Self
	a, st := p.follow.d.Walker.GoTo(p.w.Object(id).Position(now), walk.Slop, walk.Place, now)
	if st != walk.Walking {
		p.raiseWhy([]int32{id}, "no_route", now)
		p.raiseHold(id, now.Add(raiseWalkHold), now)
		p.cfg.Raises.Release(id, s.ObjectID)
		return Action{}, false
	}
	p.raiseWhy([]int32{id}, "walking", now)
	return a, true
}

// raiseHold leaves the corpse id alone until until (raisable), dropping the holds
// that have run out at now.
func (p *Party) raiseHold(id int32, until, now time.Time) {
	r := &p.follow.raise
	if r.held == nil {
		r.held = make(map[int32]time.Time)
	}
	maps.DeleteFunc(r.held, func(_ int32, t time.Time) bool { return !now.Before(t) })
	r.held[id] = until
}

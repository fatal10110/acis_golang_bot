package combat

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// unseenState is a cast the server refused for sight (system message 181,
// msgCantSeeTarget): id its target, from where the bot stood and at where id
// stood then; once chosen, stand is the stand point the next cast at id walks
// to first, with purpose. It is owned by the brain goroutine.
type unseenState struct {
	id       int32
	from, at Point
	chosen   bool
	stand    Point
	purpose  walk.Purpose
}

// SightRefused records the cast in flight refused 181 at now (the second half's
// castRefused calls it, SystemMessage 181): its target is
// out of the server's sight from where the bot stands (network/magic_skill.go
// CanCastSighted, ErrCantSeeTarget: the caster's sight of a target past a
// castRange > 0 skill), so the next cast at it is asked from elsewhere
// (sightWalk). A cast at the bot itself is never refused for sight. Off: no
// record.
func (c *Combat) SightRefused(now time.Time) {
	if c == nil {
		return
	}
	o := c.w.Object(c.castObject)
	if o == nil || c.castObject == c.w.Self.ObjectID {
		return
	}
	c.unseen = unseenState{id: c.castObject, from: c.w.Self.Position(now), at: o.Position(now)}
}

// sightWalk is the walk the next cast of skill at id takes after the server
// refused one at it for sight from where the bot still stands (SightRefused):
// to a stand point in the bot's own sight of id within the cast's range, or,
// where the bot's geodata sees id from where it stands though the server did
// not, to a melee stand point with the straight line to id open, so the bot
// approaches instead of asking the same cast from the same spot every
// castRefusedHold. It reports false when the bot may cast: no such refusal,
// the bot or id moved off since, the walk arrived or found no way, the bot is
// immobile, or without geodata (the refused skill's castRefusedHold alone
// paces the retry then). It walks as EngageWalk does: one segment at a time.
func (c *Combat) sightWalk(id, skill int32, now time.Time) (Action, bool) {
	u := &c.unseen
	if u.id == 0 || u.id != id {
		return Action{}, false
	}
	if c.walker == nil {
		*u = unseenState{}
		return Action{}, false
	}
	w := c.walker.Size()
	o := c.w.Object(id)
	if w.Nav() == nil || o == nil || c.immobile(now) {
		*u = unseenState{}
		return Action{}, false
	}
	from, to := c.w.Self.Position(now), o.Position(now)
	if horizontal2(to, u.at) > walk.SameDest*walk.SameDest ||
		!u.chosen && horizontal2(from, u.from) > walk.SameDest*walk.SameDest {
		// The sight the server refused is not the one the cast would be asked
		// with now.
		*u = unseenState{}
		return Action{}, false
	}
	if !u.chosen {
		r, ok := c.CastReach(skill)
		if !ok {
			*u = unseenState{}
			return Action{}, false
		}
		mode, rng := r.Stand()
		if w.SightOpen(from, to, defaultTargetHeight) {
			mode, rng = nav.StandLine, meleeStand
		}
		st, ok := w.StandPoint(from, to, rng, mode, defaultTargetHeight)
		if !ok {
			*u = unseenState{}
			return Action{}, false
		}
		u.stand, u.chosen, u.purpose = st, true, walk.Ranged
		if mode == nav.StandLine {
			u.purpose = walk.Melee
		}
	}
	a, st := w.GoTo(u.stand, walk.Slop, u.purpose, now)
	if st != walk.Walking {
		*u = unseenState{}
		return Action{}, false
	}
	return a, true
}

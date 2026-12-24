package combat

import (
	"time"
)

// SideCastOn is the party PvP's side cast of skill on creature t, fighting
// another (docs/new-brain/partypvp.md): t becomes the target of the side cast and
// the last one a side cast went to, then the bot casts it once t is selected
// (SideCasting), or selects t first. It is otherCast's tail for a target the
// caller picked. Pacing: the select and the cast are one frame each through the
// frame pacer, the cast waits for the skill's reuse and castTimeout. Off:
// nothing.
func (c *Combat) SideCastOn(t, skill int32, now time.Time) (Action, bool) {
	if c == nil {
		return Action{}, false
	}
	c.side, c.sided = sideCast{target: t, skill: skill}, t
	if c.w.Target == t {
		return c.SideCasting(t, now)
	}
	return selectAction(t, c.w.Self.Position(now)), true
}

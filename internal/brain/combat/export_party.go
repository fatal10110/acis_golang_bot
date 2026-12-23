package combat

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// What the party's raise reads and writes of combat (party-follow, #1162).

// SupportAllowed is supportAllowed for the features above: whether the bot may
// heal, buff or raise member id (o), a corpse included (the party's raise: the
// pvp feature's gate when it is on, else the persona's policy). Off: false.
func (c *Combat) SupportAllowed(id int32, o *botclient.Object, now time.Time) bool {
	return c != nil && o != nil && c.supportAllowed(id, o, now)
}

// HoldCast records the use of a resurrection scroll that casts a skill (a is an
// ActUseItem with the skill and the corpse set) as the cast in flight until its
// MagicSkillUse or castTimeout, so the read is not asked again meanwhile: what
// CastSent does for an ActCast, without counting an attempt on the corpse. Off:
// nothing.
func (c *Combat) HoldCast(a botclient.Action, now time.Time) {
	if c == nil {
		return
	}
	c.castAt, c.castSkill, c.castObject = now, a.Skill(), a.Object()
	c.w.HoldSkill(a.Skill(), now.Add(castTimeout))
}

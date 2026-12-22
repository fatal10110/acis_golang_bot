package combat

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Cast refusals: the system messages the server answers a player's cast with
// when it fails its cost or target checks, with no MagicSkillUse and no
// ActionFailed (network/magic_skill.go sendMagicCastFailureReason,
// sendTargetCastRejection). A datapack condition's own message is not listed:
// castTimeout bounds that wait.
const (
	msgNotEnoughHP   = 23
	msgNotEnoughMP   = 24
	msgInvalidTarget = 109
	msgCannotBeUsed  = 113
	msgCantSeeTarget = 181
)

// castRefusedHold is how long a refused skill is not asked again: MP or HP
// short, or the target out of sight, does not change within castTimeout, so
// the bot fights or rests meanwhile instead of re-asking every castTimeout.
const castRefusedHold = 10 * time.Second

// RefusesCast is the handler "castOutcome"'s question for a SystemMessage id:
// whether it refuses the cast in flight at now, so the derived event
// CastRefused is emitted for it. Off: no.
func (c *Combat) RefusesCast(id int32, now time.Time) bool {
	if c == nil || !c.CastPending(now) {
		return false
	}
	switch id {
	case msgNotEnoughHP, msgNotEnoughMP, msgInvalidTarget, msgCannotBeUsed, msgCantSeeTarget:
		return true
	}
	return false
}

// CastRefused is the handler "castRefused" of the derived event: it ends the
// cast in flight on the server's refusal message id at now and holds its skill
// for castRefusedHold; a target out of sight also sends the next cast at it to
// another stand (SightRefused).
func (c *Combat) CastRefused(id int32, now time.Time) {
	if c == nil || !c.CastPending(now) {
		return
	}
	if id == msgCantSeeTarget {
		c.SightRefused(now)
	}
	switch id {
	case msgCannotBeUsed:
		c.chargesRefused(c.castSkill)
		fallthrough
	case msgNotEnoughHP, msgNotEnoughMP, msgInvalidTarget, msgCantSeeTarget:
		c.castAt = time.Time{}
		c.w.HoldSkill(c.castSkill, now.Add(castRefusedHold))
	}
}

// chargesRefused corrects the bot's force charges when the server refused its
// cast of skill with msgCannotBeUsed, the message of a failed Charges
// condition (data/xml/skills, cond msgId 113), and a rotation step gates skill
// on charges. EtcStatusUpdate carries no object id, so another player's
// broadcast (its Charm of Courage) may have overwritten the bot's count; the
// refusal tells the right side: a ChargeToMax skill is refused at its
// maxCharges, a Charges skill under its Charges. So a wrong count costs one
// refused cast, not one per castRefusedHold until the charges change. The
// server's refusal of a cast short of its reagent is the same message; the bot
// never asks for one (castReady), so none reaches here.
func (c *Combat) chargesRefused(skill int32) {
	s := &c.w.Self
	for _, st := range c.kitOf().Rotation {
		switch {
		case st.Skill != skill:
		case st.ChargeToMax:
			if mx := c.travel.MaxChargesOf(skill, c.w.Skills[skill].Level); mx > 0 {
				s.Charges = int32(mx)
			}
			return
		case st.Charges > 0:
			s.Charges = min(s.Charges, int32(st.Charges-1))
			return
		}
	}
}

// ItemSent is the hook "usedAtSent" of the sent list, for an ActUseItem: when
// the bot last used each item template, which the potions' reuse reads
// (UsedAt). The frame is bounded by the frame bucket; the potions' own reuse
// (view.PotionReuse) keeps the critical row from asking again.
func (c *Combat) ItemSent(a botclient.Action, now time.Time) {
	if c != nil {
		c.usedAt[a.Item()] = now
	}
}

// UsedAt is when the bot last sent a UseItem of template, ok false for one
// never sent. Off: never.
func (c *Combat) UsedAt(template int32) (time.Time, bool) {
	if c == nil {
		return time.Time{}, false
	}
	at, ok := c.usedAt[template]
	return at, ok
}

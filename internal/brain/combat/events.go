package combat

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
)

// The handlers the arm's inline writes became (docs/new-brain.md section 4,
// item 6) and the send hooks of the sent list, each on the brain's
// goroutine. The kernel registers them under the names of its event lists
// (feature_combat.go); each is safe on a nil receiver, as a feature that is
// off.

// Engaged is the handler "engaged": the attack in flight ends on a refused
// click (ActionFailed), when the target changes (MyTargetSelected), when the
// bot loses its target (TargetUnselected) or its attack stops
// (AutoAttackStop), and when the target dies.
func (c *Combat) Engaged(ev botclient.Event) {
	if c == nil {
		return
	}
	self := c.w.Self.ObjectID
	switch e := ev.(type) {
	case botclient.ActionFailed:
		// A refused click leaves no attack in flight: the attack rule may click
		// the target again.
		c.engaged = 0
	case botclient.MyTargetSelected:
		if e.ObjectID != c.engaged {
			c.engaged = 0
		}
	case botclient.TargetUnselected:
		if e.ObjectID == self {
			c.engaged = 0
		}
	case botclient.AutoAttackStop:
		if e.ObjectID == self {
			c.engaged = 0
		}
	case botclient.Die:
		// A dead target ends the attack in flight: there is nothing to
		// disengage from.
		if e.ObjectID == c.engaged {
			c.engaged = 0
		}
	}
}

// Once is the handler "once": the Once record goes when the bot takes another
// target. Selecting self for a TargetSelf step or a side cast is not a target
// change: the record stays for the enemy.
func (c *Combat) Once(ev botclient.Event) {
	if c == nil {
		return
	}
	switch e := ev.(type) {
	case botclient.MyTargetSelected:
		if e.ObjectID != c.w.Self.ObjectID && e.ObjectID != c.once.target {
			c.once = onceRecord{}
		}
	case botclient.TargetUnselected:
		if e.ObjectID == c.w.Self.ObjectID {
			c.once = onceRecord{}
		}
	}
}

// ForgetOpened is the handler "opened": the server gives a dead NPC's object
// id to its respawn (data/manager/npcs_respawn.go), which is opened afresh.
func (c *Combat) ForgetOpened(id int32) {
	if c != nil && id == c.opened {
		c.opened = 0
	}
}

// ForgetOnce is the handler "forgetOnce": id died or left, so its Once record
// goes.
func (c *Combat) ForgetOnce(id int32) {
	if c != nil {
		c.forgetOnce(id)
	}
}

// ForgetSide is the handler "forgetSide": id died or left, so the side cast
// due on it goes.
func (c *Combat) ForgetSide(id int32) {
	if c != nil {
		c.forgetSide(id)
	}
}

// ForgetTries is the handler "tries": id left, so its attempts start over.
func (c *Combat) ForgetTries(id int32) {
	if c != nil {
		delete(c.tries, id)
	}
}

// SwingLanded is the handler "swingLanded": each hit of the bot's own swing
// landed on its target, which is reachable, so its attempts start over.
func (c *Combat) SwingLanded(e botclient.Attack, now time.Time) {
	if c == nil || e.AttackerID != c.w.Self.ObjectID {
		return
	}
	for _, h := range e.Hits {
		c.landed(h.TargetID, now)
	}
}

// EngagedOn is the target the bot already attacked and has not been dropped
// from, 0 for none. Off: none.
func (c *Combat) EngagedOn() int32 {
	if c == nil {
		return 0
	}
	return c.engaged
}

// OpenedOn is the last target an attack of the bot went out on, 0 for none.
// Off: none.
func (c *Combat) OpenedOn() int32 {
	if c == nil {
		return 0
	}
	return c.opened
}

// Own reports whether e is the bot's own cast, the one the derived event
// OwnCastAnswered is emitted for. Off: no.
func (c *Combat) Own(e botclient.MagicSkillUse) bool {
	return c != nil && e.CasterID == c.w.Self.ObjectID
}

// StandCaster is the handler "standCaster" of the own cast answered.
func (c *Combat) StandCaster(e botclient.MagicSkillUse) {
	if c != nil {
		c.standCaster(e)
	}
}

// OnceCast is the handler "onceCast" of the own cast answered.
func (c *Combat) OnceCast(e botclient.MagicSkillUse, now time.Time) {
	if c != nil {
		c.onceCast(e, now)
	}
}

// CastAnswered is the handler "castAt" of the own cast answered: the cast in
// flight has its MagicSkillUse.
func (c *Combat) CastAnswered() {
	if c != nil {
		c.castAt = time.Time{}
	}
}

// Seen is the handler "unseen" of the own cast answered: the server took a
// cast at its target, so it is in sight.
func (c *Combat) Seen(e botclient.MagicSkillUse) {
	if c != nil && e.TargetID == c.unseen.id {
		c.unseen = unseenState{}
	}
}

// CastLanded is the handler "castLanded" of the own cast answered: the cast
// lands on its target, which is reachable, once its hit time is over.
func (c *Combat) CastLanded(e botclient.MagicSkillUse, now time.Time) {
	if c != nil {
		c.landed(e.TargetID, now.Add(e.HitTime))
	}
}

// Settled is the handler "toggled" of ChangeWaitType: the server answered the
// sit/stand toggle of the bot, so another may go out.
func (c *Combat) Settled(e botclient.ChangeWaitType) {
	if c != nil && c.stand != nil && e.ObjectID == c.w.Self.ObjectID {
		c.stand.Settled()
	}
}

// AttackSent is the hook "attackSent" of the sent list, for an ActAttack: the
// target is engaged and opened, and the attempt counts.
func (c *Combat) AttackSent(a botclient.Action, now time.Time) {
	if c == nil {
		return
	}
	c.engaged, c.opened = a.Object(), a.Object()
	c.attempt(a.Object(), now)
}

// CastSent is the hook "castSent" of the sent list, for an ActCast: the cast
// in flight, its skill held for castTimeout (a refusal ends it sooner), a
// toggle's mark, the opener, and the attempt. A spoil or sweep cast's own
// mark is the spoil feature's, which reads LastCast.
func (c *Combat) CastSent(a botclient.Action, now time.Time) {
	if c == nil {
		return
	}
	c.castAt, c.castSkill, c.castObject = now, a.Skill(), a.Object()
	if a.Opens() {
		c.opened = a.Object()
	}
	if kit.IsToggle(c.kitOf(), a.Skill()) {
		c.toggled.Sent(a.Skill(), now)
	}
	c.attempt(a.Object(), now)
	c.w.HoldSkill(a.Skill(), now.Add(castTimeout))
}

// MoveSent is the hook "moveSent" of the sent list, for an ActMove or an
// ActSitStand: a move replaces the attack intention on the server, and
// sitting down drops it as well; the toggle waits for the server's answer.
func (c *Combat) MoveSent(a botclient.Action, now time.Time) {
	if c == nil {
		return
	}
	c.engaged = 0
	if a.Kind() == botclient.ActSitStand && c.stand != nil {
		c.stand.Sent(now)
	}
}

package combat

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// toggle is the sit/stand toggle, or nothing while an earlier toggle waits
// for the server's ChangeWaitType: a second toggle would undo the first.
func (c *Combat) toggle(now time.Time) Action { return c.stand.Action(now) }

// CastOn casts skill on id at now: stand up, wait out a cast in flight, walk
// off a stand the server refused a cast at id from for sight (sightWalk),
// select id, then cast. With selectFirst false (a Party buff, a self step of
// a SELF-target skill) the cast goes out whatever the bot has selected: the
// server casts a SELF skill on the caster. Pacing: the one cast in flight
// (castTimeout), the skill's reuse and the frame pacer. Off: nothing.
func (c *Combat) CastOn(id, skill int32, selectFirst bool, now time.Time) Action {
	if c == nil {
		return Action{}
	}
	s := &c.w.Self
	if s.Sitting {
		return c.toggle(now)
	}
	if s.Casting(now) || c.CastPending(now) {
		return Action{}
	}
	if a, ok := c.sightWalk(id, skill, now); ok {
		return a
	}
	if selectFirst && c.w.Target != id {
		return selectAction(id, s.Position(now))
	}
	return castAction(skill, id, false, false)
}

// castStep casts skill on enemy id at now, walking to a stand point first
// when the straight line to it is closed (EngageWalk); nothing once id ran out
// of attempts (exhausted). An attack (opens) uses up the target's opener when
// it goes out (CastSent).
func (c *Combat) castStep(id, skill int32, opens bool, now time.Time) Action {
	if c.exhausted(id, now) {
		return Action{}
	}
	if r, approach := c.CastReach(skill); approach {
		if a, walk := c.EngageWalk(id, r, now); walk {
			return a
		}
	}
	return castAction(skill, id, c.forced(id, now), opens)
}

// standCaster stands the bot exactly where its own MagicSkillUse casts from,
// for the cast it asked for when the server stopped it first: the player cast
// path stops the caster (cast/request.go stopForCast) before it broadcasts the
// cast with the caster's position then (network/magic_skill.go
// broadcastCastStart). A dead-reckoned walk's end may miss that spot by a
// step, since a cast approach's pawn walk ends on its first step in range with
// no packet, and the walker's next segment goes out from it (#270). A cast the
// bot did not ask for (a cubic's, a class change's) may come while the bot
// walks on, and so does one too short to stop it.
func (c *Combat) standCaster(e botclient.MagicSkillUse) {
	if c.castAt.IsZero() || e.SkillID != c.castSkill || e.HitTime < castStopsFrom {
		return
	}
	if m := c.w.MotionOf(e.CasterID); m != nil {
		*m = botclient.StopAt(e.CasterPos)
	}
}

// onceRecord is what Step.Once reads: the target the bot's last cast the
// server took went to, and the skills the server took a cast of on it. A new
// target of the bot's, the target's death (its object id goes to its respawn)
// or its leaving forgets them.
type onceRecord struct {
	target int32
	skills []int32
}

// onceCast records the bot's own MagicSkillUse e answering its cast in flight
// at now (CastPending: sent within castTimeout and not refused) on another
// creature than the bot. A cast the server refused, or answered only after
// castTimeout, is not recorded, so a Once step may go again.
func (c *Combat) onceCast(e botclient.MagicSkillUse, now time.Time) {
	if !c.CastPending(now) || e.SkillID != c.castSkill || e.TargetID != c.castObject || e.TargetID == c.w.Self.ObjectID {
		return
	}
	if c.once.target != e.TargetID {
		c.once = onceRecord{target: e.TargetID}
	}
	if !slices.Contains(c.once.skills, e.SkillID) {
		c.once.skills = append(c.once.skills, e.SkillID)
	}
}

// forgetOnce drops the Once record of id: the bot took another target, or id
// died or left.
func (c *Combat) forgetOnce(id int32) {
	if c.once.target == id {
		c.once = onceRecord{}
	}
}

// sideCast is a step's skill due on another attacker than the one the bot
// fights, once that attacker is selected.
type sideCast struct{ target, skill int32 }

// forgetSide drops the side cast due on id and forgets that the last one went
// to id, which died or left: the server gives a dead NPC's object id to its
// respawn (data/manager/npcs_respawn.go), a fresh attacker.
func (c *Combat) forgetSide(id int32) {
	if c.side.target == id {
		c.side = sideCast{}
	}
	if c.sided == id {
		c.sided = 0
	}
}

// stepState is the state the gates of steps read at now, fighting id.
func (c *Combat) stepState(id int32, steps []botclient.Step, now time.Time) kit.StepState {
	feed := kit.StepFeed{
		Attackers: len(c.Attackers(now)), DebuffFloor: c.p.DebuffFloor, Opened: c.opened, Engaged: c.engaged,
		OnceTarget: c.once.target, OnceSkills: c.once.skills,
		Spoilable:   c.hooks.Spoilable,
		MonsterOnly: func(skill int32) bool { return view.MonsterOnly(c.w, c.travel, skill) },
		Archetype:   c.hooks.Archetype, Peels: c.hooks.Peels,
		Worn: c.wornKind,
	}
	return kit.FillStepState(c.w, c.travel, feed, id, steps, now)
}

// wornKind is the datapack kind of the weapon the bot wields, FIST with none
// (the class's fists) and "" for one the travel map does not know, and
// whether it wears a shield.
func (c *Combat) wornKind() (kind string, shield bool) {
	var w botclient.Worn
	for _, it := range c.w.Inventory.Items {
		w.PutEquipped(it)
	}
	kind = "FIST"
	if it := w.Weapon(); it.ObjectID != 0 {
		kind = ""
		if c.travel != nil {
			if tmpl, ok := c.travel.WornTemplate(it.TemplateID); ok {
				kind = tmpl.Kind
			}
		}
	}
	return kind, w.Shield().ObjectID != 0
}

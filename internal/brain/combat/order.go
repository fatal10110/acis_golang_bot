package combat

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The attack order per monster (#1605, behind Persona.AttackOrder): against a
// monster the model says one of the row's own attack steps kills faster when
// it goes first, the attack pass tries that step before the row's other ones.
// Openers, the self and sustain steps and every step with a gate the model
// does not play keep their places, every gate still holds (tryStep), and a
// player is fought as ever. The choice is made once a target, from the
// monster's template at full HP, the bot's reported stats, the charges it
// holds and the shots it has charged (a spell takes a spiritshot, which a
// soulshot is not). The template is the finisher's plus its
// level: without its CON, MEN and vulnerabilities a bleed lands in the model
// no less often than on the monster, which favors the row's order.

// orderMargin is how much less time the model's fight has to take for a step
// to go first, the rotation scorer's margin.
const orderMargin = 0.10

// attackOrder is the order chosen against target from the rotation that
// starts at from and has n steps: rot, the row's own or buf.
type attackOrder struct {
	target   int32
	from     *botclient.Step
	n        int
	rot, buf []botclient.Step
}

// orderAgainst is rot in the order the attack pass tries it against id: rot
// itself with the switch off, with the persona's own AttackSkills (they are
// not the row's steps, and are built anew each decision), on a player, on a class without an ordered row
// (botclient.OrderedRow), without the model's data and wherever no step
// first is worth orderMargin. It computes once a target and rotation, and
// then allocates nothing.
func (c *Combat) orderAgainst(id int32, rot []botclient.Step) []botclient.Step {
	if !c.p.AttackOrder || c.p.AttackSkills != nil || len(rot) == 0 {
		return rot
	}
	o := c.w.Objects[id]
	if o == nil || o.Kind == botclient.KindPlayer {
		return rot
	}
	a := &c.order
	if a.target != id || a.from != &rot[0] || a.n != len(rot) {
		a.target, a.from, a.n = id, &rot[0], len(rot)
		a.rot = c.leadFirst(o.NPCID, rot)
	}
	return a.rot
}

// leadFirst is rot with the step the model leads with against NPC template
// npcID before the other steps that may lead (charmodel.Lead), in the
// order's buffer; rot itself when there is none.
func (c *Combat) leadFirst(npcID int32, rot []botclient.Step) []botclient.Step {
	mob, ok := c.travel.MonsterOf(npcID)
	if !ok || !botclient.OrderedRow(c.w.Self.ClassID) {
		return rot
	}
	f := charmodel.Fighter{Profile: c.reported.Of(c.w, c.travel), Level: int(c.w.Self.Level)}
	if c.shotCharged(datapack.EtcSoulshot) {
		f.Shot = charmodel.Soulshot
	}
	worn, shield := c.wornKind()
	moves, at := botclient.OrderMoves(rot, worn, shield, c.spiritshotCharged(), func(skill int32) (datapack.Skill, bool) {
		return view.SkillData(c.w, c.travel, skill)
	})
	target := charmodel.Fighter{Profile: mob, Level: c.travel.LevelOf(npcID)}
	budget := f.Profile.MaxMP * float64(100-c.thresholds().MPReserve) / 100
	i := charmodel.Lead(f, target, moves, int(c.w.Self.Charges), orderMargin, budget)
	if i < 0 {
		return rot
	}
	first := slices.IndexFunc(moves, func(m charmodel.Move) bool { return m.Leads })
	c.order.buf = append(c.order.buf[:0], rot...)
	charmodel.LeadWith(c.order.buf, at[first], at[i])
	return c.order.buf
}

// forgetOrder drops the order chosen against id, which died or left: the
// server gives a dead NPC's object id to its respawn.
func (c *Combat) forgetOrder(id int32) {
	if c.order.target == id {
		c.order.target = 0
	}
}

package combat

import (
	"cmp"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The finisher (#979): a caster does not spend its strongest nuke, or open
// with a debuff, on a monster one cheap nuke kills. Before the rotation order,
// the attack pass tries the attack steps whose modeled magic damage
// (charmodel.SkillDamage: the bot's reported M.Atk, the template's M.Def, the
// charged spiritshot) is at least the persona's FinisherMargin times the
// monster's HP left, the cheapest by MP first. Only magic steps count: the
// server's magic damage has no random factor (a crit only adds damage), so
// the margin covers what the model leaves out: the elemental multiplier and
// drift between the template and the live stats. A resist (half damage, or 1)
// is beyond any margin. (The travel map's monster index, TravelMap.MonsterOf,
// stays in botclient with the rest of the map.)

// finisherCast is the cast of the cheapest ready attack step of rot on
// monster id (TargetEnemy, or TargetLeaderTarget on the leader's target) whose
// modeled magic damage kills it with the persona's FinisherMargin, tried
// through tryStep with gate state st so every gate still holds. ok is false
// with no such step, no margin, under the MP reserve, on a player, a monster
// whose HP the bot has not seen, or without the bot's M.Atk, the template or
// the skills' datapack data.
func (c *Combat) finisherCast(id int32, rot []botclient.Step, st kit.StepState, underReserve bool, now time.Time) (Action, bool) {
	margin := c.p.FinisherMargin
	o := c.w.Objects[id]
	if margin <= 0 || underReserve || st.Player || o == nil || o.Kind == botclient.KindPlayer || o.MaxHP <= 0 {
		return Action{}, false
	}
	mob, ok := c.travel.MonsterOf(o.NPCID)
	if !ok || mob.MaxHP <= 0 || c.w.Self.MAtk <= 0 {
		return Action{}, false
	}
	bot := charmodel.Fighter{Profile: c.reported.Of(c.w, c.travel)}
	if c.spiritshotCharged() {
		// A spiritshot doubles M.Atk; a blessed one's x4 is not told apart, so
		// the plain one's bound is the safe one.
		bot.Shot = charmodel.Soulshot
	}
	target := charmodel.Fighter{Profile: mob}
	left := float64(max(o.HP, 0)) / float64(o.MaxHP) * mob.MaxHP
	type kill struct {
		step botclient.Step
		mp   int
	}
	var kills []kill
	for _, s := range rot {
		if s.Rank() != rankAttack || s.Target != botclient.TargetEnemy && s.Target != botclient.TargetLeaderTarget {
			continue
		}
		sk, ok := view.SkillData(c.w, c.travel, s.Skill)
		if !ok || !sk.Magic {
			continue
		}
		if d := charmodel.SkillDamage(bot, sk, target); d > 0 && d >= margin*left {
			kills = append(kills, kill{step: s, mp: sk.MPConsume + sk.MPInitialConsume})
		}
	}
	slices.SortStableFunc(kills, func(x, y kill) int { return cmp.Compare(x.mp, y.mp) })
	for _, k := range kills {
		if a, ok := c.tryStep(id, k.step, st, underReserve, now); ok {
			return a, true
		}
	}
	return Action{}, false
}

// spiritshotCharged reports whether a spiritshot is expected charged: the
// server reported auto-use on for a spiritshot or blessed spiritshot
// (ExAutoSoulShot) and the bot carries a stack of it.
func (c *Combat) spiritshotCharged() bool {
	return c.shotCharged(datapack.EtcSpiritshot, datapack.EtcBlessedSpiritshot)
}

// shotCharged reports whether a shot of one of kinds is expected charged:
// auto use reported on for one the bot carries a stack of.
func (c *Combat) shotCharged(kinds ...datapack.EtcKind) bool {
	inv := &c.w.Inventory
	table := botclient.BuiltinShots
	if c.travel != nil && len(c.travel.Shots()) > 0 {
		table = c.travel.Shots()
	}
	for id, on := range inv.AutoShots {
		if !on || !slices.Contains(kinds, table[id].Kind()) {
			continue
		}
		if it, ok := inv.ByTemplate(id); ok && it.Count > 0 {
			return true
		}
	}
	return false
}

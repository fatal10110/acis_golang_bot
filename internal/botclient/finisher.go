package botclient

import (
	"cmp"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The finisher (#979): a caster does not spend its strongest nuke, or open
// with a debuff, on a monster one cheap nuke kills. Before the rotation
// order, the attack pass tries the attack steps whose modeled magic damage
// (charmodel.SkillDamage: the bot's reported M.Atk, the template's M.Def,
// the charged spiritshot) is at least the persona's FinisherMargin times
// the monster's HP left, the cheapest by MP first. Only magic steps count:
// the server's magic damage has no random factor (a crit only adds damage),
// so the margin covers what the model leaves out: the elemental multiplier
// and drift between the template and the live stats. A resist (half damage,
// or 1) is beyond any margin.

// indexMonsters are the final stats of every NPC template
// (charmodel.Monster).
func indexMonsters(npcs map[int32]datapack.NPC) map[int32]charmodel.Profile {
	out := make(map[int32]charmodel.Profile, len(npcs))
	for id, n := range npcs {
		out[id] = charmodel.Monster(n)
	}
	return out
}

// monsterOf is NPC template npcID's final stats; ok is false for one the
// map lacks or without a map.
func (m *TravelMap) monsterOf(npcID int32) (charmodel.Profile, bool) {
	if m == nil {
		return charmodel.Profile{}, false
	}
	p, ok := m.monsters[npcID]
	return p, ok
}

// finisherCast is the cast of the cheapest ready attack step of rot on
// monster id (TargetEnemy, or TargetLeaderTarget on the leader's target)
// whose modeled magic damage kills it with the persona's FinisherMargin,
// tried through tryStep with gate state st so every gate still holds. ok is
// false with no such step, no margin, under the MP reserve, on a player, a
// monster whose HP the bot has not seen, or without the bot's M.Atk, the
// template or the skills' datapack data.
func (b *Brain) finisherCast(id int32, rot []Step, st stepState, underReserve bool, now time.Time) (Action, bool) {
	margin := b.persona.FinisherMargin
	o := b.world.Objects[id]
	if margin <= 0 || underReserve || st.player || o == nil || o.Kind == KindPlayer || o.MaxHP <= 0 {
		return Action{}, false
	}
	mob, ok := b.cfg.Travel.monsterOf(o.NPCID)
	if !ok || mob.MaxHP <= 0 || b.world.Self.MAtk <= 0 {
		return Action{}, false
	}
	bot := charmodel.Fighter{Profile: b.reported()}
	if b.spiritshotCharged() {
		// A spiritshot doubles M.Atk; a blessed one's x4 is not told apart,
		// so the plain one's bound is the safe one.
		bot.Shot = charmodel.Soulshot
	}
	target := charmodel.Fighter{Profile: mob}
	left := float64(max(o.HP, 0)) / float64(o.MaxHP) * mob.MaxHP
	type kill struct {
		step Step
		mp   int
	}
	var kills []kill
	for _, s := range rot {
		if s.rank() != rankAttack || s.Target != TargetEnemy && s.Target != TargetLeaderTarget {
			continue
		}
		sk, ok := b.skillData(s.Skill)
		if !ok || !sk.Magic {
			continue
		}
		if d := charmodel.SkillDamage(bot, sk, target); d > 0 && d >= margin*left {
			kills = append(kills, kill{step: s, mp: sk.MPConsume + sk.MPInitialConsume})
		}
	}
	slices.SortStableFunc(kills, func(x, y kill) int { return cmp.Compare(x.mp, y.mp) })
	for _, k := range kills {
		if a, ok := b.tryStep(id, k.step, st, underReserve, now); ok {
			return a, true
		}
	}
	return Action{}, false
}

package botclient

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The spot margins of the rows (docs/strategy.md, "Numbers and summary",
// column 10): how many times as long as a kill a row must last against a
// spot's likely pack (ClassKit.SpotMargin).
const (
	marginTank        = 1.5
	marginNormal      = 2.0
	marginGlassCannon = 3.0
	// marginSoloHealer is a support healer's margin in no party on a spot
	// that is not undead (fitMargin, owner decision on #996): one step past
	// glass cannon.
	marginSoloHealer = 4.0
)

// presetSupport is the support preset's name (BotConfig.Preset, cmd/bots
// presets, botparty.PresetSupport): the healer trait of a config that fills
// none (seatsHealer).
const presetSupport = "support"

// damageSkillTypes are the skill types whose power is damage to the target:
// the rotation steps the spot fit may kill with (spotAttack).
var damageSkillTypes = []string{"PDAM", "BLOW", "MDAM", "DRAIN", "DEATHLINK"}

// sustainStep reports whether st is gated on the bot's own HP
// (SelfHPBelow): a drain it casts only when hurt, not what it kills with,
// so the attack every model times (killAttack) passes over it: the
// sorcerer kills with Prominence, not Vampiric Touch (12 s reuse, under
// 60 % HP), PR with Stunning Shot, not Drain Health (#676, #712).
func sustainStep(st Step) bool {
	return st.SelfHPBelow > 0
}

// killAttack is skill sk of rotation step st as the attack the bot kills
// with (charmodel.Attack), each cast costing its mpInitialConsume and
// mpConsume as the server charges them (cast/controller.go CanCast): the
// one rule the solo spot fit (spotAttack), the party fit (memberModel) and
// the gear model (gearRole) take the first such step of a rotation by. Not
// ok for a sustain step (sustainStep), an undead-only one (Step.Undead: it
// kills no other monster, so the models price the next step on every
// spot), or a skill that deals its target no damage (damageSkillTypes,
// power above 0). A physical skill carries its critical rate, a blow its
// landing rate too (charmodel.Attack): STR and DEX roll them.
func killAttack(st Step, sk datapack.Skill) (charmodel.Attack, bool) {
	if sustainStep(st) || st.Undead || sk.Power <= 0 || !slices.Contains(damageSkillTypes, sk.Type) {
		return charmodel.Attack{}, false
	}
	a := charmodel.Attack{Magic: slices.Contains(magicSkillTypes, sk.Type), Power: sk.Power, MPCost: float64(sk.MPInitialConsume + sk.MPConsume)}.Timed(sk)
	if !a.Magic {
		a.Blow, a.CritRate = sk.Type == "BLOW", float64(sk.BaseCritRate)
		if a.Blow {
			a.LandRate = float64(sk.BaseLandRate)
		}
	}
	return a, true
}

// packFits reports whether s fits the bot's stats by the model
// (docs/strategy.md, Design section 11): it lasts against the spot's likely
// pack at least its margin times as long as it takes to kill one of the
// spot's monsters (packFight). With no margin (a row without one, or
// SpotPolicy.Margin below 0) or nothing to judge
// by (packFight not ok) only the level and a death's teaching bound a spot.
// A leader fits it with the bot members present at now (partyCrew,
// docs/parties/model.md), by its own row's margin; a summoner by its
// servitor's while it has one out or can summon one (spotMargin).
func (b *Brain) packFits(s *datapack.Spot, now time.Time) bool {
	margin, kill, die, ok := b.packOdds(s, now)
	return !ok || die >= margin*kill
}

// packOdds are packFits's terms: the bot's margin at s (fitMargin) and its
// packFight with the crew present at now; not ok with no margin or nothing
// to judge by.
//
// A pick asks a spot's odds again and again: the running pick's memo
// (fightMemo) keeps them for it.
func (b *Brain) packOdds(s *datapack.Spot, now time.Time) (margin, kill, die float64, ok bool) {
	m := b.spot.memo(now)
	if m != nil {
		if o, hit := m.odds[s]; hit {
			return o.margin, o.kill, o.die, o.ok
		}
		m.computed++
	}
	margin, kill, die, ok = b.fightOdds(s, now)
	if m != nil {
		if m.odds == nil {
			m.odds = make(map[*datapack.Spot]spotOdds)
		}
		m.odds[s] = spotOdds{margin: margin, kill: kill, die: die, ok: ok}
	}
	return margin, kill, die, ok
}

// fightOdds is packOdds without the memo.
func (b *Brain) fightOdds(s *datapack.Spot, now time.Time) (margin, kill, die float64, ok bool) {
	bd := b.build()
	margin = b.fitMargin(&bd, s)
	if margin <= 0 {
		return 0, 0, 0, false
	}
	c := b.partyCrew(now)
	kill, die, ok = b.packFight(s, &bd, margin, &c)
	return margin, kill, die, ok
}

// fitMargin is the margin the bot fits spot s by (packOdds): its row's
// (spotMargin), widened to marginSoloHealer for a support healer in no
// party (soloSupportHealer) on a spot that is not undead (undeadSpot). The
// healer no party seats farms solo only where its kit clears the spot by
// the wider margin, or on the undead spots its row's margin fits (owner
// decisions on #977 and #996); with none of its level it falls back to the
// lower spots that do (claimLower, lowerFits). A persona's
// SpotPolicy.Margin replaces the widening as it replaces the row's, and a
// row without a margin leaves the model off.
func (b *Brain) fitMargin(bd *Build, s *datapack.Spot) float64 {
	m := b.spotMargin(bd)
	if m <= 0 || b.persona.Spots.Margin != 0 || !b.soloSupportHealer() || b.cfg.Travel.UndeadSpot(s) {
		return m
	}
	return max(m, marginSoloHealer)
}

// soloSupportHealer reports whether the bot is a healer the party
// organizer seats (botparty Candidate.healer) in no party: its preset seats
// as a healer (seatsHealer), on a healer row whose heal it knows (rowHeals: a human,
// elven or dark mystic from 7, the Cleric, Elven Oracle and Shillien Oracle
// lines, an Orc Shaman or Warcryer from 20).
func (b *Brain) soloSupportHealer() bool {
	return b.seatsHealer() && !b.world.Party.In() && rowHeals(b.world.Self.ClassID, b.world.Skills)
}

// seatsHealer is the preset's healer trait (BrainConfig.SeatsHealer), else,
// with none filled, whether the preset is the support one.
func (b *Brain) seatsHealer() bool {
	if t := b.cfg.SeatsHealer; t != nil {
		return *t
	}
	return b.cfg.preset == presetSupport
}

// packFight is how long, in seconds, the bot takes to kill one of s's
// monsters and how long it lasts against its likely pack, both averaged over
// the monsters by their spawn totals (charmodel.PackFight, which has the
// arithmetic). It gathers the inputs: the bot's own stats as its UserInfo
// reports them, its own buffs beyond those left out; the skill it kills with
// (spotAttack); s's likely pack (Spot.Mobs), fought one monster after
// another, so the potions and heals spread over its spotPack fights; margin;
// the bot's servitor, out or one it can summon (servitorModel), which gets no
// credit for the hate it holds (docs/servitors.md section 3, "Pack threat");
// a leader's crew c; and the healing potions it carries (potionsHeal). Not
// ok when the bot's stats are not in yet, s has no monster with HP and
// P.Def, or the bot casts on its target what it has no travel map to price
// (spotAttack). A P.Atk of 0 is a stat all the same, not one not in yet: a
// heavy death penalty takes a level 1 mystic's to 0 (#773), and its melee
// then kills nothing.
func (b *Brain) packFight(s *datapack.Spot, bd *Build, margin float64, c *crew) (kill, die float64, ok bool) {
	f, ok := b.spotFight(s, bd, margin, c)
	return f.Kill, f.Die, ok
}

// spotFight is the whole fight packFight judges, what one kill costs the bot
// with it.
func (b *Brain) spotFight(s *datapack.Spot, bd *Build, margin float64, c *crew) (charmodel.Fight, bool) {
	return charmodel.PackFight(b.spotInput(s, bd, margin, c))
}

// spotInput is what packFight judges s from.
func (b *Brain) spotInput(s *datapack.Spot, bd *Build, margin float64, c *crew) charmodel.FightInput {
	attack, _, priced := b.spotAttack(bd)
	in := charmodel.FightInput{
		Self: b.reported(), Step: attack, Unpriced: !priced,
		Targets: s.Mobs, Threats: s.Mobs, Minions: s.Minions, Neighbors: s.Neighbors, OwnShare: s.OwnShare(),
		Margin: margin, Fights: spotPack(s),
		Attackers: c.attackers(), Healers: c.healers(),
	}
	if sv, ok := b.servitorModel(); ok {
		in.Servitor = &sv
	}
	in.PotionHP, in.PotionRate = b.potionsHeal()
	return in
}

// spotAttack is the first step of bd's rotation the bot knows and casts
// on its target that it kills with (killAttack: not a sustain step); not
// ok without one. Its weapon gate is left out: the fit takes the faster of
// it and the melee. priced is false when the bot knows a step of its
// rotation it casts on its target, a sustain step aside, but has no travel
// map to read the skill from: its melee is no measure of a caster's kills,
// so the fit falls back to the level (a brain given spots without a travel
// map, as TestLiveFarmMage's). A bot that knows only sustain steps melees
// until hurt, so its melee is priced.
func (b *Brain) spotAttack(bd *Build) (a charmodel.Attack, ok, priced bool) {
	m := b.cfg.Travel
	for _, st := range bd.Kit.Rotation {
		k, known := b.world.Skills[st.Skill]
		if st.Target != TargetEnemy || sustainStep(st) || !known || k.Disabled {
			continue
		}
		if m == nil {
			return charmodel.Attack{}, false, false
		}
		if sk, found := m.skills[datapack.SkillRef{ID: st.Skill, Level: k.Level}]; found {
			if a, ok := killAttack(st, sk); ok {
				return a, true, true
			}
		}
	}
	return charmodel.Attack{}, false, true
}

// PotionHeal is what one healing potion restores: its HealOverTime's val
// a tick, Count ticks Time seconds apart.
type PotionHeal struct {
	// total is the HP the potion restores in all, rate the HP a second it
	// restores while it lasts: a potion drunk while the last one ticks
	// replaces it (one stack type), so the bot heals no faster.
	total, rate float64
}

// indexPotionHeals indexes what each healing potion of a datapack restores
// (the potions indexPotions lists).
func indexPotionHeals(etc map[int32]datapack.EtcItem, skills map[datapack.SkillRef]datapack.Skill) map[int32]PotionHeal {
	out := make(map[int32]PotionHeal)
	for id, it := range etc {
		if it.Kind != datapack.EtcPotion || len(it.Skills) == 0 {
			continue
		}
		for _, e := range skills[it.Skills[0]].Effects {
			if e.Name == "HealOverTime" && e.StackType == HpRecover && e.Time > 0 {
				out[id] = PotionHeal{total: e.Value * float64(e.Count), rate: e.Value / float64(e.Time)}
				break
			}
		}
	}
	return out
}

// potionsHeal is what the healing potions the bot carries (Persona.Potions)
// restore: their HP in all, and the HP a second the best of them restores;
// zero without a travel map.
func (b *Brain) potionsHeal() (total, rate float64) {
	m := b.cfg.Travel
	if m == nil {
		return 0, 0
	}
	for _, id := range b.persona.Potions {
		h, ok := m.heals[id]
		if n := b.carried(id); ok && n > 0 {
			total += float64(n) * h.total
			rate = max(rate, h.rate)
		}
	}
	return total, rate
}

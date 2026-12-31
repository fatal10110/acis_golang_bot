package spots

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The spot margins of the rows (docs/strategy.md, "Numbers and summary",
// column 10): how many times as long as a kill a row must last against a
// spot's likely pack (ClassKit.SpotMargin).
const (
	// marginSoloHealer is a support healer's margin in no party on a spot that
	// is not undead (FitMargin, owner decision on #996): one step past glass
	// cannon.
	marginSoloHealer = 4.0
)

// presetSupport is the support preset's name (BotConfig.Preset, cmd/bots
// presets, botparty.PresetSupport): the healer trait of a config that fills
// none (seatsHealer).
const presetSupport = "support"

// damageSkillTypes are the skill types whose power is damage to the target:
// the rotation steps the spot fit may kill with (spotAttack).
var damageSkillTypes = []string{"PDAM", "BLOW", "MDAM", "DRAIN", "DEATHLINK"}

// magicSkillTypes are the damage skill types that cast as magic.
var magicSkillTypes = []string{"MDAM", "DRAIN", "DEATHLINK"}

// sustainStep reports whether st is gated on the bot's own HP (SelfHPBelow): a
// drain it casts only when hurt, not what it kills with, so the attack every
// model times (killAttack) passes over it: the sorcerer kills with Prominence,
// not Vampiric Touch (12 s reuse, under 60 % HP), PR with Stunning Shot, not
// Drain Health (#676, #712).
func sustainStep(st botclient.Step) bool {
	return st.SelfHPBelow > 0
}

// killAttack is skill sk of rotation step st as the attack the bot kills with
// (charmodel.Attack), each cast costing its mpInitialConsume and mpConsume as
// the server charges them (cast/controller.go CanCast): the one rule the solo
// spot fit (spotAttack), the party fit and the gear model take the first such
// step of a rotation by. Not ok for a sustain step (sustainStep), an
// undead-only one (Step.Undead: it kills no other monster, so the models price
// the next step on every spot), or a skill that deals its target no damage
// (damageSkillTypes, power above 0). A physical skill carries its critical
// rate, a blow its landing rate too (charmodel.Attack): STR and DEX roll them.
func killAttack(st botclient.Step, sk datapack.Skill) (charmodel.Attack, bool) {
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

// PackFits reports whether sp fits the bot's stats by the model
// (docs/strategy.md, Design section 11): it lasts against the spot's likely
// pack at least its margin times as long as it takes to kill one of the spot's
// monsters (PackFight). With no margin (a row without one, or
// SpotPolicy.Margin below 0) or nothing to judge by (PackFight not ok) only the
// level and a death's teaching bound a spot. A leader fits it with the bot
// members present at now (Hooks.Crew, docs/parties/model.md), by its own row's
// margin; a summoner by its servitor's while it has one out or can summon one
// (SpotMargin). A brain with no spot registry fits nothing wrongly: true,
// nothing to judge by.
func (s *Spots) PackFits(sp *datapack.Spot, now time.Time) bool {
	if !s.active() {
		return true
	}
	return s.packFits(sp, now)
}

func (s *Spots) packFits(sp *datapack.Spot, now time.Time) bool {
	margin, kill, die, ok := s.packOdds(sp, now)
	return !ok || die >= margin*kill
}

// PackOdds are PackFits's terms: the bot's margin at sp (FitMargin) and its
// PackFight with the crew present at now; not ok with no margin or nothing to
// judge by, and for a brain with no spot registry.
func (s *Spots) PackOdds(sp *datapack.Spot, now time.Time) (margin, kill, die float64, ok bool) {
	if !s.active() {
		return 0, 0, 0, false
	}
	return s.packOdds(sp, now)
}

// packOdds is PackOdds. A pick asks a spot's odds again and again: the running
// pick's memo (fightMemo) keeps them for it.
func (s *Spots) packOdds(sp *datapack.Spot, now time.Time) (margin, kill, die float64, ok bool) {
	m := s.memo(now)
	if m != nil {
		if o, hit := m.odds[sp]; hit {
			return o.margin, o.kill, o.die, o.ok
		}
		m.computed++
	}
	margin, kill, die, ok = s.fightOdds(sp, now)
	if m != nil {
		if m.odds == nil {
			m.odds = make(map[*datapack.Spot]spotOdds)
		}
		m.odds[sp] = spotOdds{margin: margin, kill: kill, die: die, ok: ok}
	}
	return margin, kill, die, ok
}

// fightOdds is packOdds without the memo.
func (s *Spots) fightOdds(sp *datapack.Spot, now time.Time) (margin, kill, die float64, ok bool) {
	bd := s.built()
	margin = s.fitMargin(&bd, sp)
	if margin <= 0 {
		return 0, 0, 0, false
	}
	kill, die, ok = s.packFight(sp, &bd, margin, s.crew(now))
	return margin, kill, die, ok
}

// demandReading is the pack reading a solo bot's lower demand spot is claimed by (DemandFits,
// #1659): the neighbors added as attackers beside the spot's own pack (charmodel.ReadAdded),
// their privates among them. The mean reads one attacker at a time, and where several makers'
// monsters turn on a bot together it passes spots that kill it (the golem mines at
// schuttgart14_2214, docs/unfamiliar-spot-deaths.md). claimLower ranks the spots it fails after
// the ones it passes, and no spot of the bot's level is read by it: ReadAdded refuses 86-88 %
// of the spots a bot passes on its own monsters at level 40 to 75. ReadSum would refuse
// 98-99 % of them.
const demandReading = charmodel.ReadAdded

// demandKills is how many of its monsters a solo bot kills, at least, in the time the
// pack's mean reading gives it to live, on a lower spot it takes for a want (#1572).
// The fit's margin of 1.5 to 3 is too thin there: the stays under 5 kills are 5 to 7 % of
// the demand stays of two nights and hold 3 in 10 of their deaths, the bot mostly
// having another demand spot to take (docs/unfamiliar-spot-deaths.md, "The thin demand
// claim").
const demandKills = 5.0

// demandLasts reports whether the pack's mean reading at sp leaves the bot demandKills
// kills; true with no margin or nothing to judge by. A claim asks it (DemandFits), a held
// spot does not (DemandReadFits), so a buff running out moves no bot.
func (s *Spots) demandLasts(sp *datapack.Spot, now time.Time) bool {
	return s.lastsKills(sp, demandKills, now)
}

// lastsKills reports whether the pack's mean reading at sp leaves the bot kills kills; true
// with no margin or nothing to judge by.
func (s *Spots) lastsKills(sp *datapack.Spot, kills float64, now time.Time) bool {
	_, kill, die, ok := s.packOdds(sp, now)
	return !ok || die >= kills*kill
}

// readOdds is PackOdds's terms read as demandReading, for a lower demand spot: the
// spot's neighbors and their privates hit the bot, and a spot with no aggressive monster
// of its own is judged by the monsters the bot kills there (sp.Monsters). The running
// pick's memo keeps them in a map of their own (fightMemo.read): the mean's odds of the
// same spot are not these.
func (s *Spots) readOdds(sp *datapack.Spot, now time.Time) (margin, kill, die float64, ok bool) {
	m := s.memo(now)
	if m != nil {
		if o, hit := m.read[sp]; hit {
			return o.margin, o.kill, o.die, o.ok
		}
		m.computed++
	}
	bd := s.built()
	if margin = s.fitMargin(&bd, sp); margin > 0 {
		in := s.spotInput(sp, &bd, margin, s.crew(now))
		in.Reading, in.NeighborPrivates = demandReading, sp.NeighborPrivates
		if len(sp.Mobs) == 0 {
			in.Targets = sp.Monsters
		}
		f, fok := charmodel.PackFight(in)
		kill, die, ok = f.Kill, f.Die, fok
	}
	if m != nil {
		if m.read == nil {
			m.read = make(map[*datapack.Spot]spotOdds)
		}
		m.read[sp] = spotOdds{margin: margin, kill: kill, die: die, ok: ok}
	}
	return margin, kill, die, ok
}

// readFits is packFits by readOdds.
func (s *Spots) readFits(sp *datapack.Spot, now time.Time) bool {
	margin, kill, die, ok := s.readOdds(sp, now)
	return !ok || die >= margin*kill
}

// FitMargin is the margin the bot fits spot sp by (PackOdds): its row's
// (SpotMargin), widened to marginSoloHealer for a support healer in no party
// (soloSupportHealer) on a spot that is not undead. The healer no party seats
// farms solo only where its kit clears the spot by the wider margin, or on the
// undead spots its row's margin fits (owner decisions on #977 and #996); with
// none of its level it falls back to the lower spots that do (claimLower,
// lowerFits). A persona's SpotPolicy.Margin replaces the widening as it
// replaces the row's, and a row without a margin leaves the model off: 0.
func (s *Spots) FitMargin(bd *Build, sp *datapack.Spot) float64 {
	if !s.active() {
		return 0
	}
	return s.fitMargin(bd, sp)
}

func (s *Spots) fitMargin(bd *Build, sp *datapack.Spot) float64 {
	m := s.spotMargin(bd)
	if m <= 0 || s.p.Spots.Margin != 0 || !s.soloSupportHealer() || s.travel().UndeadSpot(sp) {
		return m
	}
	return max(m, marginSoloHealer)
}

// SpotMargin is the spot margin the bot's row fits spots by now: its
// ServitorSpotMargin while it has a servitor out or can summon one (the
// servitor model, the same condition as the kill credit), else its SpotMargin.
// Only the summoner rows set a ServitorSpotMargin (docs/servitors.md section
// 5), so every other row's margin is as before; a brain with no servitor
// (Hooks.Servitor nil) has its row's.
func (s *Spots) SpotMargin(bd *Build) float64 {
	if bd == nil {
		return 0
	}
	if s == nil {
		return bd.Kit.SpotMargin
	}
	return s.spotMargin(bd)
}

func (s *Spots) spotMargin(bd *Build) float64 {
	if m := bd.Kit.ServitorSpotMargin; m > 0 {
		if _, ok := s.servitor(); ok {
			return m
		}
	}
	return bd.Kit.SpotMargin
}

// servitor is the servitor model, none without the hook.
func (s *Spots) servitor() (charmodel.Profile, bool) {
	if s.hooks.Servitor == nil {
		return charmodel.Profile{}, false
	}
	return s.hooks.Servitor()
}

// soloSupportHealer reports whether the bot is a healer the party organizer
// seats (botparty Candidate.healer) in no party: its preset seats as a healer
// (seatsHealer), on a healer row whose heal it knows (rowHeals: a human, elven
// or dark mystic from 7, the Cleric, Elven Oracle and Shillien Oracle lines, an
// Orc Shaman or Warcryer from 20).
func (s *Spots) soloSupportHealer() bool {
	return s.seatsHealer() && !s.w.Party.In() && view.RowHeals(s.w.Self.ClassID, s.w.Skills)
}

// seatsHealer is the preset's healer trait (BrainConfig.SeatsHealer), else,
// with none filled, whether the preset is the support one.
func (s *Spots) seatsHealer() bool {
	if t := s.cfg.SeatsHealer; t != nil {
		return *t
	}
	return s.cfg.Preset() == presetSupport
}

// PackFight is how long, in seconds, the bot takes to kill one of sp's
// monsters and how long it lasts against its likely pack, both averaged over
// the monsters by their spawn totals (charmodel.PackFight, which has the
// arithmetic). It gathers the inputs (SpotInput). Not ok when the bot's stats
// are not in yet, sp has no monster with HP and P.Def, or the bot casts on its
// target what it has no travel map to price (spotAttack). A P.Atk of 0 is a
// stat all the same, not one not in yet: a heavy death penalty takes a level 1
// mystic's to 0 (#773), and its melee then kills nothing.
func (s *Spots) PackFight(sp *datapack.Spot, bd *Build, margin float64, c Crew) (kill, die float64, ok bool) {
	if !s.active() {
		return 0, 0, false
	}
	return s.packFight(sp, bd, margin, c)
}

func (s *Spots) packFight(sp *datapack.Spot, bd *Build, margin float64, c Crew) (kill, die float64, ok bool) {
	f, ok := charmodel.PackFight(s.spotInput(sp, bd, margin, c))
	return f.Kill, f.Die, ok
}

// SpotInput is what PackFight judges sp from: the bot's own stats as its
// UserInfo reports them, its own buffs beyond those left out; the skill it
// kills with (spotAttack); sp's likely pack (Spot.Mobs), fought one monster
// after another, so the potions and heals spread over its spotPack fights;
// margin; the bot's servitor, out or one it can summon, which gets no credit
// for the hate it holds (docs/servitors.md section 3, "Pack threat"); a
// leader's crew c; and the healing potions it carries (potionsHeal). The zero
// FightInput for a brain with no spot registry.
func (s *Spots) SpotInput(sp *datapack.Spot, bd *Build, margin float64, c Crew) charmodel.FightInput {
	if !s.active() {
		return charmodel.FightInput{}
	}
	return s.spotInput(sp, bd, margin, c)
}

func (s *Spots) spotInput(sp *datapack.Spot, bd *Build, margin float64, c Crew) charmodel.FightInput {
	attack, _, priced := s.spotAttack(bd)
	in := charmodel.FightInput{
		Step: attack, Unpriced: !priced,
		Targets: sp.Mobs, Threats: sp.Mobs, Minions: sp.Minions, Neighbors: sp.Neighbors, OwnShare: sp.OwnShare(),
		Margin: margin, Fights: spotPack(sp),
		Attackers: c.Attackers, Healers: c.Healers,
	}
	if s.hooks.Profile != nil {
		in.Self = s.hooks.Profile()
	}
	if sv, ok := s.servitor(); ok {
		in.Servitor = &sv
	}
	in.PotionHP, in.PotionRate = s.potionsHeal()
	return in
}

// spotAttack is the first step of bd's rotation the bot knows and casts on its
// target that it kills with (killAttack: not a sustain step); not ok without
// one. Its weapon gate is left out: the fit takes the faster of it and the
// melee. priced is false when the bot knows a step of its rotation it casts on
// its target, a sustain step aside, but has no travel map to read the skill
// from: its melee is no measure of a caster's kills, so the fit falls back to
// the level (a brain given spots without a travel map, as TestLiveFarmMage's).
// A bot that knows only sustain steps melees until hurt, so its melee is
// priced.
func (s *Spots) spotAttack(bd *Build) (a charmodel.Attack, ok, priced bool) {
	m := s.travel()
	for _, st := range bd.Kit.Rotation {
		k, known := s.w.Skills[st.Skill]
		if st.Target != botclient.TargetEnemy || sustainStep(st) || !known || k.Disabled {
			continue
		}
		if m == nil {
			return charmodel.Attack{}, false, false
		}
		if sk, found := m.Skills()[datapack.SkillRef{ID: st.Skill, Level: k.Level}]; found {
			if a, ok := killAttack(st, sk); ok {
				return a, true, true
			}
		}
	}
	return charmodel.Attack{}, false, true
}

// potionsHeal is what the healing potions the bot carries (Persona.Potions)
// restore: their HP in all, and the HP a second the best of them restores; zero
// without a travel map.
func (s *Spots) potionsHeal() (total, rate float64) {
	m := s.travel()
	if m == nil {
		return 0, 0
	}
	for _, id := range s.p.Potions {
		h, ok := m.Heals()[id]
		if n := view.Carried(s.w, id); ok && n > 0 {
			total += float64(n) * h.Total()
			rate = max(rate, h.Rate())
		}
	}
	return total, rate
}

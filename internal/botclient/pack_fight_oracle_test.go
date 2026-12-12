package botclient

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The oracle of FE1a (#1099): packFight's body as it was before
// charmodel.PackFight, with the crew's and the potions' arithmetic it called.
// FE1c (#1101) deletes it.

func oraclePackFight(b *Brain, s *datapack.Spot, bd *Build, margin float64, c *crew) (kill, die float64, ok bool) {
	self := b.reported()
	if self.PDef <= 0 || self.PAtkSpd <= 0 || self.MaxHP <= 0 {
		return 0, 0, false
	}
	attack, skill, priced := b.spotAttack(bd)
	if !priced {
		return 0, 0, false
	}
	sv, withServitor := b.servitorModel()
	var n, k, dps float64
	for i := range s.Mobs {
		m := &s.Mobs[i]
		if m.Count <= 0 || m.Combat.HP <= 0 || m.Combat.PDef <= 0 {
			continue
		}
		mob := charmodel.Monster(datapack.NPC{Level: m.Level, Combat: m.Combat})
		t := charmodel.TimeToKill(self, charmodel.Attack{}, mob)
		if skill {
			t = min(t, charmodel.TimeToKill(self, attack, mob))
		}
		if withServitor {
			t = charmodel.TimeWithServitor(t, sv, mob)
		}
		t = oracleCrewKill(c, t, mob)
		cnt := float64(m.Count)
		n, k = n+cnt, k+cnt*t.Seconds()
		dps += cnt * self.MaxHP / max(charmodel.TimeToDie(self, mob).Seconds(), 1e-3)
	}
	if n == 0 {
		return 0, 0, false
	}
	k, dps = k/n, dps/n
	fights := max(1, spotPack(s))
	hp := self.MaxHP + oraclePotionsHeal(b, margin*k, fights) + oracleHealed(c, margin*k, fights)
	return k, hp / dps, true
}

func oraclePotionsHeal(b *Brain, d, fights float64) float64 {
	m := b.cfg.Travel
	if m == nil {
		return 0
	}
	var total, rate float64
	for _, id := range b.persona.Potions {
		h, ok := m.heals[id]
		if n := b.carried(id); ok && n > 0 {
			total += float64(n) * h.total
			rate = max(rate, h.rate)
		}
	}
	return min(total/fights, rate*d)
}

func oracleCrewKill(c *crew, t time.Duration, mob charmodel.Profile) time.Duration {
	if len(c.damage) == 0 {
		return t
	}
	ts := []time.Duration{t}
	for _, mm := range c.damage {
		mt := charmodel.TimeToKill(mm.p, charmodel.Attack{}, mob)
		if mm.skill {
			mt = min(mt, charmodel.TimeToKill(mm.p, mm.attack, mob))
		}
		ts = append(ts, mt)
	}
	return charmodel.TimeTogether(ts...)
}

func oracleHealed(c *crew, d, fights float64) float64 {
	var hp float64
	for _, h := range c.heals {
		var best float64
		for _, heal := range h.m.heals {
			period := charmodel.HealPeriod(h.m.p, heal).Seconds()
			casts := math.Floor(h.mp/heal.MPCost) / fights
			if period > 0 {
				casts = min(casts, d/period)
			}
			best = max(best, casts*charmodel.HealAmount(h.m.p, heal))
		}
		hp += best
	}
	return hp
}

// oracleSpots are the spots of the matrix: the pack spots of #294, denser
// and passive ones for the fights potions spread over, one of harmless
// monsters and ones with no monster to judge by.
func oracleSpots() []datapack.Spot {
	with := func(s datapack.Spot, f func(*datapack.Spot)) datapack.Spot { f(&s); return s }
	unjudged := []datapack.Mob{
		{Level: 10, Count: 0, Combat: werewolfHunter},
		{Level: 10, Count: 3, Combat: datapack.Combat{PDef: 40, PAtk: 10}},
		{Level: 10, Count: 3, Combat: datapack.Combat{HP: 100, PAtk: 10}},
	}
	harmless := werewolfHunter
	harmless.PAtk = 0
	return []datapack.Spot{
		tiWolves, tiOrcs01, tiToads27, tiToads28, tiToadsLow,
		with(tiWolves, func(s *datapack.Spot) { s.Area = 1e5 }),
		with(tiWolves, func(s *datapack.Spot) { s.Aggressive = 0 }),
		with(tiWolves, func(s *datapack.Spot) { s.Mobs = append(append([]datapack.Mob{}, s.Mobs...), unjudged...) }),
		with(tiWolves, func(s *datapack.Spot) { s.Mobs = []datapack.Mob{{Level: 10, Count: 4, Combat: harmless}} }),
		with(tiWolves, func(s *datapack.Spot) { s.Mobs = unjudged }),
		with(tiWolves, func(s *datapack.Spot) { s.Mobs = nil }),
	}
}

// oracleCrews are the crews of the matrix, their members modelled from a
// travel map: a healer with and without MP, a melee and a casting Damage
// member, an Orc Shaman, and all of them.
func oracleCrews(t *testing.T) []crew {
	t.Helper()
	b := newSquireBrain(t, squire14, 0)
	sorcerer := modelClass(classSorcerer, -1, 0, 22, 27, 21, 41, 20, 39, 3, 54, 500)
	sorcerer.Skills = []datapack.SkillGrant{{ID: skillProminence, Level: 1, MinLevel: 40}}
	b.cfg.Travel.classes = map[int32]datapack.Class{0: humanFighterTmpl, 10: humanMysticTmpl, 50: orcShamanTmpl, classSorcerer: sorcerer}
	b.cfg.Travel.skills = fitSkillRefs()
	b.cfg.Travel.skills[datapack.SkillRef{ID: skillHeal, Level: 4}] = healLevel4
	b.cfg.Travel.skills[datapack.SkillRef{ID: skillChantLife, Level: 1}] = chantLife1
	member := func(class, level int32) memberModel {
		mm, ok := b.memberModel(memberKey{class, level})
		if !ok {
			t.Fatalf("no member model of class %d", class)
		}
		return mm
	}
	healer, fighter, caster, shaman := member(10, 14), member(0, 14), member(classSorcerer, 40), member(50, 20)
	if len(healer.heals) == 0 || len(shaman.heals) == 0 || !caster.skill || fighter.skill {
		t.Fatalf("members are not the matrix's: healer %+v, shaman %+v, caster %+v, fighter %+v", healer, shaman, caster, fighter)
	}
	return []crew{
		{},
		{heals: []crewHeal{{m: healer, mp: 300}}},
		{heals: []crewHeal{{m: healer, mp: 0}}},
		{damage: []memberModel{fighter}},
		{damage: []memberModel{caster}},
		{heals: []crewHeal{{m: shaman, mp: 400}}},
		{damage: []memberModel{fighter, caster, fighter}, heals: []crewHeal{{m: healer, mp: 300}, {m: shaman, mp: 137}, {m: healer, mp: 61}}},
	}
}

// fitSkillRefs is fitSustainSkills keyed by reference, at level 1.
func fitSkillRefs() map[datapack.SkillRef]datapack.Skill {
	out := make(map[datapack.SkillRef]datapack.Skill, len(fitSustainSkills))
	for id, sk := range fitSustainSkills {
		out[datapack.SkillRef{ID: id, Level: 1}] = sk
	}
	return out
}

// TestPackFightOracle checks that packFight on charmodel.PackFight changes
// no number: it and its old body give equal results, bit for bit, over every
// combination of spot, profile, kill step, margin, crew, servitor and
// potions, the three "cannot judge" cases included.
func TestPackFightOracle(t *testing.T) {
	const otherPotion = 1061
	selves := []squire{squire14, hurt14, squire6, weak6, mystic1, {}}
	kits := []struct {
		name  string
		class int32
		known int32 // 0: no skill known
		matk  int32
		noMap bool
	}{
		{name: "melee"},
		{name: "a physical skill", class: classPhantomRanger, known: skillStunningShot},
		{name: "a weak nuke", class: classSorcerer, known: skillProminence, matk: 6},
		{name: "a strong nuke", class: classSorcerer, known: skillProminence, matk: 300},
		{name: "no travel map", noMap: true},
		{name: "unpriced", class: classSorcerer, known: skillProminence, noMap: true},
	}
	servitors := []struct {
		name string
		set  func(b *Brain)
	}{
		{"no servitor", func(*Brain) {}},
		{"Kai out", func(b *Brain) { kaiOut(b) }},
		{"Kai summonable", func(b *Brain) { b.summonReady = summonKai1 }},
		{"Kai out, dealing no damage", func(b *Brain) { kaiOut(b).PAtk = 0; b.cfg.Travel.servitors[kaiCat.ID] = noAttack(kaiCat) }},
	}
	potions := []int32{0, 3, 500}
	margins := []float64{0, 1, marginNormal, 3.5}
	spots, crews := oracleSpots(), oracleCrews(t)

	seen := map[string]int{}
	for _, self := range selves {
		for _, kit := range kits {
			for _, sv := range servitors {
				for _, n := range potions {
					p := DefaultPersona()
					p.Potions = []int32{lesserHealingPotion, otherPotion}
					b, _ := newTestBrain(t, p)
					setSquire(b, self, n)
					b.cfg.Travel.heals[otherPotion] = potionHeal{total: 336.7, rate: 24.3}
					b.world.Apply(ItemList{Items: []Item{
						{ObjectID: 0x30000011, TemplateID: lesserHealingPotion, Count: n},
						{ObjectID: 0x30000012, TemplateID: otherPotion, Count: n / 3},
					}}, t0)
					b.cfg.Travel.servitors = map[int32]datapack.NPC{kaiCat.ID: kaiCat}
					b.cfg.Travel.skills = fitSkillRefs()
					b.cfg.Travel.skills[summonKai1] = datapack.Skill{Type: "SUMMON", NPCID: kaiCat.ID}
					b.world.Self.MAtk, b.world.Self.CastSpd = kit.matk, 333
					if kit.known != 0 {
						b.world.Self.ClassID = kit.class
						b.world.Skills = map[int32]KnownSkill{kit.known: {ID: kit.known, Level: 1}}
					}
					sv.set(b)
					if kit.noMap {
						b.cfg.Travel = nil
					}
					bd := b.build()
					_, skill, priced := b.spotAttack(&bd)
					_, servitor := b.servitorModel()
					drinks := oraclePotionsHeal(b, 10, 1) > 0
					statsIn := b.reported().PDef > 0
					for i := range spots {
						for _, margin := range margins {
							for j := range crews {
								s, c := &spots[i], &crews[j]
								kill0, die0, ok0 := oraclePackFight(b, s, &bd, margin, c)
								kill, die, ok := b.packFight(s, &bd, margin, c)
								if kill != kill0 || die != die0 || ok != ok0 {
									t.Fatalf("self %+v, kit %q, %q, %d potions, spot %d, margin %v, crew %d: packFight = %v, %v, %v; oracle %v, %v, %v",
										self, kit.name, sv.name, n, i, margin, j, kill, die, ok, kill0, die0, ok0)
								}
								switch {
								case !ok && !statsIn:
									seen["no profile to price"]++
								case !ok && !priced:
									seen["no attack to price"]++
								case !ok:
									seen["no monster to judge by"]++
								default:
									seen["judged"]++
									for name, in := range map[string]bool{
										"with a skill": skill, "with a servitor": servitor, "with potions": drinks,
										"with damage members": len(c.damage) > 0, "with healers": len(c.heals) > 0,
									} {
										if in {
											seen[name]++
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}
	for _, name := range []string{
		"judged", "no profile to price", "no attack to price", "no monster to judge by",
		"with a skill", "with a servitor", "with potions", "with damage members", "with healers",
	} {
		if seen[name] == 0 {
			t.Errorf("the matrix has no case %s: %v", name, seen)
		}
	}
}

package botclient

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// oracleMemberDie is memberDie as it was before it moved onto
// charmodel.PackFight, its body unchanged: the oracle TestMemberDieOracle
// holds the new one to. FE1c (#1101) deletes this file.
func oracleMemberDie(p *charmodel.Profile, s *datapack.Spot) (float64, bool) {
	if p.MaxHP <= 0 {
		return 0, false
	}
	var n, dps float64
	for i := range s.Mobs {
		m := &s.Mobs[i]
		if m.Count <= 0 || m.Combat.HP <= 0 || m.Combat.PDef <= 0 {
			continue
		}
		mob := charmodel.Monster(datapack.NPC{Level: m.Level, Combat: m.Combat})
		cnt := float64(m.Count)
		n += cnt
		dps += cnt * p.MaxHP / max(charmodel.TimeToDie(*p, mob).Seconds(), 1e-3)
	}
	if n == 0 {
		return 0, false
	}
	return p.MaxHP / (dps / n), true
}

// memberDieClasses are the member classes of the matrix, one a role, each
// with an HP table: a human mystic healer, a human fighter, a sorcerer and an
// Orc Shaman; and the fighter of #1013, whose table ends at level 5.
func memberDieClasses() (classes map[int32]datapack.Class, short datapack.Class) {
	withHP := func(c datapack.Class, base, step float64) datapack.Class {
		c.HPTable = nil
		for lvl := range 80 {
			c.HPTable = append(c.HPTable, base+step*float64(lvl))
		}
		return c
	}
	sorcerer := modelClass(classSorcerer, -1, 0, 22, 27, 21, 41, 20, 39, 3, 54, 500)
	sorcerer.Skills = []datapack.SkillGrant{{ID: skillProminence, Level: 1, MinLevel: 40}}
	short = humanFighterTmpl
	short.HPTable = []float64{80, 91.83, 103.79, 115.88, 128.1}
	return map[int32]datapack.Class{
		0:             withHP(humanFighterTmpl, 80, 11.9),
		10:            withHP(humanMysticTmpl, 101, 15.5),
		50:            withHP(orcShamanTmpl, 95, 17.3),
		classSorcerer: withHP(sorcerer, 101, 15.5),
	}, short
}

// memberDieSpots are the spots of the matrix: those of the pack fight's, and
// the toads and brutes of #1013.
func memberDieSpots() []datapack.Spot {
	brute := datapack.Combat{HP: 1500, PAtk: 60, PDef: 90, AtkSpd: 247.42, Crit: 4, STR: 40, CON: 43, DEX: 30}
	return append(oracleSpots(), packSpot("toads", 1000, giantToad), packSpot("brutes", 2000, brute))
}

// TestMemberDieOracle checks that memberDie on charmodel.PackFight changes no
// number: it and its old body give equal results, bit for bit, over every
// member model of the matrix (role and level) and spot, the two "cannot
// judge" cases included. A member model carries no potions, so
// TestLowestDieOracle has the potions.
func TestMemberDieOracle(t *testing.T) {
	classes, short := memberDieClasses()
	shortClasses := map[int32]datapack.Class{0: short}
	// Level 81 is past every HP table, as level 6 is past the short one.
	levels := []int32{1, 5, 6, 14, 20, 40, 61, 80, 81}
	spots := memberDieSpots()

	seen := map[string]int{}
	for _, set := range []map[int32]datapack.Class{classes, shortClasses} {
		b := newSquireBrain(t, squire14, 0)
		b.cfg.Travel.classes = set
		b.cfg.Travel.skills = fitSkillRefs()
		b.cfg.Travel.skills[datapack.SkillRef{ID: skillHeal, Level: 4}] = healLevel4
		b.cfg.Travel.skills[datapack.SkillRef{ID: skillChantLife, Level: 1}] = chantLife1
		for class := range set {
			for _, level := range levels {
				mm, known := b.memberModel(memberKey{class, level})
				if !known {
					t.Fatalf("no member model of class %d", class)
				}
				// The new gate also refuses a profile with no P.Def or attack
				// speed; no member model is one.
				if mm.p.PDef <= 0 || mm.p.PAtkSpd <= 0 {
					t.Fatalf("class %d level %d: P.Def %v, attack speed %v", class, level, mm.p.PDef, mm.p.PAtkSpd)
				}
				for i := range spots {
					die0, ok0 := oracleMemberDie(&mm.p, &spots[i])
					die, ok := memberDie(&mm.p, &spots[i])
					if die != die0 || ok != ok0 {
						t.Fatalf("class %d level %d, spot %d: memberDie = %v, %v; oracle %v, %v",
							class, level, i, die, ok, die0, ok0)
					}
					switch {
					case ok:
						seen["judged"]++
						if len(mm.heals) > 0 {
							seen["judged, a healer"]++
						}
						if mm.skill {
							seen["judged, with an attack skill"]++
						}
					case mm.p.MaxHP <= 0:
						seen["no HP"]++
					default:
						seen["no monster to judge by"]++
					}
				}
			}
		}
	}
	for _, name := range []string{
		"judged", "judged, a healer", "judged, with an attack skill", "no HP", "no monster to judge by",
	} {
		if seen[name] == 0 {
			t.Errorf("the matrix has no case %s: %v", name, seen)
		}
	}
}

// TestLowestDieOracle checks the one caller of memberDie: whatever healing
// potions the leader carries, lowestDie is the oracle's shortest time over
// the bot members of level lo, bit for bit, none of them the leader's to
// heal with.
func TestLowestDieOracle(t *testing.T) {
	classes, _ := memberDieClasses()
	spots := memberDieSpots()
	member := func(id, class, level int32) PartyMember {
		m := mate(id, level)
		m.ClassID = class
		return m
	}
	judged := 0
	for _, n := range []int32{0, 3, 500} {
		for _, level := range []int32{5, 14, 40} {
			b := newLeadSpotBrain(t, 45, []PartyMember{
				member(abelID, 0, level), member(bethID, 10, level), member(coleID, 50, level),
			}, spots...)
			setSquire(b, knight30, n)
			b.cfg.Travel.classes = classes
			for i := range spots {
				var want float64
				wantOK := false
				for _, class := range []int32{0, 10, 50} {
					mm, known := b.memberModel(memberKey{class, level})
					if !known {
						t.Fatalf("no member model of class %d", class)
					}
					if d, ok := oracleMemberDie(&mm.p, &spots[i]); ok && (!wantOK || d < want) {
						want, wantOK = d, true
					}
				}
				die, ok := b.lowestDie(&spots[i], int(level))
				if die != want || ok != wantOK {
					t.Fatalf("level %d, %d potions, spot %d: lowestDie = %v, %v; oracle %v, %v",
						level, n, i, die, ok, want, wantOK)
				}
				if ok {
					judged++
				}
			}
		}
	}
	if judged == 0 {
		t.Error("the matrix judges no spot")
	}
}

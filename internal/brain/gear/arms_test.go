package gear

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The skills of the arms model's test: a physical skill the fighter kills with, and a
// buff that changes a stat UserInfo does not carry (its reuse).
const (
	armsStrike = int32(92290)
	armsHurry  = int32(92291)
)

// TestArmsValuer holds the model weapons and shields are valued by (armsValuer, #1687) to
// what does not come and go on the bot: with nothing reported and no effect on it, their
// scores are the gear model's; a buff's stats, reported or not, leave them as they are,
// now and a grade ahead, with a PvP side or without, while the armor's score moves.
func TestArmsValuer(t *testing.T) {
	for _, weight := range []float64{0, 0.5} {
		dp := datapackOf()
		dp.Skills[datapack.SkillRef{ID: armsStrike, Level: 1}] = datapack.Skill{Type: "PDAM", OperateType: "ACTIVE", Power: 200, HitTime: time.Second, ReuseDelay: 10 * time.Second, MPConsume: 40}
		dp.Skills[datapack.SkillRef{ID: armsHurry, Level: 1}] = datapack.Skill{OperateType: "ACTIVE", Effects: []datapack.Effect{{Funcs: []datapack.StatFunc{{Op: "mul", Stat: "pReuse", Value: 0.5}}}}}
		for id, c := range dp.Classes {
			c.HPTable, c.MPTable = make([]float64, 80), make([]float64, 80)
			for i := range c.HPTable {
				c.HPTable[i], c.MPTable[i] = 2000, 500
			}
			dp.Classes[id] = c
		}
		r := newRigDP(t, dp, fighter, botclient.GearClass{Armor: "LIGHT", Weapons: []string{"SWORD"}, Shield: true}, wear(301, swordA))
		r.kit.Rotation = []botclient.Step{{Skill: armsStrike}}
		r.know(armsStrike, 1)
		r.p.PvP.GearWeight = weight
		r.g.d.Pvp = pvp.New(pvp.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
		// scores are a D-grade sword's and a shield's, now and a grade ahead, and the
		// armor's.
		scores := func() (arms [4]float64, armor float64) {
			w := r.g.Worn()
			m := r.cfg.Travel
			score := func(id int32) float64 {
				gi := m.Gear()[id]
				return r.g.pieceScore(&w, &gi, Item{})
			}
			// The gear model's own model a grade ahead, as the armor plan makes it first.
			r.g.valuer().gradeAhead()
			arms[0], arms[1] = score(shotSwordD), score(shieldA)
			r.g.ahead = true
			arms[2], arms[3] = score(shotSwordD), score(shieldA)
			r.g.ahead = false
			return arms, score(lightTop)
		}
		quiet, armor := scores()
		if v := r.g.valuer(); quiet[1] != modelScore(r, v, shieldA) || quiet[0] != modelScore(r, v, shotSwordD) {
			t.Errorf("weight %v: with nothing reported the arms score %v, not as the gear model does", weight, quiet)
		}
		if quiet[2] == quiet[0] {
			t.Errorf("weight %v: the sword above the grade scores %v now and a grade ahead alike", weight, quiet[0])
		}

		r.w.Self.PDef, r.w.Self.MaxHP, r.w.Self.MaxMP, r.w.Self.PAtk, r.w.Self.PAtkSpd = 900, 9000, 90, 700, 600
		r.w.Buffs, r.w.BuffLevels = map[int32]time.Time{armsHurry: t0.Add(time.Hour)}, map[int32]int32{armsHurry: 1}
		r.w.Apply(botclient.Die{ObjectID: 999}, t0)
		buffed, buffedArmor := scores()
		if buffed != quiet {
			t.Errorf("weight %v: the buffed arms score %v, quiet %v: want the same", weight, buffed, quiet)
		}
		if buffedArmor == armor {
			t.Errorf("weight %v: the armor scores %v buffed and quiet: the test's buff changes nothing", weight, armor)
		}
	}
}

// modelScore is the score model v gives template id worn over an empty slot.
func modelScore(r *rig, v *gearModel, id int32) float64 {
	m := r.cfg.Travel
	gi := m.Gear()[id]
	base := r.g.Worn()
	tmpl := gi.Tmpl()
	s := botclient.SlotOf(gi.Part())
	base[s] = botclient.Item{}
	with := base
	with[s] = botclient.Item{TemplateID: id, BodySlot: gi.Part()}
	c := r.g.class()
	return v.gain(m, v.dressed(&with, false, r.g.shotIn(v, &with, false)), v.dressed(&base, false, r.g.shotIn(v, &base, false))) + statTieBreak*c.EffectiveWeights().Score(&tmpl, 0)
}

// TestArmsValuerFollowsThePvPSide makes the arms model again when the gear model's PvP
// side is made: a weight turned on weighs the weapons too.
func TestArmsValuerFollowsThePvPSide(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, swordA))
	r.g.d.Pvp = pvp.New(pvp.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
	if v := r.g.armsValuer(); v.pvp != nil {
		t.Fatal("a PvP side with weight 0")
	}
	r.p.PvP.GearWeight = 0.5
	r.w.Apply(botclient.Die{ObjectID: 999}, t0)
	if v := r.g.armsValuer(); v.pvp == nil {
		t.Error("the arms model kept no PvP side after the weight went on")
	}
}

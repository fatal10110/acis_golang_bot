package gear

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// TestValuerLasts holds the model to its inputs: an event that changes none of them keeps
// the model and the values it holds; a new class, a level, a skill or what the bot wears
// makes another.
func TestValuerLasts(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, lightTop), wear(302, lightBottom))
	v := r.g.valuer()
	if v == nil {
		t.Fatal("no model for a class the travel map has")
	}
	r.w.Apply(botclient.Die{ObjectID: 999}, t0)
	if r.g.valuer() != v {
		t.Error("an event that changes no input made another model")
	}
	tests := []struct {
		name   string
		change func()
	}{
		{"level", func() { r.w.Self.Level++ }},
		{"class", func() { r.w.Self.ClassID = mystic }},
		{"skill", func() {
			r.w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{{ID: botclient.ExpertiseSkill, Level: 1}}}, t0)
		}},
		{"worn", func() { r.bag(wear(301, strongTop), wear(302, lightBottom)) }},
	}
	for _, tt := range tests {
		before := r.g.valuer()
		tt.change()
		if r.g.valuer() == before {
			t.Errorf("a change of %s kept the model", tt.name)
		}
	}
}

// TestValuerOff holds the model's off answers: no travel map, no class template, no
// reference monster: none, and every score is the StatWeights score.
func TestValuerOff(t *testing.T) {
	for name, mod := range map[string]func(r *rig){
		"no travel map": func(r *rig) { r.cfg.Travel = nil },
		"no class":      func(r *rig) { r.w.Self.ClassID = 99 },
	} {
		r := newRig(t, fighter, fighterClass, wear(301, lightTop))
		mod(r)
		if r.g.valuer() != nil {
			t.Errorf("%s: a model", name)
		}
		if r.g.statFactor() != 1 {
			t.Errorf("%s: stat factor %v, want 1", name, r.g.statFactor())
		}
	}
}

// TestGradeAhead holds the model a grade ahead: Expertise one more, its values its own,
// and the same one while the PvP side is the same.
func TestGradeAhead(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, lightTop), wear(302, lightBottom))
	now := r.g.valuer()
	ahead := now.gradeAhead()
	if ahead == now || ahead.build.Expertise != now.build.Expertise+1 {
		t.Errorf("grade ahead: same model %v, Expertise %d, want %d", ahead == now, ahead.build.Expertise, now.build.Expertise+1)
	}
	if now.gradeAhead() != ahead {
		t.Error("the model a grade ahead is made again")
	}
	if ahead.norm != now.norm || ahead.calib != now.calib {
		t.Error("the norm or calibration of the model ahead differ")
	}
	r.g.ahead = true
	if r.g.valuer() != ahead {
		t.Error("valuer while planning ahead is not the model ahead")
	}
	if r.g.grade() != 1 {
		t.Errorf("grade while planning ahead = %d, want 1", r.g.grade())
	}
	r.g.ahead = false
}

// TestPieceScoreOrdersByTheModel holds the score to the model's value gain: a piece with
// more P. Def scores higher worn over the same arrangement.
func TestPieceScoreOrdersByTheModel(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, lightTop), wear(302, lightBottom))
	w := r.g.Worn()
	strong, weak := r.cfg.Travel.Gear()[strongTop], r.cfg.Travel.Gear()[weakTop]
	if s, k := r.g.pieceScore(&w, &strong, Item{}), r.g.pieceScore(&w, &weak, Item{}); s <= k {
		t.Errorf("score of the strong top %v, of the weak top %v: want the strong higher", s, k)
	}
}

// TestPvPSide holds the PvP side of the model to GearPolicy's counterpart in the persona:
// none while PvPPolicy.GearWeight is 0 or the pvp package is off; with both, it is made
// from the mix and blends its value into every comparison.
func TestPvPSide(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, lightTop), wear(302, lightBottom))
	if r.g.valuer().pvp != nil {
		t.Error("a PvP side with weight 0")
	}
	r.p.PvP.GearWeight = 0.5
	r.w.Apply(botclient.Die{ObjectID: 999}, t0)
	if r.g.valuer().pvp != nil {
		t.Error("a PvP side with the pvp package off")
	}
	r.g.d.Pvp = pvp.New(pvp.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
	r.w.Apply(botclient.Die{ObjectID: 999}, t0)
	v := r.g.valuer()
	if v.pvp == nil || v.pvp.weight != 0.5 || len(v.pvp.mix) == 0 {
		t.Fatalf("PvP side = %+v, want one of weight 0.5 over the mix", v.pvp)
	}
	again := r.g.valuer()
	if again != v || again.pvp != v.pvp {
		t.Error("the PvP side was made again with the mix unchanged")
	}
	m := r.cfg.Travel
	w := r.g.Worn()
	strong := m.Gear()[strongTop]
	with := wearing(&w, carry(311, strongTop), &strong)
	dv := v.value(m, v.dressed(&with, true, charmodel.NoShot)) - v.value(m, v.dressed(&w, true, charmodel.NoShot))
	dp := v.pvpValue(m, v.dressed(&with, true, charmodel.NoShot)) - v.pvpValue(m, v.dressed(&w, true, charmodel.NoShot))
	want := charmodel.Blend(v.norm, dv, v.pvp.norm, dp, v.pvp.weight)
	if got := v.delta(m, v.dressed(&with, true, charmodel.NoShot), v.dressed(&w, true, charmodel.NoShot)); got != want {
		t.Errorf("delta = %v, want the blend %v", got, want)
	}
	r.p.PvP.GearWeight = 0
	r.w.Apply(botclient.Die{ObjectID: 999}, t0)
	if r.g.valuer().pvp != nil {
		t.Error("a PvP side after the weight went to 0")
	}
}

// TestClassTier holds the profession tier the PvP side's rows follow: 0 for a base class,
// the depth of the parent chain, 0 for an id the table does not hold.
func TestClassTier(t *testing.T) {
	for id, want := range map[int32]int{0: 0, 1: 1, 2: 2, 88: 3, 9999: 0} {
		if got := classTier(id); got != want {
			t.Errorf("classTier(%d) = %d, want %d", id, got, want)
		}
	}
}

// TestRoleOfAFighter holds the role the model values a damage build for: a damage role,
// no tank, and a support build with no heal it knows is a tank.
func TestRoleOfAFighter(t *testing.T) {
	r := newRig(t, fighter, fighterClass)
	role, tank := r.g.role()
	if role.Kind != charmodel.Damage || tank {
		t.Errorf("fighter role = %v, tank %v", role.Kind, tank)
	}
	r.p.Role = botclient.RoleSupport
	if role, tank = r.g.role(); role.Kind != charmodel.Damage || !tank {
		t.Errorf("support with no heal: role %v, tank %v, want the damage role of a tank", role.Kind, tank)
	}
}

// TestNoWearHoldsAPiece holds the keep hook's say: a piece the persona's hook holds back
// from wearing is no upgrade, and is no pool piece of a set.
func TestNoWearHoldsAPiece(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, lightTop), wear(302, lightBottom), carry(311, strongTop))
	w := r.g.Worn()
	it := r.w.Inventory.Items[311]
	if !r.g.Upgrade(it, &w) {
		t.Fatal("the strong top is no upgrade")
	}
	r.p.Holds = func(*botclient.World, botclient.Item) botclient.Hold { return botclient.Hold{NoWear: true} }
	if r.g.Upgrade(it, &w) || r.g.wearPool() == nil || len(r.g.wearPool()) != 0 {
		t.Errorf("a held piece is worn: %v", r.g.wearPool())
	}
}

package gear

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/brain/loot"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
)

// TestJump holds the grade jump's window: within GearPolicy.SaveBefore levels below the
// level Expertise D comes at (20) the goal is the best weapon of grade D; outside it,
// at the level or with MaxGrade below the grade, none. The plan is made a grade ahead
// and left at the bot's own grade after.
func TestJump(t *testing.T) {
	tests := []struct {
		name  string
		level int32
		mod   func(r *rig)
		want  []int32
	}{
		{"in the window", 18, nil, []int32{swordD}},
		{"before the window", 10, nil, nil},
		{"at the level the grade comes at", 20, nil, nil},
		{"max grade below the next", 18, func(r *rig) { r.p.Gear.MaxGrade = 0 }, nil},
		{"buy off", 18, func(r *rig) { r.p.Gear.Buy = false }, nil},
		{"no travel map", 18, func(r *rig) { r.cfg.Travel = nil }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighter, fighterClass, wear(301, swordB), wear(302, lightTop), wear(303, lightBottom), adena(100000))
			r.p.Gear.SaveBefore = 5
			r.w.Self.Level = tt.level
			if tt.mod != nil {
				tt.mod(r)
			}
			if got := r.g.Jump(); !slices.Equal(got, tt.want) {
				t.Errorf("Jump = %v, want %v", got, tt.want)
			}
			if r.g.ahead || r.g.grade() != 0 {
				t.Errorf("the plan stays ahead: ahead %v, grade %d", r.g.ahead, r.g.grade())
			}
		})
	}
}

// TestWorthBefore holds the price of buying before the jump: no goal buys anything; with
// one, a piece must gain SaveWorth times its share of the goal's price.
func TestWorthBefore(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, lightTop), wear(302, lightBottom))
	w := r.g.Worn()
	ids := []int32{strongTop}
	if !r.g.worthBefore(ids, &w, 0) {
		t.Error("a piece is not worth buying with no jump goal")
	}
	r.p.Gear.SaveWorth = 0
	if !r.g.worthBefore(ids, &w, 30000) {
		t.Error("a piece is not worth buying with no SaveWorth")
	}
	r.p.Gear.SaveWorth = 1e6
	if r.g.worthBefore(ids, &w, 30000) {
		t.Error("a piece is worth any price")
	}
	if !r.g.worthBefore(nil, &w, 30000) {
		t.Error("no piece is not worth nothing")
	}
}

// TestWire holds what Wire sets: each hook of shop, loot and shots that gear owns, set
// to a reader of this value, read at call time, so a hook set after Wire still answers
// for the value as it is then. A nil package is that feature off.
func TestWire(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, lightTop), wear(302, lightBottom), carry(311, strongTop), adena(100000))
	sh := shop.New(shop.Deps{World: r.w, Persona: r.p, Travel: r.cfg.Travel})
	l := loot.New(loot.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
	st := shots.New(shots.Deps{World: r.w, Persona: r.p, Cfg: r.cfg})
	r.g.Wire(sh, l, st)
	it := r.w.Inventory.Items[311]
	if h := sh.Hooks(); h.GearGoal == nil || h.ShopGoal == nil || h.JumpGoal == nil || h.Spend == nil || h.NextWeapon == nil || h.WearsNext == nil || h.FallsBack == nil || h.KeepsForSet == nil {
		t.Fatalf("a shop hook of gear is unset: %+v", h)
	}
	if goal, _ := sh.Hooks().GearGoal(); len(goal) == 0 {
		t.Error("the shop's gear goal is empty")
	}
	if goal := sh.Hooks().ShopGoal(); !slices.Equal(goal, r.g.ShopGoal()) {
		t.Errorf("the shop's ShopGoal = %v, want gear's %v", goal, r.g.ShopGoal())
	}
	if got := sh.Hooks().Spend([]int32{strongTop}); got != 9000 {
		t.Errorf("the shop's Spend = %d, want 9000", got)
	}
	if !sh.Hooks().WearsNext(it) || !l.Hooks().WearsNext(it) {
		t.Error("the carried upgrade is not worn next")
	}
	if h := l.Hooks(); h.BeatsWorn == nil || !h.BeatsWorn(strongTop) || h.BeatsWorn(weakTop) || h.KeepsForSet == nil {
		t.Errorf("loot's hooks of gear: %+v", h)
	}
	if st.Hooks().FallsBack == nil {
		t.Error("shots' FallsBack is unset")
	}
	// The town side belongs to the errand: no hook of it is set.
	var nilGear *Gear
	nilGear.Wire(sh, l, st)
	r.g.Wire(nil, nil, nil)
}

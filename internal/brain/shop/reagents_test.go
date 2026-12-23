package shop

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// reagentRig is a rig of a bishop-like kit: Major Heal (1 Spirit Ore) and Major
// Group Heal (4), a rotation skill (3 Energy Stones), a cubic (5 Crystal D) and a
// skill with no cost, all known at level 1, at ReagentCasts 20 to 100.
func reagentRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, func(p *botclient.Persona) { p.Supply.Escapes = 0 })
	r.kit = botclient.ClassKit{
		Rotation: []botclient.Step{{Skill: skillBlast}, {Skill: skillNoCost}},
		Buffs:    []botclient.Buff{{Skill: skillCubic, Cubic: 33}},
		Heals:    []botclient.Heal{{Skill: skillHeal}, {Skill: skillGroup}},
	}
	r.know(skillBlast, skillNoCost, skillCubic, skillHeal, skillGroup)
	r.bag(adena(100000))
	return r
}

// TestReagentNeeds checks the reagents of the kit's skills the bot knows, in kit
// order, summed per item at ReagentCasts casts a skill: Major Heal and Major
// Group Heal make 500 at 100, a skill listed twice counts once, an unknown skill
// and one that costs nothing count none.
func TestReagentNeeds(t *testing.T) {
	r := reagentRig(t)
	r.kit.Toggles = []botclient.Toggle{{Skill: skillHeal}} // listed twice
	want := []ReagentNeed{{Item: energyStone, Min: 60, Max: 300}, {Item: crystalD, Min: 100, Max: 500}, {Item: spiritOre, Min: 100, Max: 500}}
	if got := r.s.ReagentNeeds(); !slices.Equal(got, want) {
		t.Errorf("ReagentNeeds = %v, want %v", got, want)
	}
	delete(r.w.Skills, skillGroup)
	if got := r.s.ReagentNeeds(); got[len(got)-1] != (ReagentNeed{Item: spiritOre, Min: 20, Max: 100}) {
		t.Errorf("without Major Group Heal: ReagentNeeds = %v, want Spirit Ore 20 to 100", got)
	}
	if !r.s.UsesReagent(spiritOre) || r.s.UsesReagent(soe) {
		t.Error("UsesReagent: the kit's ore is used, a scroll is not")
	}
	if !r.s.Uses(spiritOre) {
		t.Error("the reagent of a skill is junk")
	}
}

// TestReagentWants checks the purchase: up to the max once fewer than the min are
// carried, from a merchant that is spawned only; the cubic's Crystal D no spawned
// merchant sells goes to CubicWants.
func TestReagentWants(t *testing.T) {
	r := reagentRig(t)
	want := []needs.Row{{Item: energyStone, Count: 300}, {Item: spiritOre, Count: 500}}
	if got := r.s.ReagentWants(); !slices.Equal(got, want) {
		t.Errorf("ReagentWants = %v, want %v: Crystal D is not sold by a spawned merchant", got, want)
	}
	if got := ids(r.s.Wants(false)); !slices.Equal(got, []int32{energyStone, spiritOre}) {
		t.Errorf("Wants = %v, want the reagents in the supplies tier", got)
	}
	r.bag(adena(100000), stack(spiritOre, 99), stack(energyStone, 60))
	if got, want := r.s.ReagentWants(), []needs.Row{{Item: spiritOre, Count: 401}}; !slices.Equal(got, want) {
		t.Errorf("99 ore carried, 60 stones: ReagentWants = %v, want %v", got, want)
	}
	r.bag(adena(100000), stack(spiritOre, 100))
	if got := r.s.ReagentWants(); slices.ContainsFunc(got, func(x needs.Row) bool { return x.Item == spiritOre }) {
		t.Errorf("100 ore carried (the min): ReagentWants = %v, want no ore", got)
	}
}

// TestCubicWants checks the cubic's reagent, which no spawned merchant sells: up
// to the max once fewer than the min are carried, and none for a kit without a
// cubic.
func TestCubicWants(t *testing.T) {
	r := reagentRig(t)
	if got, want := r.s.CubicWants(), []needs.Row{{Item: crystalD, Count: 500}}; !slices.Equal(got, want) {
		t.Errorf("CubicWants = %v, want %v", got, want)
	}
	r.bag(adena(1), stack(crystalD, 100))
	if got := r.s.CubicWants(); got != nil {
		t.Errorf("at the min: CubicWants = %v, want none", got)
	}
	r.bag(adena(1), stack(crystalD, 40))
	if got, want := r.s.CubicWants(), []needs.Row{{Item: crystalD, Count: 460}}; !slices.Equal(got, want) {
		t.Errorf("40 carried: CubicWants = %v, want %v", got, want)
	}
	r.kit.Buffs = nil
	if got := r.s.CubicWants(); got != nil {
		t.Errorf("no cubic: CubicWants = %v, want none", got)
	}
}

// TestReagentShort checks a supply trip's cause: some, but fewer than the min, of
// a reagent a spawned merchant sells; none carried does not count, nor does a
// reagent no spawned merchant sells.
func TestReagentShort(t *testing.T) {
	tests := []struct {
		name  string
		items []botclient.Item
		short bool
	}{
		{name: "none carried", items: nil, short: false},
		{name: "some ore", items: []botclient.Item{stack(spiritOre, 50)}, short: true},
		{name: "ore at the min", items: []botclient.Item{stack(spiritOre, 100), stack(energyStone, 60)}, short: false},
		{name: "some Crystal D no spawned merchant sells", items: []botclient.Item{stack(crystalD, 5)}, short: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := reagentRig(t)
			r.bag(append([]botclient.Item{adena(100000)}, tt.items...)...)
			if got := r.s.ReagentShort(); got != tt.short {
				t.Errorf("ReagentShort = %v, want %v", got, tt.short)
			}
		})
	}
}

// TestReagentSummonLife checks a summon skill of the kit counts one full life as
// one cast: the servitor's cost of it, and that it is kept (junk no more) though
// no spawned merchant sells it.
func TestReagentSummonLife(t *testing.T) {
	r := reagentRig(t)
	r.kit.Summons = []int32{skillSummon}
	r.know(skillSummon)
	got := r.s.ReagentNeeds()
	if i := slices.IndexFunc(got, func(n ReagentNeed) bool { return n.Item == crystalD }); i < 0 || got[i].Min != 100+20 || got[i].Max != 500+100 {
		t.Errorf("ReagentNeeds = %v, want Crystal D 120 to 600: the cubic's 100 to 500 and the summon's life", got)
	}
	r.kit.Buffs = nil
	if got := r.s.ReagentNeeds(); !slices.Contains(got, ReagentNeed{Item: crystalD, Min: 20, Max: 100}) {
		t.Errorf("summon only: ReagentNeeds = %v, want Crystal D 20 to 100", got)
	}
	if !r.s.UsesReagent(crystalD) {
		t.Error("a summon's crystal is junk")
	}
	if got := r.s.ReagentWants(); slices.ContainsFunc(got, func(x needs.Row) bool { return x.Item == crystalD }) {
		t.Errorf("ReagentWants = %v, want no crystals: no spawned merchant sells them", got)
	}
}

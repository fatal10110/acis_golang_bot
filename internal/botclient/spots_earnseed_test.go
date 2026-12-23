package botclient

import (
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// earnSeedWorn is what TestLiveEarn's orc mystic wears: its starting
// tunic, stockings and Training Gloves.
var earnSeedWorn = []int32{425, 461, 2368}

// TestEarnSeedPotions checks TestLiveEarn's premise against the real
// datapack (#812): its level 5 orc mystic in its starting gear, at the
// scenario's ground, fits a few spots without a death penalty and none at
// penalty 1, so it earns; but the HP the Lesser Healing Potions an earlier
// run's supply trip left it restore (potionsHeal) make spots fit at
// penalty 1, among them lyonn07_18_14_02m1 the failing runs farmed as an
// ordinary spot (and lyonn07_18_14_16m1, which the neighbors around it,
// #1110, take out of the fit). So the scenario's seed destroys
// the bot's healing potions. The model's stats are the class's at level 5
// in its gear with the Death Penalty's functions of the level (skill
// 5076).
func TestEarnSeedPotions(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	spots, err := shippedSpots()
	if err != nil {
		t.Fatal(err)
	}
	const lesserHealingPotion = 1060
	tests := []struct {
		name     string
		penalty  int32
		potions  int32
		fit      bool     // some spot fits
		includes []string // spots that fit, when fit
	}{
		{name: "no penalty", fit: true},
		{name: "penalty 1", penalty: 1},
		{name: "penalty 1, 12 potions", penalty: 1, potions: 12, fit: true, includes: []string{"lyonn07_18_14_02m1"}},
		{name: "penalty 15, 12 potions", penalty: 15, potions: 12},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newSpotBrain(t, 5, spots...)
			b.cfg.Travel = NewTravelMap(dp, DefaultSupplyConfig())
			b.persona.Role = RoleDamage
			if !slices.Contains(b.persona.Potions, lesserHealingPotion) {
				t.Fatalf("persona potions %v: no Lesser Healing Potion", b.persona.Potions)
			}
			s := &b.world.Self
			s.ClassID = 49
			var worn []datapack.Item
			for _, id := range earnSeedWorn {
				if it, ok := dp.Items[id]; ok {
					worn = append(worn, it)
				}
			}
			var funcs []datapack.StatFunc
			if tt.penalty > 0 {
				if funcs = dp.Skills[datapack.SkillRef{ID: 5076, Level: tt.penalty}].Funcs; len(funcs) == 0 {
					t.Fatalf("no Death Penalty level %d functions", tt.penalty)
				}
			}
			p := charmodel.Model(charmodel.Build{Class: dp.Classes[49], Level: 5, Mage: true, Worn: worn, Funcs: funcs})
			s.MaxHP, s.HP, s.MaxMP, s.MP = int32(p.MaxHP), int32(p.MaxHP), int32(p.MaxMP), int32(p.MaxMP)
			s.PAtk, s.MAtk, s.PAtkSpd, s.CastSpd = int32(p.PAtk), int32(p.MAtk), int32(p.PAtkSpd), int32(p.MAtkSpd)
			s.PDef, s.MDef, s.Accuracy, s.Evasion, s.Critical = int32(p.PDef), int32(p.MDef), int32(p.Accuracy), int32(p.Evasion), int32(p.Critical)
			s.RunSpeed = int32(p.RunSpeed)
			b.world.Apply(EtcStatusUpdate{DeathPenalty: tt.penalty}, t0)
			var items []Item
			if tt.potions > 0 {
				items = append(items, Item{ObjectID: 900, TemplateID: lesserHealingPotion, Count: tt.potions})
			}
			b.world.Apply(ItemList{Items: items}, t0)
			b.world.Skills = map[int32]KnownSkill{}
			for _, st := range b.build().Kit.Rotation {
				b.world.Skills[st.Skill] = KnownSkill{ID: st.Skill, Level: 1}
			}
			now := at(time.Second)
			wander := float64(b.persona.Spots.Wander)
			var fit []string
			for i := range b.cfg.Spots.spots {
				sp := &b.cfg.Spots.spots[i]
				if math.Sqrt(float64(horizontal2(hz30At, Point{X: sp.Center.X, Y: sp.Center.Y}))) > wander {
					continue
				}
				if b.spotFits(sp, now) || b.lowerFits(sp, now) {
					fit = append(fit, sp.Maker)
				}
			}
			t.Logf("HP %d P.Atk %d M.Atk %d P.Def %d: %d spots fit %v", s.MaxHP, s.PAtk, s.MAtk, s.PDef, len(fit), fit)
			if got := len(fit) > 0; got != tt.fit {
				t.Fatalf("some spot fits: %v, want %v", got, tt.fit)
			}
			for _, m := range tt.includes {
				if !slices.Contains(fit, m) {
					t.Errorf("%s does not fit, want it to", m)
				}
			}
		})
	}
}

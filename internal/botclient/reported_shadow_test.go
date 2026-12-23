package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestReportedShadowWeapon checks the reported profile reads a worn shadow
// weapon (a mana Duration, kept out of the gear index) as the weapon it is
// (#1479): its bow reuse, dual swing and kind, and, for withRates, the weapon
// kind a passive skill's function is gated by.
func TestReportedShadowWeapon(t *testing.T) {
	const bowID, dualID, swordID, passive = 9101, 9102, 9103, 9104
	shadow := func(id int32, part int32, bodyPart, kind string, reuse time.Duration) GearItem {
		return GearItem{part: part, kind: kind, tmpl: datapack.Item{ID: id, Type: "Weapon", BodyPart: bodyPart, Kind: kind, Duration: 600, Reuse: reuse}}
	}
	gated := datapack.StatFunc{Op: "mul", Stat: "mReuse", Value: 0.8, Using: []string{"SWORD"}}
	tests := []struct {
		name   string
		weapon int32
		bow    time.Duration
		dual   bool
		kind   string
		magic  float64
	}{
		{name: "shadow bow", weapon: bowID, bow: 1500 * time.Millisecond, kind: "BOW"},
		{name: "shadow dual", weapon: dualID, dual: true, kind: "DUAL"},
		{name: "shadow sword", weapon: swordID, kind: "SWORD", magic: 0.8},
		{name: "unarmed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newGearBrain(t, 0)
			m := b.cfg.Travel
			m.shadowWeapons = map[int32]GearItem{
				bowID:   shadow(bowID, partLRHand, "lrhand", "BOW", 1500*time.Millisecond),
				dualID:  shadow(dualID, partLRHand, "lrhand", "DUAL", 0),
				swordID: shadow(swordID, partRHand, "rhand", "SWORD", 0),
			}
			m.classes = map[int32]datapack.Class{b.world.Self.ClassID: {ID: b.world.Self.ClassID}}
			m.skills = map[datapack.SkillRef]datapack.Skill{{ID: passive, Level: 1}: {Funcs: []datapack.StatFunc{gated}}}
			b.world.Apply(SkillList{Skills: []KnownSkill{{ID: passive, Level: 1, Passive: true}}}, t0)
			if tt.weapon != 0 {
				b.world.Inventory.Items[77] = Item{ObjectID: 77, TemplateID: tt.weapon, Count: 1, Equipped: true, BodySlot: m.shadowWeapons[tt.weapon].part}
			}
			p := b.reported()
			if p.BowReuse != tt.bow || p.Dual != tt.dual || p.Weapon != tt.kind || p.MagicReuseRate != tt.magic {
				t.Errorf("reported BowReuse %v Dual %v Weapon %q MagicReuseRate %v, want %v %v %q %v", p.BowReuse, p.Dual, p.Weapon, p.MagicReuseRate, tt.bow, tt.dual, tt.kind, tt.magic)
			}
		})
	}
}

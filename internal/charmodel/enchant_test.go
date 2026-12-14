package charmodel

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestEnchantGain is the bot's evidence of what the server's enchant
// function gives, case by case.
func TestEnchantGain(t *testing.T) {
	weapon := func(kind string, grade int) datapack.Item {
		return datapack.Item{Type: "Weapon", Kind: kind, Grade: grade, Enchants: []string{"pAtk", "mAtk"}}
	}
	armor := func(grade int) datapack.Item {
		return datapack.Item{Type: "Armor", Kind: "HEAVY", Grade: grade, Enchants: []string{"pDef", "mDef", "sDef"}}
	}
	tests := []struct {
		name    string
		item    datapack.Item
		stat    string
		enchant int
		want    float64
	}{
		{"not enchanted", weapon("SWORD", 5), "pAtk", 0, 0},
		{"negative", weapon("SWORD", 5), "pAtk", -1, 0},
		{"stat no entry names", datapack.Item{Type: "Weapon", Kind: "SWORD", Grade: 5, Enchants: []string{"mAtk"}}, "pAtk", 3, 0},
		{"S bow +3", weapon("BOW", 5), "pAtk", 3, 30},
		{"S bow +6", weapon("BOW", 5), "pAtk", 6, 90},
		{"S two-handed sword +4", weapon("BIGSWORD", 5), "pAtk", 4, 30},
		{"S dual +4", weapon("DUAL", 5), "pAtk", 4, 30},
		{"S sword +5", weapon("SWORD", 5), "pAtk", 5, 35},
		{"A bow +4", weapon("BOW", 4), "pAtk", 4, 40},
		{"A two-handed blunt +4", weapon("BIGBLUNT", 4), "pAtk", 4, 25},
		{"A dagger +4", weapon("DAGGER", 4), "pAtk", 4, 20},
		{"B bow +2", weapon("BOW", 3), "pAtk", 2, 12},
		{"B fist +4", weapon("DUALFIST", 3), "pAtk", 4, 20},
		{"C blunt +4", weapon("BLUNT", 2), "pAtk", 4, 15},
		{"D bow +4", weapon("BOW", 1), "pAtk", 4, 20},
		{"D two-handed sword +4", weapon("BIGSWORD", 1), "pAtk", 4, 10},
		{"no grade weapon", weapon("SWORD", 0), "pAtk", 5, 0},
		{"S mAtk +4", weapon("SWORD", 5), "mAtk", 4, 20},
		{"A mAtk +4", weapon("BOW", 4), "mAtk", 4, 15},
		{"C mAtk +3", weapon("BLUNT", 2), "mAtk", 3, 9},
		{"D mAtk +4", weapon("BLUNT", 1), "mAtk", 4, 10},
		{"no grade mAtk", weapon("BLUNT", 0), "mAtk", 4, 0},
		{"pDef +3", armor(1), "pDef", 3, 3},
		{"pDef +5", armor(4), "pDef", 5, 9},
		{"no grade mDef +4", armor(0), "mDef", 4, 6},
		{"shield sDef", armor(3), "sDef", 5, 0},
		{"pAtk on armor", datapack.Item{Type: "Armor", Grade: 5, Enchants: []string{"pAtk"}}, "pAtk", 4, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := EnchantGain(tt.item, tt.stat, tt.enchant); got != tt.want {
				t.Errorf("EnchantGain(%s, %d) = %v, want %v", tt.stat, tt.enchant, got, tt.want)
			}
		})
	}
}

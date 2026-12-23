package botclient

import (
	"slices"
	"testing"
)

// TestHunterSuppliesFeatures pins the features of the hunter with supplies:
// the hunter's, the shop and the supply trip, and no other.
func TestHunterSuppliesFeatures(t *testing.T) {
	hunter, p := HunterPersona(), HunterSuppliesPersona()
	if want := hunter.Features | featureSet(FeatureShop, FeatureSupplyTrip); p.Features != want {
		t.Errorf("features %b, want the hunter's %b with the shop and the supply trip", p.Features, want)
	}
	if p.Role != RoleDamage {
		t.Errorf("role %v, want %v", p.Role, RoleDamage)
	}
	if p.Shop.Reach == 0 || p.Supply.Escapes == 0 {
		t.Errorf("shop %+v and supply %+v are not the supplies' defaults", p.Shop, p.Supply)
	}
}

// TestHunterSuppliesRuleRows checks the rows of the decision table the hunter
// with supplies plays: the hunter's rows and the supplies' ("shop", "supply", "escape"),
// beside the rows decided whatever the set holds.
func TestHunterSuppliesRuleRows(t *testing.T) {
	core := map[string]bool{}
	hunter := HunterPersona()
	for _, r := range playRules {
		if hunter.Has(r.feature) {
			core[r.name] = true
		}
	}
	p := HunterSuppliesPersona()
	var extra []string
	for _, r := range playRules {
		if p.Has(r.feature) && !core[r.name] {
			extra = append(extra, r.name)
		}
	}
	slices.Sort(extra)
	if want := []string{"escape", "shop", "supply"}; !slices.Equal(extra, want) {
		t.Errorf("rows beside the hunter's %q, want %q", extra, want)
	}
}

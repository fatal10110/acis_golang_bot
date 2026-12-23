package botclient

import (
	"slices"
	"testing"
)

// TestHunterTownFeatures pins the features of the hunter with the town errands:
// the hunter's, the supplies' and the errands' (errandsPart), and no other.
func TestHunterTownFeatures(t *testing.T) {
	want := HunterSuppliesPersona().Features | featureSet(
		FeatureClassChange, FeatureTraining, FeatureGear, FeatureMultisell, FeatureDyes,
		FeatureWarehouse, FeatureEnchant, FeatureNewbieGuide, FeatureSevenSigns, FeatureTownHops)
	p := HunterTownPersona()
	if p.Features != want {
		t.Errorf("features %b, want the supplies' with the town errands %b", p.Features, want)
	}
	if p.Role != RoleDamage {
		t.Errorf("role %v, want %v", p.Role, RoleDamage)
	}
	for _, f := range []Feature{FeatureParty, FeatureMarket, FeatureTrade, FeatureStore, FeatureCrafting, FeatureWorkshop, FeatureOlympiad, FeatureClanMember} {
		if p.Has(f) {
			t.Errorf("has feature %v, which the town errands do not need", f)
		}
	}
	if p.Town.HopMax != 0 || len(p.SevenSigns.Members) != 0 {
		t.Errorf("town %+v and Seven Signs %+v: the persona sets no policy that makes a hop or a join", p.Town, p.SevenSigns)
	}
	if p.Shop.Reach == 0 || p.Supply.Escapes == 0 || p.TrainerReach == 0 {
		t.Errorf("shop %+v, supply %+v and trainer reach %d are not the parts' defaults", p.Shop, p.Supply, p.TrainerReach)
	}
}

// TestHunterTownRuleRows checks the rows of the decision table the hunter with
// the town errands plays beside the hunter's: the supplies' rows and those of
// the errands that have one (the town hops have none, they are a step of the
// idle rule).
func TestHunterTownRuleRows(t *testing.T) {
	core := map[string]bool{}
	hunter := HunterPersona()
	for _, r := range playRules {
		if hunter.Has(r.feature) {
			core[r.name] = true
		}
	}
	p := HunterTownPersona()
	var extra []string
	for _, r := range playRules {
		if p.Has(r.feature) && !core[r.name] {
			extra = append(extra, r.name)
		}
	}
	slices.Sort(extra)
	want := []string{"classchange", "dyes", "enchant", "escape", "exchange", "gear", "newbie", "shadow", "shop", "signs", "supply", "train", "warehouse"}
	if !slices.Equal(extra, want) {
		t.Errorf("rows beside the hunter's %q, want %q", extra, want)
	}
}

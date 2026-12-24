package botclient

import (
	"slices"
	"testing"
)

// TestHunterCraftFeatures pins the features of the hunter at the clan's crafting: the town
// hunter's and the two the new brain has (the clan member and the crafting), and no other.
func TestHunterCraftFeatures(t *testing.T) {
	want := HunterTownPersona().Features | featureSet(FeatureClanMember, FeatureCrafting)
	p := HunterCraftPersona()
	if p.Features != want {
		t.Errorf("features %b, want the town's with the clan member's and the crafting's %b", p.Features, want)
	}
	for _, f := range []Feature{FeatureRecipeProject, FeatureWorkshop, FeatureMarket, FeatureTrade, FeatureStore, FeatureValuables, FeatureParty, FeatureOlympiad, FeatureDuels} {
		if p.Has(f) {
			t.Errorf("has feature %v, which the clan's crafting does not need", f)
		}
	}
}

// TestHunterCraftRoles pins what the persona leaves to its roles: it plays no crafter's cycle, no
// clan member's option and answers no clan invitation until the scenario or the preset sets them,
// and plays the Damage role.
func TestHunterCraftRoles(t *testing.T) {
	h := HunterCraftPersona()
	if h.Role != RoleDamage {
		t.Errorf("role %v, want %v", h.Role, RoleDamage)
	}
	if h.Crafter.CheckEvery != 0 || h.ClanMember || h.JoinClan != nil {
		t.Errorf("crafter %+v, member %v, invitation answer %v, want none", h.Crafter, h.ClanMember, h.JoinClan != nil)
	}
}

// TestHunterCraftRuleRows checks the rows of the decision table the hunter at the clan's
// crafting plays beside the town hunter's: the crafting's three and the clan member's one.
func TestHunterCraftRuleRows(t *testing.T) {
	town := HunterTownPersona()
	p := HunterCraftPersona()
	var extra []string
	for _, r := range playRules {
		if p.Has(r.feature) && !town.Has(r.feature) {
			extra = append(extra, r.name)
		}
	}
	slices.Sort(extra)
	want := []string{"announce", "craft", "member", "recipe"}
	if !slices.Equal(extra, want) {
		t.Errorf("rows beside the town hunter's %q, want %q", extra, want)
	}
}

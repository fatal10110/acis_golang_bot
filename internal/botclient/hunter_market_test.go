package botclient

import (
	"slices"
	"testing"
)

// TestHunterMarketFeatures pins the features of the hunter at the market: the hunter in a party's
// and the market's two (the market and the trade), and no other.
func TestHunterMarketFeatures(t *testing.T) {
	want := HunterPartyPersona().Features | featureSet(FeatureMarket, FeatureTrade)
	p := HunterMarketPersona()
	if p.Features != want {
		t.Errorf("features %b, want the party's with the market's %b", p.Features, want)
	}
	if p.Role != RoleDamage {
		t.Errorf("role %v, want %v", p.Role, RoleDamage)
	}
	for _, f := range []Feature{FeatureStore, FeatureValuables, FeatureCrafting, FeatureRecipeProject, FeatureWorkshop, FeatureOlympiad, FeatureClanMember} {
		if p.Has(f) {
			t.Errorf("has feature %v, which the market does not need", f)
		}
	}
	if p.Market.Cooldown == 0 || p.Trade.Every == 0 {
		t.Errorf("market %+v, trade %+v: the market's defaults are not set", p.Market, p.Trade)
	}
}

// TestHunterMarketRuleRows checks the rows of the decision table the hunter at the market plays
// beside the hunter in a party's: the market's and the trade's.
func TestHunterMarketRuleRows(t *testing.T) {
	party := map[string]bool{}
	partyPersona := HunterPartyPersona()
	for _, r := range playRules {
		if partyPersona.Has(r.feature) {
			party[r.name] = true
		}
	}
	p := HunterMarketPersona()
	var extra []string
	for _, r := range playRules {
		if p.Has(r.feature) && !party[r.name] {
			extra = append(extra, r.name)
		}
	}
	slices.Sort(extra)
	want := []string{"handover", "market"}
	if !slices.Equal(extra, want) {
		t.Errorf("rows beside the party's %q, want %q", extra, want)
	}
}

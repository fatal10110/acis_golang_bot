package botclient

import (
	"slices"
	"testing"
)

// TestHunterPartyFeatures pins the features of the hunter in a party: the hunter with the town
// errands' and the party's three (the party, its rooms and its buffer), and no other.
func TestHunterPartyFeatures(t *testing.T) {
	want := HunterTownPersona().Features | featureSet(FeatureParty, FeaturePartyRooms, FeaturePartyBuffer)
	p := HunterPartyPersona()
	if p.Features != want {
		t.Errorf("features %b, want the town errands' with the party's %b", p.Features, want)
	}
	if p.Role != RoleDamage {
		t.Errorf("role %v, want %v", p.Role, RoleDamage)
	}
	for _, f := range []Feature{FeatureMarket, FeatureTrade, FeatureStore, FeatureCrafting, FeatureWorkshop, FeatureOlympiad, FeatureClanMember} {
		if p.Has(f) {
			t.Errorf("has feature %v, which the party does not need", f)
		}
	}
	if p.JoinParty == nil || p.Lead.InviteWait == 0 || p.AssistMax == 0 {
		t.Errorf("join %v, lead %+v, assist %v-%v: the party's defaults are not set", p.JoinParty != nil, p.Lead, p.AssistMin, p.AssistMax)
	}
}

// TestHunterPartyRuleRows checks the rows of the decision table the hunter in a party plays
// beside the hunter with the town errands': the party's. The present brain's table puts the
// fares' rows (a carry's trip) and the crafting hand-over's under the party feature; the new
// brain plays them with the fares and the trade (#1162, #1163), which the hunter at the market
// (HunterMarketPersona) has.
func TestHunterPartyRuleRows(t *testing.T) {
	town := map[string]bool{}
	townPersona := HunterTownPersona()
	for _, r := range playRules {
		if townPersona.Has(r.feature) {
			town[r.name] = true
		}
	}
	p := HunterPartyPersona()
	var extra []string
	for _, r := range playRules {
		if p.Has(r.feature) && !town[r.name] {
			extra = append(extra, r.name)
		}
	}
	slices.Sort(extra)
	want := []string{"assist", "buff reach", "channel", "combat rebuff", "craftgive", "fare", "follow", "leader", "party", "pull", "raise", "rooms"}
	if !slices.Equal(extra, want) {
		t.Errorf("rows beside the town errands' %q, want %q", extra, want)
	}
}

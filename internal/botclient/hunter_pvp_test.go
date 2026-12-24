package botclient

import (
	"slices"
	"testing"
)

// TestHunterPvPFeatures pins the features of the hunter at the PvP modes: the hunter in a party's
// and the PvP part's six (the duels, the Olympiad, the party's PvP, the arena, the siege and the
// player hunting), and no other.
func TestHunterPvPFeatures(t *testing.T) {
	want := HunterPartyPersona().Features | featureSet(FeatureDuels, FeatureOlympiad, FeaturePartyPvP, FeatureArena, FeatureSiege, FeaturePlayerHunting)
	p := HunterPvPPersona()
	if p.Features != want {
		t.Errorf("features %b, want the party's with the PvP modes' %b", p.Features, want)
	}
	if p.Role != RoleDamage {
		t.Errorf("role %v, want %v", p.Role, RoleDamage)
	}
	for _, f := range []Feature{FeatureMarket, FeatureTrade, FeatureStore, FeatureValuables, FeatureCrafting, FeatureRecipeProject, FeatureWorkshop, FeatureClanMember} {
		if p.Has(f) {
			t.Errorf("has feature %v, which the PvP modes do not need", f)
		}
	}
	if p.Olympiad.Wait == 0 || !p.Olympiad.ThirdClass {
		t.Errorf("olympiad %+v: the PvP part's policy is not set", p.Olympiad)
	}
	if !p.PvP.FightFlagged {
		t.Errorf("PvP %+v, want the hunter's fight back at a flagged player", p.PvP)
	}
}

// TestHunterPvPRuleRows checks the rows of the decision table the hunter at the PvP modes plays
// beside the hunter in a party's: the PvP modes'.
func TestHunterPvPRuleRows(t *testing.T) {
	party := map[string]bool{}
	partyPersona := HunterPartyPersona()
	for _, r := range playRules {
		if partyPersona.Has(r.feature) {
			party[r.name] = true
		}
	}
	p := HunterPvPPersona()
	var extra []string
	for _, r := range playRules {
		if p.Has(r.feature) && !party[r.name] {
			extra = append(extra, r.name)
		}
	}
	slices.Sort(extra)
	want := []string{"arena", "arena fight", "arena leave", "challenge", "duel", "hunt", "olympiad", "olympiad entry", "olympiad wait", "party buff", "party fight", "siege", "siege fight", "siege leave"}
	if !slices.Equal(extra, want) {
		t.Errorf("rows beside the party's %q, want %q", extra, want)
	}
}

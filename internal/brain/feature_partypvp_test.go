package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partypvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

// TestPartyPvPEntry holds the entry to its form: the feature PartyPvP at the place partypvp with the
// tag partypvp; on, the rows "party buff" and "party fight" are supplied, no handler or sent hook is,
// and every hook it owns of combat (the D71 interface PartyFoes, SelfHealer, Peels) and pvp (the
// strikes, the heals, the party fight, the sleeps and the three forgets) is set; off, none of them is.
func TestPartyPvPEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "partypvp" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeaturePartyPvP || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"partypvp"}) {
		t.Fatalf("the table holds %+v for partypvp, want the PartyPvP feature, no always part, a wire and the tag partypvp", entry)
	}
	on := placesRig(t, everyPlace(), namesAll(t)...)
	if peek[*partypvp.PartyPvP](on.b, "partypvp") == nil {
		t.Fatal("the persona names partypvp and the brain holds none")
	}
	for _, name := range []string{"party buff", "party fight"} {
		if _, ok := on.b.rules.play[name]; !ok {
			t.Errorf("no row %q is supplied", name)
		}
	}
	ch, ph := peek[*combat.Combat](on.b, "combat").Hooks(), peek[*pvp.Pvp](on.b, "pvp").Hooks()
	if ch.PartyFoes == nil || ch.SelfHealer == nil || ch.Peels == nil {
		t.Errorf("combat's PartyFoes, SelfHealer and Peels are not all set: %v %v %v", ch.PartyFoes != nil, ch.SelfHealer != nil, ch.Peels != nil)
	}
	if ph.PartyStrike == nil || ph.HealSeen == nil || ph.PartyFight == nil || ph.PartySleep == nil || ph.Sleeps == nil ||
		ph.Forget == nil || ph.ForgetPet == nil || ph.ForgetAll == nil {
		t.Error("a hook of pvp that partypvp owns is not set")
	}

	off := placesRig(t, everyPlace(), namesAll(t, botclient.FeaturePartyPvP)...)
	if peek[*partypvp.PartyPvP](off.b, "partypvp") != nil {
		t.Error("a brain whose set lacks partypvp holds one")
	}
	for _, name := range []string{"party buff", "party fight"} {
		if _, ok := off.b.rules.play[name]; ok {
			t.Errorf("the row %q is supplied with the feature off", name)
		}
	}
	ch, ph = peek[*combat.Combat](off.b, "combat").Hooks(), peek[*pvp.Pvp](off.b, "pvp").Hooks()
	if ch.PartyFoes != nil || ch.SelfHealer != nil || ch.Peels != nil {
		t.Error("a hook of combat that partypvp owns is set with the feature off")
	}
	if ph.PartyStrike != nil || ph.HealSeen != nil || ph.PartyFight != nil || ph.PartySleep != nil || ph.Sleeps != nil ||
		ph.Forget != nil || ph.ForgetPet != nil || ph.ForgetAll != nil {
		t.Error("a hook of pvp that partypvp owns is set with the feature off")
	}
}

package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/duels"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

// TestDuelsEntry holds the entry to its form: the feature Duels at the place duels with the tag
// duels and an always part (no wire). The row "duel" and pvp's PartyDuelLive are present whatever the
// persona names, as the present brain's always row is; the value is the persona's only when it names
// the feature, and the answer a persona that takes duels gives is the player hunting's.
func TestDuelsEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "duels" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureDuels || entry.always == nil || entry.wire != nil || !slices.Equal(entry.tags, []string{"duels"}) {
		t.Fatalf("the table holds %+v for duels, want the Duels feature with an always part, no wire and the tag duels", entry)
	}
	on := placesRig(t, everyPlace(), namesAll(t)...)
	if peek[*duels.Duels](on.b, "duels") == nil {
		t.Fatal("the persona names duels and the brain holds none")
	}
	if _, ok := on.b.rules.play["duel"]; !ok {
		t.Error("no row \"duel\" is supplied")
	}
	if peek[*pvp.Pvp](on.b, "pvp").Hooks().PartyDuelLive == nil {
		t.Error("pvp's PartyDuelLive is not set")
	}
	if peek[*duels.Duels](on.b, "duels").Hooks().Answer == nil {
		t.Error("the answer of a persona that takes duels is not set by the player hunting")
	}

	// The always part: the row and the hook are there with the feature off, the value is not.
	off := placesRig(t, everyPlace(), namesAll(t, botclient.FeatureDuels)...)
	if peek[*duels.Duels](off.b, "duels") != nil {
		t.Error("a brain whose set lacks duels holds one")
	}
	if _, ok := off.b.rules.play["duel"]; !ok {
		t.Error("the row \"duel\" is not supplied with the feature off (it is always on)")
	}
	if peek[*pvp.Pvp](off.b, "pvp").Hooks().PartyDuelLive == nil {
		t.Error("pvp's PartyDuelLive is not set with the feature off: a member of a party duel would not fight")
	}

	// With the player hunting off the persona that takes duels declines at once: no answerer.
	noHunt := placesRig(t, everyPlace(), namesAll(t, botclient.FeaturePlayerHunting)...)
	if noHunt.b.rules.play["duel"].run == nil || peek[*duels.Duels](noHunt.b, "duels").Hooks().Answer != nil {
		t.Error("without the player hunting the duels hold an answerer")
	}
}

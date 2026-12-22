package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/deathpenalty"
)

// TestDeathPenaltyEntry holds the entry to its form: the feature DeathPenalty at
// the place deathpenalty with the tag deathpenalty; on, the row "recover" is
// supplied and the value is read through peek; off, neither. The feature sets no
// hook, so the features it reads are the same with it off; its own Hooks.Floor is
// the shop's, unset until the shop is wired, and Trip answers false then.
func TestDeathPenaltyEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "deathpenalty" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureDeathPenalty || entry.wire == nil || !slices.Equal(entry.tags, []string{"deathpenalty"}) {
		t.Fatalf("the table holds %+v for deathpenalty, want the DeathPenalty feature with a wire and the tag deathpenalty", entry)
	}
	places := []string{"combat", "trip", "deathpenalty"}
	on := entryRig(t, places, botclient.FeatureCombat, botclient.FeatureGatekeeperTrip, botclient.FeatureDeathPenalty)
	p := peek[*deathpenalty.Deathpenalty](on.b, "deathpenalty")
	if p == nil {
		t.Fatal("the persona names deathpenalty and the brain holds none")
	}
	if _, ok := on.b.rules.play["recover"]; !ok {
		t.Error("no row recover is supplied")
	}
	if p.Hooks().Floor != nil || p.Trip() {
		t.Error("the shop's floor is set before the shop, or the trip wants a scroll with no shop")
	}

	off := entryRig(t, places, botclient.FeatureCombat, botclient.FeatureGatekeeperTrip)
	if peek[*deathpenalty.Deathpenalty](off.b, "deathpenalty") != nil {
		t.Error("a brain whose set lacks deathpenalty holds one")
	}
	if _, ok := off.b.rules.play["recover"]; ok {
		t.Error("the row recover is supplied with the feature off")
	}
}

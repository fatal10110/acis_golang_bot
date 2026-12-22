package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/farming"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
)

// entryRig is a brain with the entries of the places named, a persona naming
// fs.
func entryRig(t *testing.T, places []string, fs ...botclient.Feature) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	for _, f := range fs {
		cfg.Persona.Features |= 1 << f
	}
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains(places, e.place) {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r
}

// TestFarmingEntry holds the entry to its form: the feature Farming at the place
// farming with the tag farming; on, the row "farm" is supplied, the value is read
// through peek and spots' FarmTarget, Left and Arrived are set; off, none of it.
// With spots off the row is supplied and no hook is set.
func TestFarmingEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "farming" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureFarming || entry.wire == nil || !slices.Equal(entry.tags, []string{"farming"}) {
		t.Fatalf("the table holds %+v for farming, want the Farming feature with a wire and the tag farming", entry)
	}
	places := []string{"combat", "spots", "farming"}
	on := entryRig(t, places, botclient.FeatureCombat, botclient.FeatureSpots, botclient.FeatureFarming)
	if peek[*farming.Farming](on.b, "farming") == nil {
		t.Fatal("the persona names farming and the brain holds none")
	}
	if _, ok := on.b.rules.play["farm"]; !ok {
		t.Error("no row farm is supplied")
	}
	h := peek[*spots.Spots](on.b, "spots").Hooks()
	if h.FarmTarget == nil || h.Left == nil || h.Arrived == nil {
		t.Fatalf("spots' hooks FarmTarget, Left and Arrived are %v %v %v, want all set", h.FarmTarget != nil, h.Left != nil, h.Arrived != nil)
	}
	// The spots' signals reach farming with no panic and no spot held.
	h.Left()
	h.Arrived()
	if got := h.FarmTarget(t0); got != 0 {
		t.Errorf("FarmTarget with no spot held = %#x, want none", got)
	}

	off := entryRig(t, places, botclient.FeatureCombat, botclient.FeatureSpots)
	if peek[*farming.Farming](off.b, "farming") != nil {
		t.Error("a brain whose set lacks farming holds one")
	}
	if _, ok := off.b.rules.play["farm"]; ok {
		t.Error("the row farm is supplied with the feature off")
	}
	h = peek[*spots.Spots](off.b, "spots").Hooks()
	if h.FarmTarget != nil || h.Left != nil || h.Arrived != nil {
		t.Error("spots' hooks are set with farming off")
	}

	noSpots := entryRig(t, []string{"combat", "farming"}, botclient.FeatureCombat, botclient.FeatureFarming)
	if _, ok := noSpots.b.rules.play["farm"]; !ok {
		t.Error("the row farm is not supplied with spots off")
	}
	if peek[*farming.Farming](noSpots.b, "farming") == nil {
		t.Error("farming is not held with spots off")
	}
}

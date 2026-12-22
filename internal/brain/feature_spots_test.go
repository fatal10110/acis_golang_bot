package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
)

// TestSpotsEntry holds the entry to its form: a named feature at its place with
// the interim tag, built for a persona that names it, and read by the layers
// above through peek; off, nobody builds it and the read is nil.
func TestSpotsEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "spots" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureSpots || entry.wire == nil || !slices.Equal(entry.tags, []string{"spotsfit"}) {
		t.Fatalf("the table holds %+v for spots, want the Spots feature with a wire and the tag spotsfit", entry)
	}
	for _, tt := range []struct {
		name string
		set  []botclient.Feature
		on   bool
	}{{"named", []botclient.Feature{botclient.FeatureSpots, botclient.FeatureRest}, true}, {"not named", []botclient.Feature{botclient.FeatureRest}, false}} {
		t.Run(tt.name, func(t *testing.T) {
			var got *spots.Spots
			table := []featureEntry{*entry, {place: "rest", feature: botclient.FeatureRest, wire: func(b *Brain) { got = peek[*spots.Spots](b, "spots") }}}
			newTableBrain(t, personaOf(tt.set...), table...)
			if (got != nil) != tt.on {
				t.Fatalf("rest read spots %v, want built %v", got, tt.on)
			}
			if got != nil && got.Spot(0) != nil {
				t.Error("the value answers a spot before any registry")
			}
			if got != nil {
				// A feature above sets its hook through the value it peeks; the
				// value reads it from then on.
				got.Hooks().DeathsBroke = func(time.Time) bool { return true }
				if got.Hooks().DeathsBroke == nil {
					t.Error("a hook set through Hooks is not held")
				}
			}
		})
	}
}

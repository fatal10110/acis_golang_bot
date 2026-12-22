package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestDeathEntry holds the entry to its form: the feature Death at the place
// death with the tag death; on, the rule "dead" is supplied for both tables,
// the value is read through peek and spots holds the breaker's two facts; off,
// none of them.
func TestDeathEntry(t *testing.T) {
	var entries []featureEntry
	for _, e := range features() {
		if slices.Contains([]string{"combat", "spots", "pvp", "orders", "trip", "death"}, e.place) {
			entries = append(entries, e)
		}
	}
	var entry *featureEntry
	for _, e := range entries {
		if e.place == "death" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureDeath || entry.wire == nil || !slices.Equal(entry.tags, []string{"death"}) {
		t.Fatalf("the table holds %+v for death, want the Death feature with a wire and the tag death", entry)
	}
	set := []botclient.Feature{botclient.FeatureCombat, botclient.FeatureSpots, botclient.FeaturePvPGuards, botclient.FeaturePanelOrders, botclient.FeatureGatekeeperTrip, botclient.FeatureGoal}
	for _, tt := range []struct {
		name string
		set  []botclient.Feature
		on   bool
	}{{"named", append(slices.Clone(set), botclient.FeatureDeath), true}, {"not named", set, false}} {
		t.Run(tt.name, func(t *testing.T) {
			var got *death.Death
			var hooks *spots.Hooks
			var ohooks *orders.Hooks
			var thooks *trip.Hooks
			table := append(slices.Clone(entries), featureEntry{place: "goal", feature: botclient.FeatureGoal, wire: func(b *Brain) {
				got = peek[*death.Death](b, "death")
				hooks = peek[*spots.Spots](b, "spots").Hooks()
				ohooks = peek[*orders.Orders](b, "orders").Hooks()
				thooks = peek[*trip.Trip](b, "trip").Hooks()
			}})
			b := newTableBrain(t, personaOf(tt.set...), table...)
			if (got != nil) != tt.on {
				t.Fatalf("a feature above read death %v, want built %v", got, tt.on)
			}
			_, play := b.rules.play["dead"]
			_, store := b.rules.store["dead"]
			if play != tt.on || store != tt.on {
				t.Errorf("rows dead: play %v store %v, want both %v", play, store, tt.on)
			}
			if barred := hooks.DeathBars != nil; barred != tt.on || (hooks.DeathsBroke != nil) != tt.on {
				t.Errorf("spots' breaker facts set %v, want %v", barred, tt.on)
			}
			if dropped := ohooks.DropWatch != nil; dropped != tt.on {
				t.Errorf("orders' DropWatch set %v, want %v", dropped, tt.on)
			}
			if told := thooks.LeaderTeleported != nil; told != tt.on {
				t.Errorf("trip's LeaderTeleported set %v, want %v", told, tt.on)
			}
			if tt.on {
				if thooks.LeaderTeleported() {
					t.Error("the leader is told teleported with no leader")
				}
				if hooks.DeathsBroke(time.Time{}) || hooks.DeathBars(&datapack.Spot{}, time.Time{}) {
					t.Error("the breaker holds with no death")
				}
				if got.Hooks() == nil {
					t.Error("death hands out no hooks to set")
				}
			}
		})
	}
}

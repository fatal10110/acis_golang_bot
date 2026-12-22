package brain

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partyclaim"
)

// TestPartyClaimEntry holds the entry to its form: the package is wired for a
// persona that names no feature, and a later layer finds its value (partyrooms
// writes its room cell through it).
func TestPartyClaimEntry(t *testing.T) {
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	var cfg botclient.BrainConfig
	cfg.Persona = personaOf(botclient.FeatureDeath)
	table := []featureEntry{}
	for _, e := range features() {
		if e.place == "partyclaim" {
			table = append(table, e)
		}
	}
	if len(table) != 1 || table[0].feature != 0 || table[0].always != nil || table[0].wire == nil {
		t.Fatalf("the table holds %+v for partyclaim, want one entry with a wire, no feature and no always part", table)
	}
	b := newBrain(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg, layered(table))
	c := peek[*partyclaim.Claims](b, "partyclaim")
	if c == nil || c.Ask() == nil {
		t.Fatal("the claims were not wired for a persona that names none of its features")
	}
	if len(b.ends) != 1 {
		t.Errorf("%d end calls, want the claims' release", len(b.ends))
	}
}

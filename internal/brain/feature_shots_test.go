package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
)

// placesRig is a brain whose table holds the entries of places, a persona naming
// fs.
func placesRig(t *testing.T, places []string, fs ...botclient.Feature) *rig {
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

// TestShotsEntry holds the entry to its form: the feature Shots at the place
// shots with the tag shots; on, the row "shots", the hook "shotSent" and the
// weapons of the use meter are supplied; off, none of them is.
func TestShotsEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "shots" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureShots || entry.wire == nil || !slices.Equal(entry.tags, []string{"shots"}) {
		t.Fatalf("the table holds %+v for shots, want the Shots feature with a wire and the tag shots", entry)
	}
	places := []string{"usemeter", "outcome", "shots"}
	on := placesRig(t, places, botclient.FeatureShots)
	if peek[*shots.Shots](on.b, "shots") == nil {
		t.Fatal("the persona names shots and the brain holds none")
	}
	if _, ok := on.b.rules.play["shots"]; !ok {
		t.Error("no row shots is supplied")
	}
	if _, ok := on.b.sends.hooks["shotSent"]; !ok {
		t.Error("no hook shotSent is supplied")
	}
	if h := peek[*usemeter.Meter](on.b, "usemeter").Hooks(); h == nil || h.Shots == nil {
		t.Error("the use meter has no weapons of the shots")
	}

	off := placesRig(t, places, botclient.FeatureCombat)
	if peek[*shots.Shots](off.b, "shots") != nil {
		t.Error("a brain whose set lacks shots holds one")
	}
	if _, ok := off.b.rules.play["shots"]; ok {
		t.Error("the row shots is supplied with the feature off")
	}
	if _, ok := off.b.sends.hooks["shotSent"]; ok {
		t.Error("the hook shotSent is supplied with the feature off")
	}
	if h := peek[*usemeter.Meter](off.b, "usemeter").Hooks(); h == nil || h.Shots != nil {
		t.Error("the use meter has weapons of the shots with the feature off")
	}
}

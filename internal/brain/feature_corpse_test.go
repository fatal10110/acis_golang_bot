package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/corpse"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spoil"
)

// corpseRig is a brain with the combat, spoil, pvp and corpse entries of the
// table, a persona naming fs.
func corpseRig(t *testing.T, fs ...botclient.Feature) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	for _, f := range fs {
		cfg.Persona.Features |= 1 << f
	}
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains([]string{"combat", "spoil", "pvp", "corpse"}, e.place) {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r
}

// TestCorpseEntry holds the entry to its form: the feature CorpseCasts at the
// place corpse with the tag corpse; on, the row "corpse" is supplied and the
// value is read through peek; off, neither. The feature sets no hook, so the
// features it reads are the same with it off.
func TestCorpseEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "corpse" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureCorpseCasts || entry.wire == nil || !slices.Equal(entry.tags, []string{"corpse"}) {
		t.Fatalf("the table holds %+v for corpse, want the CorpseCasts feature with a wire and the tag corpse", entry)
	}
	on := corpseRig(t, botclient.FeatureCombat, botclient.FeatureSpoil, botclient.FeaturePvPGuards, botclient.FeatureCorpseCasts)
	if peek[*corpse.Corpse](on.b, "corpse") == nil {
		t.Fatal("the persona names corpse and the brain holds none")
	}
	if peek[*spoil.Spoil](on.b, "spoil") == nil || peek[*pvp.Pvp](on.b, "pvp") == nil {
		t.Fatal("the features the corpse reads are not wired before it")
	}
	if _, ok := on.b.rules.play["corpse"]; !ok {
		t.Error("no row corpse is supplied")
	}

	off := corpseRig(t, botclient.FeatureCombat, botclient.FeatureSpoil, botclient.FeaturePvPGuards)
	if peek[*corpse.Corpse](off.b, "corpse") != nil {
		t.Error("a brain whose set lacks corpse holds one")
	}
	if _, ok := off.b.rules.play["corpse"]; ok {
		t.Error("the row corpse is supplied with the feature off")
	}
}

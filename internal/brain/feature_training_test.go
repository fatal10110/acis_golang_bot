package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/training"
)

// TestTrainingEntry holds the entry to its form: the feature Training at the place
// training with the tag training; on, the row "train", the handler of the trainer's
// page and lists, the handlers of the bot's own warp and of the two derived events
// it takes, the sent hook and a named town errand are supplied; off, none of them
// is. The hook it reads, the party's Held, is nil until party sets it.
func TestTrainingEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "training" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureTraining || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"training"}) {
		t.Fatalf("the table holds %+v for training, want the Training feature, no always part, a wire and the tag training", entry)
	}
	places := []string{"errand", "orders", "training"}
	on := placesRig(t, places, botclient.FeatureTraining)
	tr := peek[*training.Training](on.b, "training")
	if tr == nil {
		t.Fatal("the persona names training and the brain holds none")
	}
	if tr.Hooks().Held != nil {
		t.Error("the party's hook is set before party lands")
	}
	if _, ok := on.b.rules.play["train"]; !ok {
		t.Error("no row train is supplied")
	}
	for _, name := range []string{"train", "trainWarp", "booksBought", "trainClassChanged"} {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("the handler %q is not registered", name)
		}
	}
	if _, ok := on.b.sends.hooks["trainSent"]; !ok {
		t.Error("the sent hook trainSent is not supplied")
	}
	if len(on.b.errands) != 1 || on.b.errands[0].Name() != "train" || !on.b.errands[0].Town() {
		t.Fatalf("the errand list holds %v, want the trainer as a town errand", on.b.errands)
	}
	if on.b.statusErrandName() != "" {
		t.Error("the status names an idle trainer errand")
	}
	// The derived events and the bot's own warp reach the handlers.
	on.b.emit(facts.BookBought{}, t0)
	on.b.emit(facts.ClassChanged{}, t0)
	on.b.emit(facts.OwnWarp{}, t0)

	off := placesRig(t, places, botclient.FeatureCombat)
	if peek[*training.Training](off.b, "training") != nil || len(off.b.errands) != 0 {
		t.Error("a brain whose set lacks training holds one")
	}
	if _, ok := off.b.rules.play["train"]; ok {
		t.Error("a row train is supplied with the feature off")
	}
	for _, name := range []string{"train", "trainWarp", "booksBought", "trainClassChanged"} {
		if _, ok := off.b.lists.handlers[name]; ok {
			t.Errorf("the handler %q is registered with the feature off", name)
		}
	}
	// With no handler registered the derived events are dropped.
	off.b.emit(facts.BookBought{}, t0)
	off.b.emit(facts.ClassChanged{}, t0)
}

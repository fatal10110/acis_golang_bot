package brain

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/outcome"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
)

// recordRig is a brain with the outcome and the use meter alone, as every brain
// holds them.
func recordRig(t *testing.T) *Brain {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Persona = personaOf(botclient.FeatureDeath)
	var table []featureEntry
	for _, e := range features() {
		if e.place == "outcome" || e.place == "usemeter" {
			if e.feature != 0 || e.always != nil || e.wire == nil {
				t.Fatalf("the entry of %s is %+v, want a wire, no feature and no always part", e.place, e)
			}
			table = append(table, e)
		}
	}
	if len(table) != 2 {
		t.Fatalf("the table holds %d entries for outcome and usemeter, want 2", len(table))
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	return newBrain(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg, layered(table))
}

// TestOutcomeAndUsemeterEntries holds the two entries to their form: both are
// wired for a persona that names no feature, the names of the event lists they
// own are registered, and the usemeter sets the outcome's hook.
func TestOutcomeAndUsemeterEntries(t *testing.T) {
	b := recordRig(t)
	o, m := peek[*outcome.Outcome](b, "outcome"), peek[*usemeter.Meter](b, "usemeter")
	if o == nil || m == nil || o.Hooks() == nil || m.Hooks() == nil {
		t.Fatal("the outcome or the use meter was not wired for a persona that names none of its features")
	}
	for _, name := range []string{"stay", "stayDeath", "stayPause", "meter", "meterInventory", "fightMeter"} {
		if _, ok := b.lists.handlers[name]; !ok {
			t.Errorf("handler %q is not registered", name)
		}
	}
	if o.Hooks().Fought == nil {
		t.Error("the use meter did not set the outcome's Fought")
	}
}

// TestMeterThroughTheKernel plays a fight through the lists: the time in
// combat is counted by the meter and read through the outcome's hook, and time
// out of combat is not.
func TestMeterThroughTheKernel(t *testing.T) {
	b := recordRig(t)
	o, m := peek[*outcome.Outcome](b, "outcome"), peek[*usemeter.Meter](b, "usemeter")
	step := func(d time.Duration, ev botclient.Event) {
		t.Helper()
		if err := b.events([]botclient.Event{ev}, t0.Add(d)); err != nil {
			t.Fatal(err)
		}
	}
	step(0, botclient.AutoAttackStart{ObjectID: self})
	step(2*time.Minute, botclient.StatusUpdate{ObjectID: self, Set: botclient.StatusHP, HP: 1})
	step(2*time.Minute, botclient.AutoAttackStop{ObjectID: self})
	step(10*time.Minute, botclient.StatusUpdate{ObjectID: self, Set: botclient.StatusHP, HP: 1})
	if got := m.Fought(); got != 2 {
		t.Errorf("Fought %v, want the 2 minutes in combat", got)
	}
	if got := o.Hooks().Fought(); got != 2 {
		t.Errorf("the outcome's Fought %v, want 2", got)
	}
}

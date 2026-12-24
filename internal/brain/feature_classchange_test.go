package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/classchange"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// classRig is a brain with the class change, and a stand-in for the trainer
// that handles the derived event the way training's trainClassChanged will:
// changed counts what it saw. The stand-in is the entry of the place training.
func classRig(t *testing.T, changed *int, fs ...botclient.Feature) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	for _, f := range fs {
		cfg.Persona.Features |= 1 << f
	}
	cfg.Persona.ClassChange = botclient.ClassChangePolicy{Masters: []int32{botclient.ClassMaster}, Reach: 3000, RetryAfter: time.Minute}
	cfg.Persona.Features |= 1 << botclient.FeatureTraining
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains([]string{"errand", "orders", "classchange"}, e.place) {
			table = append(table, e)
		}
	}
	table = append(table, featureEntry{place: "training", feature: botclient.FeatureTraining, wire: func(b *Brain) {
		handleKind(b, "trainClassChanged", func(facts.ClassChanged, time.Time) { *changed++ })
	}})
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r
}

// TestClassChangeEntry holds the entry to its form: the feature ClassChange at
// the place classchange with the tag classchange; on, the row "classchange", the
// handler of the master's page, the sent hook and a named town errand are
// supplied; off, none of them is. The hook it reads, the olympiad's NobleDue, is
// nil in a set without the olympiad, which sets it (feature_olympiad_test.go).
func TestClassChangeEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "classchange" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureClassChange || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"classchange"}) {
		t.Fatalf("the table holds %+v for classchange, want the ClassChange feature, no always part, a wire and the tag classchange", entry)
	}
	var seen int
	on := classRig(t, &seen, botclient.FeatureClassChange)
	c := peek[*classchange.ClassChange](on.b, "classchange")
	if c == nil {
		t.Fatal("the persona names classchange and the brain holds none")
	}
	if c.Hooks().NobleDue != nil {
		t.Error("the olympiad's hook is set in a set without the olympiad")
	}
	if _, ok := on.b.rules.play["classchange"]; !ok {
		t.Error("no row classchange is supplied")
	}
	for _, name := range []string{"classPage"} {
		if _, ok := on.b.lists.handlers[name]; !ok {
			t.Errorf("the handler %q is not registered", name)
		}
	}
	if _, ok := on.b.sends.hooks["classSent"]; !ok {
		t.Error("the sent hook classSent is not supplied")
	}
	if len(on.b.errands) != 1 || on.b.errands[0].Name() != "classchange" || !on.b.errands[0].Town() {
		t.Fatalf("the errand list holds %v, want the class change as a town errand", on.b.errands)
	}

	off := classRig(t, &seen, botclient.FeatureCombat)
	if peek[*classchange.ClassChange](off.b, "classchange") != nil || len(off.b.errands) != 0 {
		t.Error("a brain whose set lacks classchange holds one")
	}
	if _, ok := off.b.rules.play["classchange"]; ok {
		t.Error("a row classchange is supplied with the feature off")
	}
}

// TestClassChangeEmitsTheDerivedEvent holds the class change's end: the new class
// in UserInfo, seen by the rule, emits facts.ClassChanged once, which the
// trainer's handler takes; the visit is over and the errand fact says so. With
// no handler registered (training off) the emit is harmless.
func TestClassChangeEmitsTheDerivedEvent(t *testing.T) {
	var seen int
	r := classRig(t, &seen, botclient.FeatureClassChange)
	r.b.world.Apply(botclient.UserInfo{ObjectID: self, ClassID: 10, BaseClass: 10, Level: 20, HP: 10, MaxHP: 10}, t0)
	r.b.world.Apply(botclient.NPCInfo{ObjectID: 0x20000050, NPCID: botclient.ClassMaster, Pos: botclient.Point{X: 100}}, t0)
	r.b.built.Race.Professions = map[int32]int32{10: 15}
	c := peek[*classchange.ClassChange](r.b, "classchange")
	if _, ok := c.Rule(t0); !ok || !r.b.errandFact().Active || r.b.errandFact().Name != "classchange" || !r.b.errandFact().Town {
		t.Fatalf("no visit under way: fact %+v", r.b.errandFact())
	}
	if seen != 0 {
		t.Fatal("the trainer was told before the class changed")
	}
	r.b.world.Self.ClassID = 15
	c.Rule(t0.Add(time.Second))
	if seen != 1 || c.Active() || r.b.errandFact().Active {
		t.Errorf("trainer told %d times, active %v, fact %+v, want once and the visit over", seen, c.Active(), r.b.errandFact())
	}
	// With no trainer (training off) the emit finds an empty list.
	bare := placesRig(t, []string{"errand", "orders", "classchange"}, botclient.FeatureClassChange)
	bare.b.emit(facts.ClassChanged{}, t0)
}

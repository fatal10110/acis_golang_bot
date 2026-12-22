package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/status"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// statusRig is a brain with the entries of the places, a panel link and the
// persona that names fs.
func statusRig(t *testing.T, places []string, fs ...botclient.Feature) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Persona = personaOf(fs...)
	cfg.AttachLink()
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

// TestStatusEntry holds the entry to its form: the place status with the tag
// status, no feature and no always part, so every brain wires it; it supplies
// the start's forced publish and the publish after each decision, which is the
// last of the calls after the rules, and a feature below reads its value
// through peek.
func TestStatusEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "status" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != 0 || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"status"}) {
		t.Fatalf("the table holds %+v for status, want no feature, no always part, a wire and the tag status", entry)
	}

	// A persona that names nothing: the package is wired, and the brain holds
	// the walker of no feature.
	r := statusRig(t, []string{"status"})
	if peek[*status.Status](r.b, "status") == nil || len(r.b.starts) != 1 || r.b.rules.afters["publishStatus"] == nil {
		t.Fatal("the status is not wired for a persona that names no feature")
	}
	if r.b.kernelValues().walker != nil {
		t.Error("the status built a walker of its own")
	}
	r.b.Start(t0)
	if st := r.b.cfg.Link().Board().Load(); st.State != botclient.StateOnline || !st.At.Equal(t0) {
		t.Errorf("the start published %v at %v, want online at the start", st.State, st.At)
	}
}

// TestStatusPublishesAfterTheDecision holds the call after the rules: the rule
// that held is the snapshot's, once a second.
func TestStatusPublishesAfterTheDecision(t *testing.T) {
	r := statusRig(t, []string{"status"})
	r.b.Start(t0)
	r.b.rules.afters["publishStatus"]("rest", botclient.Action{}, t0.Add(500*time.Millisecond))
	if got := r.b.cfg.Link().Board().Load().Rule; got != "" {
		t.Errorf("rule %q published within a second of the start", got)
	}
	r.b.rules.afters["publishStatus"]("rest", botclient.Action{}, t0.Add(time.Second))
	if got := r.b.cfg.Link().Board().Load().Rule; got != "rest" {
		t.Errorf("rule %q a second after the start, want rest", got)
	}
}

// TestStatusWiresSpotsNearestTown holds the hook status owns: spots find the
// nearest town through it, and none without spots.
func TestStatusWiresSpotsNearestTown(t *testing.T) {
	on := statusRig(t, []string{"spots", "status"}, botclient.FeatureSpots)
	if h := peek[*spots.Spots](on.b, "spots").Hooks(); h == nil || h.NearestTown == nil {
		t.Error("spots' NearestTown is not set")
	}
	off := statusRig(t, []string{"status"})
	if peek[*spots.Spots](off.b, "spots") != nil {
		t.Error("spots built for a persona that does not name them")
	}
}

// TestStatusStaysIsTheKernels holds the stays set status takes from the kernel:
// the decision of a row that stays is the errand it publishes, one that does not
// is none.
func TestStatusStaysIsTheKernels(t *testing.T) {
	r := statusRig(t, []string{"status"})
	r.b.Start(t0)
	for i, tt := range []struct{ rule, errand string }{{"gear", "gear"}, {"farm", ""}, {"signs", "signs"}} {
		r.b.rules.afters["publishStatus"](tt.rule, botclient.Action{}, t0.Add(time.Duration(i+1)*time.Second))
		if got := r.b.cfg.Link().Board().Load().Errand; got != tt.errand {
			t.Errorf("after %q the errand is %q, want %q", tt.rule, got, tt.errand)
		}
	}
}

// TestStatusStartPublishesTheBuild holds the build fact at the session's start:
// the forced snapshot shows the role the persona plays, not the fact's zero
// value, as the brain published it before the starts ran.
func TestStatusStartPublishesTheBuild(t *testing.T) {
	r := statusRig(t, []string{"status"})
	r.b.cfg.Persona.Role = botclient.RoleSupport
	r.b.Start(t0)
	if bd := r.b.cfg.Link().Board().Load().Build; bd == nil || bd.Role != botclient.RoleSupport {
		t.Errorf("the start published build %+v, want the support role's", bd)
	}
}

// TestStatusWalkIsTheKernelsWalker holds the walker's failure the snapshot
// shows: the kernel's own walker, which a feature below built, and none when no
// feature built one (status builds none).
func TestStatusWalkIsTheKernelsWalker(t *testing.T) {
	r := statusRig(t, []string{"spots", "status"}, botclient.FeatureSpots)
	r.b.Start(t0)
	wk := r.b.kernelValues().walker
	if wk == nil {
		t.Fatal("spots built no walker")
	}
	// A brain with no navigation: every walk ends unreachable.
	if _, st := wk.GoTo(botclient.Point{X: 5000}, 100, walk.Place, t0); st != walk.Unreachable {
		t.Fatalf("the walk is %v, want unreachable", st)
	}
	r.b.rules.afters["publishStatus"]("farm", botclient.Action{}, t0.Add(time.Second))
	if got := r.b.cfg.Link().Board().Load().Walk; got == "" || got != wk.Failed() {
		t.Errorf("the snapshot's walk %q, want the walker's %q", got, wk.Failed())
	}

	none := statusRig(t, []string{"status"})
	none.b.Start(t0)
	none.b.rules.afters["publishStatus"]("farm", botclient.Action{}, t0.Add(time.Second))
	if got := none.b.cfg.Link().Board().Load().Walk; got != "" {
		t.Errorf("walk %q with no walker, want none", got)
	}
}

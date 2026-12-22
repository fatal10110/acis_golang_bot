package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/farming"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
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

// stubPlace holds the bot at a spot it arrived at, and counts the times the
// farming gave the spot up.
type stubPlace struct{ moved int }

func (*stubPlace) Farm() spots.Farm        { return spots.Farm{Held: true, Arrived: true} }
func (*stubPlace) Spot(int) *datapack.Spot { return &datapack.Spot{} }
func (p *stubPlace) MoveOn(time.Time, time.Duration) {
	p.moved++
}

// TestFarmingHooksEndTheIdleStretch holds what spots' Left and Arrived do to the
// farming's idle stretch, over a spot with no monster: after either the stretch
// begins again at the next decision, so a decision past Idle moves the bot on
// only without it; and the value a hook held before still runs, once.
func TestFarmingHooksEndTheIdleStretch(t *testing.T) {
	const idle = time.Minute
	for _, tt := range []struct {
		name  string
		hook  func(h *spots.Hooks)
		moved int
	}{
		{name: "no signal: the stretch runs on", hook: func(*spots.Hooks) {}, moved: 1},
		{name: "left", hook: func(h *spots.Hooks) { h.Left() }},
		{name: "arrived", hook: func(h *spots.Hooks) { h.Arrived() }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
			persona := &botclient.Persona{}
			persona.Spots.Idle = idle
			place := &stubPlace{}
			f := farming.New(farming.Deps{World: w, Persona: persona, Place: place, Combat: combat.New(combat.Deps{World: w, Persona: persona})})
			var h spots.Hooks
			var leftN, arrivedN int
			h.Left, h.Arrived = func() { leftN++ }, func() { arrivedN++ }
			hookSpots(&h, f)

			f.Rule(t0)
			f.Rule(t0.Add(25 * time.Second))
			f.Rule(t0.Add(50 * time.Second))
			tt.hook(&h)
			f.Rule(t0.Add(idle + time.Second))
			if place.moved != tt.moved {
				t.Fatalf("the spot was given up %d times, want %d", place.moved, tt.moved)
			}
			if wantL, wantA := b2i(tt.name == "left"), b2i(tt.name == "arrived"); leftN != wantL || arrivedN != wantA {
				t.Fatalf("the hooks held before ran %d and %d times, want %d and %d", leftN, arrivedN, wantL, wantA)
			}
		})
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

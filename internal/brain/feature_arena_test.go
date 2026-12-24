package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/arena"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

// TestArenaEntry holds the entry to its form: the feature Arena at the place arena with the tag
// arena and a wire (no always part); on, the rows "arena", "arena leave" and "arena fight", the
// handler "arenaWarp", the errand "arena" (no town errand, no visit) and the hooks it owns of pvp
// and the party are set; off, none of them is.
func TestArenaEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "arena" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeatureArena || entry.always != nil || entry.wire == nil || !slices.Equal(entry.tags, []string{"arena"}) {
		t.Fatalf("the table holds %+v for arena, want the Arena feature, no always part, a wire and the tag arena", entry)
	}
	rows := []string{"arena", "arena leave", "arena fight"}
	on := placesRig(t, everyPlace(), namesAll(t)...)
	a := peek[*arena.Arena](on.b, "arena")
	if a == nil {
		t.Fatal("the persona names arena and the brain holds none")
	}
	for _, name := range rows {
		if _, ok := on.b.rules.play[name]; !ok {
			t.Errorf("no row %q is supplied", name)
		}
	}
	if _, ok := on.b.lists.handlers["arenaWarp"]; !ok {
		t.Error("no handler arenaWarp")
	}
	i := slices.IndexFunc(on.b.errands, func(e errand.Errand) bool { return e.Name() == arena.ErrandName })
	if i < 0 {
		t.Fatal("the errand \"arena\" is not in the kernel's list")
	}
	if e := on.b.errands[i]; e.Active() || e.Town() || len(e.Visits()) != 0 {
		t.Errorf("the arena errand at rest is active=%v town=%v visits=%d, want none", e.Active(), e.Town(), len(e.Visits()))
	}
	ph, pa := peek[*pvp.Pvp](on.b, "pvp").Hooks(), peek[*party.Party](on.b, "party").Hooks()
	if ph.ArenaActive == nil || ph.ArenaEnd == nil || ph.ArenaDied == nil || pa.ArenaTrip == nil {
		t.Errorf("a hook of the arena is not set: %v %v %v %v", ph.ArenaActive != nil, ph.ArenaEnd != nil, ph.ArenaDied != nil, pa.ArenaTrip != nil)
	}
	if ph.ArenaActive() || pa.ArenaTrip() {
		t.Error("an arena trip is under way before the first rule ran")
	}

	off := placesRig(t, everyPlace(), namesAll(t, botclient.FeatureArena)...)
	if peek[*arena.Arena](off.b, "arena") != nil {
		t.Error("a brain whose set lacks arena holds one")
	}
	for _, name := range rows {
		if _, ok := off.b.rules.play[name]; ok {
			t.Errorf("the row %q is supplied with the feature off", name)
		}
	}
	if _, ok := off.b.lists.handlers["arenaWarp"]; ok {
		t.Error("the handler arenaWarp is supplied with the feature off")
	}
	if slices.ContainsFunc(off.b.errands, func(e errand.Errand) bool { return e.Name() == arena.ErrandName }) {
		t.Error("the arena errand is listed with the feature off")
	}
	ph, pa = peek[*pvp.Pvp](off.b, "pvp").Hooks(), peek[*party.Party](off.b, "party").Hooks()
	if ph.ArenaActive != nil || ph.ArenaEnd != nil || ph.ArenaDied != nil || pa.ArenaTrip != nil {
		t.Error("a hook of the arena is set with the feature off")
	}
}

// TestSupportsTheArenaAndTheSiege: the brain no longer lacks the arena or the siege, which kept
// DefaultPersona from being accepted. The persona still names features no entry has (the valuables
// and the ones around the workshop: other lanes'), so Supports still refuses it, and for none of the
// two.
func TestSupportsTheArenaAndTheSiege(t *testing.T) {
	have := map[botclient.Feature]bool{}
	for _, e := range features() {
		have[e.feature] = true
	}
	for _, f := range []botclient.Feature{botclient.FeatureArena, botclient.FeatureSiege} {
		if !have[f] {
			t.Errorf("the table has no entry for %v", f)
		}
		if err := Supports(botclient.Persona{Features: 1 << f}); err != nil {
			t.Errorf("Supports(%v alone) = %v, want nil", f, err)
		}
	}
	p := botclient.DefaultPersona()
	if !p.Has(botclient.FeatureArena) || !p.Has(botclient.FeatureSiege) {
		t.Fatal("DefaultPersona does not name the arena and the siege")
	}
	for _, f := range namedFeatures(p.Features) {
		if !have[f] && (f == botclient.FeatureArena || f == botclient.FeatureSiege) {
			t.Errorf("DefaultPersona names %v, which the brain lacks", f)
		}
	}
}

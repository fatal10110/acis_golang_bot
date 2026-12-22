package brain

import (
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// The values of a feature entry (docs/new-brain.md, "The feature table is
// open by file"): its always part and its wire act on one value of one brain,
// a lower layer's value is read by peek, and what an always part supplies is
// its own feature's.

// spotsValue is a feature value of a test: it counts its stops.
type spotsValue struct{ stops int }

func newTableBrain(t *testing.T, persona botclient.Persona, table ...featureEntry) *Brain {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Persona = persona
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	return newBrain(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg, layered(table))
}

// TestFeatureTableNamedFeatureWithBothParts is a named feature that has an
// always part and a wire: the always part runs first, both act on one value,
// two brains do not share it, a feature above reads it, and its stop runs
// once.
func TestFeatureTableNamedFeatureWithBothParts(t *testing.T) {
	var log []string
	var tr ruleTrace
	var seen *spotsValue
	var restSaw *spotsValue
	table := func() []featureEntry {
		return []featureEntry{
			{place: "spots", feature: botclient.FeatureSpots, always: func(b *Brain) {
				log = append(log, "spots always")
				v := valueOf(b, "spots", func() *spotsValue { return &spotsValue{} })
				b.supplyStop(botclient.FeatureSpots, "spot", func() { v.stops++ })
			}, wire: func(b *Brain) {
				log = append(log, "spots wire")
				v := valueOf(b, "spots", func() *spotsValue { t.Error("the wire built a second value"); return nil })
				if seen != nil && seen != v {
					t.Error("another brain's value was shared")
				}
				seen = v
				b.supplyRule(botclient.FeatureSpots, "spot", tr.row("spot", false, botclient.Action{}))
			}},
			{place: "rest", feature: botclient.FeatureRest, wire: func(b *Brain) {
				restSaw = peek[*spotsValue](b, "spots")
			}},
		}
	}
	b := newTableBrain(t, personaOf(botclient.FeatureSpots, botclient.FeatureRest), table()...)
	if !slices.Equal(log, []string{"spots always", "spots wire"}) {
		t.Errorf("calls = %v, want the always part, then the wire", log)
	}
	if seen == nil || restSaw != seen {
		t.Errorf("the value of the wire %p and what a higher layer read %p differ", seen, restSaw)
	}
	b.decide(t0)
	b.finish()
	if seen.stops != 1 {
		t.Errorf("the stop ran %d times, want once", seen.stops)
	}
	if !slices.Equal(tr.steps, []string{"spot"}) {
		t.Errorf("rows run = %v, want the wire's spot row", tr.steps)
	}
	// A second brain of the same table builds its own value.
	first := seen
	seen = nil
	other := newTableBrain(t, personaOf(botclient.FeatureSpots, botclient.FeatureRest), table()...)
	if seen == nil || seen == first {
		t.Error("two brains share a value")
	}
	other.finish()
	if first.stops != 1 {
		t.Errorf("the other brain's stop ran the first's: %d", first.stops)
	}
	// With spots off, its always part still built a value, and the stop is still
	// supplied; a feature above sees no value of a feature that is off.
	seen, restSaw, log = nil, nil, nil
	off := newTableBrain(t, personaOf(botclient.FeatureRest), table()...)
	if !slices.Equal(log, []string{"spots always"}) {
		t.Errorf("calls with spots off = %v, want the always part only", log)
	}
	if restSaw != nil {
		t.Errorf("a feature that is off has a value to others: %p", restSaw)
	}
	off.finish()
}

// TestFeatureTablePeek: a feature that is on has its value read whether or
// not its entry has a wire, and a place that cannot be read panics rather
// than read as a feature that is off.
func TestFeatureTablePeek(t *testing.T) {
	var saw *spotsValue
	newTableBrain(t, personaOf(botclient.FeaturePanelOrders, botclient.FeatureGoal),
		featureEntry{place: "orders", feature: botclient.FeaturePanelOrders, always: func(b *Brain) {
			valueOf(b, "orders", func() *spotsValue { return &spotsValue{} })
		}},
		featureEntry{place: "goal", feature: botclient.FeatureGoal, wire: func(b *Brain) { saw = peek[*spotsValue](b, "orders") }})
	if saw == nil {
		t.Error("the value of a named feature with an always part only reads as off")
	}
	for _, tc := range []struct {
		name  string
		place string
		want  string
	}{
		{"a misspelt place", "spotz", "no place in the layer order"},
		{"a place above the entry", "goal", "not below it"},
		{"its own place", "combat", "not below it"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if s, _ := recover().(string); !strings.Contains(s, tc.want) {
					t.Errorf("panic = %q, want one with %q", s, tc.want)
				}
			}()
			newTableBrain(t, personaOf(botclient.FeatureCombat), featureEntry{
				place: "combat", feature: botclient.FeatureCombat,
				wire: func(b *Brain) { peek[*spotsValue](b, tc.place) },
			})
		})
	}
}

func TestFeatureTableValueOfPanics(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(b *Brain)
		want string
	}{
		{"another place's value", func(b *Brain) { valueOf(b, "rest", func() *spotsValue { return nil }) }, "its own entry"},
		{"another type", func(b *Brain) {
			valueOf(b, "spots", func() *spotsValue { return &spotsValue{} })
			valueOf(b, "spots", func() *facts.Store { return nil })
		}, "not the type asked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if s, _ := recover().(string); !strings.Contains(s, tc.want) {
					t.Errorf("panic = %q, want one with %q", s, tc.want)
				}
			}()
			newTableBrain(t, personaOf(botclient.FeatureSpots), featureEntry{place: "spots", feature: botclient.FeatureSpots, wire: tc.run})
		})
	}
}

// TestFeatureTableAlwaysPartSuppliesItsOwnFeatureOnly: a duels entry cannot
// supply the siege row, for a set that names siege or not.
func TestFeatureTableAlwaysPartSuppliesItsOwnFeatureOnly(t *testing.T) {
	var tr ruleTrace
	for name, persona := range map[string]botclient.Persona{
		"siege off": personaOf(botclient.FeatureCombat),
		"siege on":  personaOf(botclient.FeatureSiege),
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if s, _ := recover().(string); !strings.Contains(s, "always part of duels") {
					t.Errorf("panic = %q, want one about the always part of duels", s)
				}
			}()
			newTableBrain(t, persona, featureEntry{place: "duels", feature: botclient.FeatureDuels, always: func(b *Brain) {
				b.supplyRule(botclient.FeatureSiege, "siege leave", tr.row("siege leave", false, botclient.Action{}))
			}})
		})
	}
	t.Run("a stop", func(t *testing.T) {
		defer func() {
			if s, _ := recover().(string); !strings.Contains(s, "always part of duels") {
				t.Errorf("panic = %q, want one about the always part of duels", s)
			}
		}()
		newTableBrain(t, personaOf(botclient.FeatureSpots), featureEntry{place: "duels", feature: botclient.FeatureDuels, always: func(b *Brain) {
			b.supplyStop(botclient.FeatureSpots, "spot", func() {})
		}})
	})
	t.Run("the store fact", func(t *testing.T) {
		defer func() {
			if s, _ := recover().(string); !strings.Contains(s, "always part of duels") {
				t.Errorf("panic = %q, want one about the always part of duels", s)
			}
		}()
		newTableBrain(t, personaOf(botclient.FeatureDuels), featureEntry{place: "duels", feature: botclient.FeatureDuels, always: func(b *Brain) {
			b.supplyStoreFact(&facts.Store{})
		}})
	})
}

// TestFeatureTableStoreAlwaysPartChoosesTheStoreTable: with the store feature
// off, its always part supplies the fact, so the store table is chosen from
// the moment the store session starts, as the present brain does.
func TestFeatureTableStoreAlwaysPartChoosesTheStoreTable(t *testing.T) {
	for _, active := range []bool{true, false} {
		var tr ruleTrace
		var fact *facts.Store
		b := newTableBrain(t, personaOf(botclient.FeatureCombat),
			featureEntry{place: "orders", feature: botclient.FeaturePanelOrders, always: func(b *Brain) {
				b.supplyRule(botclient.FeaturePanelOrders, "command", tr.row("command", false, botclient.Action{}))
			}},
			featureEntry{place: "store", feature: botclient.FeatureStore, always: func(b *Brain) {
				fact = valueOf(b, "store", func() *facts.Store { return &facts.Store{} })
				b.supplyStoreFact(fact)
				b.supplyStoreRule(botclient.FeatureStore, "store", tr.row("store (store table)", false, botclient.Action{}))
			}})
		fact.Active = active
		b.decide(t0)
		want := []string{"command"}
		if active {
			want = []string{"store (store table)"}
		}
		if !slices.Equal(tr.steps, want) {
			t.Errorf("active=%v: rows run = %v, want %v", active, tr.steps, want)
		}
	}
}

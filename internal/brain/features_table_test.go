package brain

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The feature table's form (docs/new-brain.md, "A feature that is off" and
// "Registration per brain"): an entry per package, in the layer order whatever
// order the files registered them in, and an always part that runs for every
// set. These tests use entries of their own, with real places, so that they
// hold the form of the table and not what a feature registered.

func placed(place string, f botclient.Feature) featureEntry {
	return featureEntry{place: place, feature: f, wire: func(*Brain) {}}
}

func places(table []featureEntry) []string {
	out := make([]string, len(table))
	for i, e := range table {
		out[i] = e.place
	}
	return out
}

// TestFeatureTableLayerOrderIsTheDocs holds layerOrder to the line of
// docs/new-brain.md section 1 it copies, so a package added to one is added
// to the other.
func TestFeatureTableLayerOrderIsTheDocs(t *testing.T) {
	doc, err := os.ReadFile("../../docs/new-brain.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)`(view < walk < .*? < kernel)`").FindSubmatch(doc)
	if m == nil {
		t.Fatal("docs/new-brain.md has no layer order line")
	}
	want := strings.Split(strings.Join(strings.Fields(string(m[1])), " "), " < ")
	if !slices.Equal(layerOrder, want) {
		t.Errorf("layerOrder differs from docs/new-brain.md section 1:\n got %v\nwant %v", layerOrder, want)
	}
	seen := map[string]bool{}
	for _, p := range layerOrder {
		if seen[p] {
			t.Errorf("place %q is twice in layerOrder", p)
		}
		seen[p] = true
	}
}

func TestFeatureTableIsInLayerOrder(t *testing.T) {
	// Registered in the reverse of the layer order, and in an order no file
	// name would give.
	in := []featureEntry{
		placed("siege", botclient.FeatureSiege),
		placed("store", botclient.FeatureStore),
		placed("status", 0),
		placed("combat", botclient.FeatureCombat),
		placed("spots", botclient.FeatureSpots),
	}
	got := places(layered(in))
	if want := []string{"combat", "spots", "status", "store", "siege"}; !slices.Equal(got, want) {
		t.Errorf("table = %v, want %v", got, want)
	}
	if places(in)[0] != "siege" {
		t.Errorf("layered reordered its input: %v", places(in))
	}
}

func TestFeatureTableWiringErrors(t *testing.T) {
	always := func(*Brain) {}
	for _, tc := range []struct {
		name string
		in   []featureEntry
		want string
	}{
		{"a place twice", []featureEntry{placed("spots", botclient.FeatureSpots), placed("spots", botclient.FeatureRest)}, `place "spots" has two entries`},
		{"an unknown place", []featureEntry{placed("hunter", botclient.FeatureSpots)}, `place "hunter" has no place`},
		{"no place", []featureEntry{{feature: botclient.FeatureSpots, wire: func(*Brain) {}}}, `place "" has no place`},
		{"nothing to wire", []featureEntry{{place: "spots", feature: botclient.FeatureSpots}}, `wires nothing`},
		{"an always part with no feature", []featureEntry{{place: "status", always: always}}, `no feature, so no always part`},
		{"a gated place with no feature", []featureEntry{{place: "rest", wire: always}}, `wired for every set`},
		{"an always-on place with a feature", []featureEntry{placed("status", botclient.FeatureDuels)}, `has no feature`},
		{"a feature two entries carry", []featureEntry{placed("combat", botclient.FeatureCombat), placed("rest", botclient.FeatureCombat)}, `both carry combat`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				r := recover()
				if s, _ := r.(string); !strings.Contains(s, tc.want) {
					t.Errorf("panic = %v, want one with %q", r, tc.want)
				}
			}()
			layered(tc.in)
		})
	}
	// Every kind of entry a lane writes passes.
	layered([]featureEntry{
		{place: "orders", feature: botclient.FeaturePanelOrders, always: always},
		{place: "duels", feature: botclient.FeatureDuels, always: always, wire: always},
		placed("outcome", 0),
	})
}

// TestFeatureTableRealTableHolds builds the table the package registered:
// a duplicate or unknown place in a feature_<name>.go file fails here.
func TestFeatureTableRealTableHolds(t *testing.T) {
	table := features()
	for _, e := range table {
		if e.place == "" || len(e.tags) == 0 {
			t.Errorf("entry %+v has no place or no tags", e)
		}
	}
}

func TestFeatureTableNoFeaturePackageIsWiredForEverySet(t *testing.T) {
	var log []string
	table := []featureEntry{
		{place: "status", wire: func(*Brain) { log = append(log, "status") }},
		{place: "combat", feature: botclient.FeatureCombat, wire: func(*Brain) { log = append(log, "combat") }},
	}
	var cfg botclient.BrainConfig
	cfg.Persona = personaOf(botclient.FeatureDeath)
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	newBrain(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg, layered(table))
	if !slices.Equal(log, []string{"status"}) {
		t.Errorf("wired %v, want the package with no feature only", log)
	}
	// And it does not stand for a feature the persona names that the table lacks.
	if err := lacking(&cfg.Persona, table); err == nil {
		t.Error("an entry with no feature covered a named feature")
	}
	var bit0 botclient.Persona
	bit0.Features = 1
	if err := lacking(&bit0, table); err == nil {
		t.Error("an entry with no feature covered the unnamed bit 0")
	}
}

// alwaysRig wires a table whose entries have always parts for a persona that
// names only combat.
func alwaysRig(t *testing.T, log *[]string, table ...featureEntry) *Brain {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Persona = personaOf(botclient.FeatureCombat)
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	return newBrain(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg, layered(table))
}

func TestFeatureTableAlwaysPartRunsForEverySet(t *testing.T) {
	var log []string
	var tr ruleTrace
	note := func(s string) func() { return func() { log = append(log, s) } }
	row := func(name string) rule { return tr.row(name, false, botclient.Action{}) }
	stopped := func(r rule, stop func()) rule { r.stop = stop; return r }
	// Registered against the layer order: siege, store, duels, spots, orders.
	b := alwaysRig(t, &log,
		featureEntry{place: "siege", feature: botclient.FeatureSiege, always: func(b *Brain) {
			b.supplyRule(botclient.FeatureSiege, "siege leave", row("siege leave"))
		}, wire: func(b *Brain) { log = append(log, "siege wired") }},
		featureEntry{place: "store", feature: botclient.FeatureStore, always: func(b *Brain) {
			b.supplyRule(botclient.FeatureStore, "store", stopped(row("store"), note("store stop")))
			b.supplyStoreRule(botclient.FeatureStore, "store", row("store (store table)"))
		}, wire: func(b *Brain) { log = append(log, "store wired") }},
		featureEntry{place: "duels", feature: botclient.FeatureDuels, always: func(b *Brain) {
			b.supplyRule(botclient.FeatureDuels, "duel", row("duel"))
		}},
		featureEntry{place: "spots", feature: botclient.FeatureSpots, always: func(b *Brain) {
			b.supplyStop(botclient.FeatureSpots, "spot", note("spot stop"))
		}, wire: func(b *Brain) { log = append(log, "spots wired") }},
		featureEntry{place: "orders", feature: botclient.FeaturePanelOrders, always: func(b *Brain) {
			b.supplyRule(botclient.FeaturePanelOrders, "command", row("command"))
			b.supplyRule(botclient.FeaturePanelOrders, "stay", row("stay"))
		}},
		featureEntry{place: "combat", feature: botclient.FeatureCombat, wire: func(b *Brain) {
			b.supplyRule(botclient.FeatureCombat, "critical", row("critical"))
		}})
	if len(log) != 0 {
		t.Errorf("the wire of a feature the persona does not name ran: %v", log)
	}
	b.decide(t0)
	want := []string{"command", "critical", "duel", "siege leave", "stay", "store"}
	// The table's order is the play table's: command, critical, duel, siege leave, stay, store.
	if !slices.Equal(tr.steps, want) {
		t.Errorf("rows run = %v, want %v", tr.steps, want)
	}
	b.finish()
	// The stop column is in the table's order: store, then spot.
	if !slices.Equal(log, []string{"store stop", "spot stop"}) {
		t.Errorf("stops ran %v, want store then spot", log)
	}
	if got := rowNames(storeRowTable(b)); !slices.Equal(got, []string{"store"}) {
		t.Errorf("store table = %v, want the always store row", got)
	}
}

func storeRowTable(b *Brain) []tableRow {
	var rows []tableRow
	for _, r := range b.rules.storeRows {
		rows = append(rows, tableRow{name: r.name})
	}
	return rows
}

func TestFeatureTableAlwaysPartKeepsRowsOfAFeatureOffAbsent(t *testing.T) {
	var log []string
	// A row of a feature the persona does not name, supplied outside its
	// always part (here by the wire of a feature that is named), still panics.
	defer func() {
		if s, _ := recover().(string); !strings.Contains(s, "does not name") {
			t.Errorf("panic = %q, want one about the persona", s)
		}
	}()
	alwaysRig(t, &log, featureEntry{place: "combat", feature: botclient.FeatureCombat, wire: func(b *Brain) {
		b.supplyRule(botclient.FeatureDuels, "duel", rule{run: func(time.Time) (botclient.Action, bool) { return botclient.Action{}, false }})
	}})
}

func TestFeatureTableAlwaysPartHoldsRowsAndStopsOnly(t *testing.T) {
	supplied := map[string]func(b *Brain){
		"a call":    func(b *Brain) { b.supplyCall("walkAsked", func(time.Time) {}) },
		"a filter":  func(b *Brain) { b.supplyFilter("karma", func(time.Time) skipSet { return nil }) },
		"an after":  func(b *Brain) { b.supplyAfter("decision", func(string, botclient.Action, time.Time) {}) },
		"a handler": func(b *Brain) { b.handleEvery("any", func(botclient.Event, time.Time) {}) },
		"a hook":    func(b *Brain) { b.supplySentEvery("guardSent", func(botclient.Action, time.Time) {}) },
	}
	for name, supply := range supplied {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if s, _ := recover().(string); !strings.Contains(s, "always part") {
					t.Errorf("panic = %q, want one about the always part", s)
				}
			}()
			var log []string
			alwaysRig(t, &log, featureEntry{place: "duels", feature: botclient.FeatureDuels, always: supply})
		})
	}
}

func TestRulesStopWithoutARow(t *testing.T) {
	stop := func() {}
	for _, tc := range []struct {
		name   string
		supply func(b *Brain)
		want   string
	}{
		{"not a row", func(b *Brain) { b.supplyStop(botclient.FeatureSpots, "nope", stop) }, "not a row"},
		{"another feature's row", func(b *Brain) { b.supplyStop(botclient.FeatureRest, "spot", stop) }, "belongs to"},
		{"no stop", func(b *Brain) { b.supplyStop(botclient.FeatureSpots, "spot", nil) }, "is nil"},
		{"twice", func(b *Brain) {
			b.supplyStop(botclient.FeatureSpots, "spot", stop)
			b.supplyStop(botclient.FeatureSpots, "spot", stop)
		}, "twice"},
		{"a feature the persona does not name", func(b *Brain) { b.supplyStop(botclient.FeatureSpots, "spot", stop) }, "does not name"},
		{"a row with a stop of its own", func(b *Brain) {
			b.supplyStop(botclient.FeatureSpots, "spot", stop)
			b.supplyRule(botclient.FeatureSpots, "spot", rule{run: func(time.Time) (botclient.Action, bool) { return botclient.Action{}, false }, stop: stop})
		}, "stop of its own"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if s, _ := recover().(string); !strings.Contains(s, tc.want) {
					t.Errorf("panic = %q, want one with %q", s, tc.want)
				}
			}()
			// The entry is combat's, which the persona names, so its wire runs
			// and supplies for spots, which it names only in the other cases.
			var cfg botclient.BrainConfig
			cfg.Persona = personaOf(botclient.FeatureSpots, botclient.FeatureCombat)
			if tc.name == "a feature the persona does not name" {
				cfg.Persona = personaOf(botclient.FeatureCombat)
			}
			w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
			newBrain(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg,
				[]featureEntry{{feature: botclient.FeatureCombat, wire: tc.supply}})
		})
	}
}

// TestFeatureTableRegister holds register to appending in call order, which
// layered then orders.
func TestFeatureTableRegister(t *testing.T) {
	defer func(saved []featureEntry) { registered = saved }(registered)
	registered = nil
	register(placed("store", botclient.FeatureStore))
	register(placed("combat", botclient.FeatureCombat))
	if got := places(registered); !slices.Equal(got, []string{"store", "combat"}) {
		t.Errorf("registered %v, want the calls' order", got)
	}
	if got := places(layered(registered)); !slices.Equal(got, []string{"combat", "store"}) {
		t.Errorf("table %v, want the layer order", got)
	}
}

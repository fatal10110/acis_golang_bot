package brain

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// ruleRig is a brain whose features are the stubs of a test: table is
// what newBrain wires, for the persona that names the features of the table.
func ruleRig(t *testing.T, mod func(cfg *botclient.BrainConfig), table ...featureEntry) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Rand = rand.New(rand.NewPCG(1, 2))
	for _, e := range table {
		cfg.Persona.Features |= 1 << e.feature
	}
	if mod != nil {
		mod(&cfg)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, table)
	return r
}

func ruleEntry(f botclient.Feature, wire func(b *Brain)) featureEntry {
	return featureEntry{feature: f, wire: wire}
}

// ruleTrace is what the stubs of a test saw, in order.
type ruleTrace struct{ steps []string }

func (tr *ruleTrace) add(s string) { tr.steps = append(tr.steps, s) }

// row is a play or store row that writes its name to tr and matches or not;
// a matching row sends a.
func (tr *ruleTrace) row(name string, matches bool, a botclient.Action) rule {
	return rule{run: func(time.Time) (botclient.Action, bool) {
		tr.add(name)
		return a, matches
	}}
}

func ruleMove() botclient.Action {
	var a botclient.Action
	a.SetKind(botclient.ActMove)
	a.SetPayload([]byte{9})
	return a
}

func rowNames(rows []tableRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.name
	}
	return out
}

func TestRulesTableIsThePresentOne(t *testing.T) {
	play := rowNames(playTable)
	// botclient.RuleNames merges the present play and store tables, each name
	// once: the store's names are all play names, so it is the play table.
	// The new brain's own rows (NewRuleNames) are not the present brain's.
	own := NewRuleNames()
	port := slices.DeleteFunc(slices.Clone(play), func(n string) bool { return slices.Contains(own, n) })
	if want := botclient.RuleNames(); !slices.Equal(port, want) {
		t.Errorf("rule names differ from the present brain's:\n got %v\nwant %v", play, want)
	}
	if len(port) != 75 || len(play) != 75+len(own) {
		t.Errorf("%d rules, %d of them the port's, want 75 and %d new", len(play), len(port), len(own))
	}
	if got := rowNames(storeTable); !slices.Equal(got, []string{"dead", "prompt", "command", "chat", "handover", "store"}) {
		t.Errorf("store table = %v", got)
	}
	for _, r := range storeTable {
		if !slices.Contains(play, r.name) {
			t.Errorf("store row %q is not a play name", r.name)
		}
	}
	// Rules that follow one another, and rules in an order, as the present
	// tests pin them (row_spoil_test.go, corpse_test.go, party_raise_test.go,
	// servitor_orders_test.go, rules.go's comment).
	next := [][2]string{
		{"outnumbered", "sweep"},
		{"sweep", "corpse"},
		{"heal", "servitor"},
		{"servitor", "raise"},
		{"duel", "olympiad"},
		{"olympiad", "party buff"},
		{"escape", "guard"},
		{"rebuff", "buff reach"},
	}
	for _, p := range next {
		if i, j := slices.Index(play, p[0]), slices.Index(play, p[1]); i < 0 || j != i+1 {
			t.Errorf("%q should come right after %q (at %d and %d)", p[1], p[0], j, i)
		}
	}
	before := [][2]string{{"critical", "escape"}, {"raise", "duel"}, {"store", "assist"}, {"loot", "valuables"}, {"valuables", "store"}, {"spot", "farm"}, {"farm", "goal"}}
	for _, p := range before {
		if i, j := slices.Index(play, p[0]), slices.Index(play, p[1]); i < 0 || j <= i {
			t.Errorf("%q should come before %q (at %d and %d)", p[0], p[1], i, j)
		}
	}
	if play[0] != "dead" || play[len(play)-1] != "idle" {
		t.Errorf("table runs from %q to %q", play[0], play[len(play)-1])
	}
}

func TestRulesSkipLists(t *testing.T) {
	// The flags of the present table (docs/pvp/karma.md; pinned by the present
	// pvp_pk_test.go and party_buffer_test.go).
	karma := []string{
		"challenge", "valuables", "classchange", "train", "gear", "market", "shop", "shadow", "exchange", "dyes",
		"warehouse", "member", "recipe", "workshop", "handover", "supply", "arena", "newbie", "signs", "travel",
	}
	stays := []string{"train", "gear", "market", "shop", "shadow", "exchange", "dyes", "warehouse", "newbie", "signs"}
	if !slices.Equal(karmaRows, karma) {
		t.Errorf("karma rows = %v", karmaRows)
	}
	if !slices.Equal(staysRows, stays) {
		t.Errorf("stays rows = %v", staysRows)
	}
	play := rowNames(playTable)
	for _, set := range []skipSet{karmaRows, staysRows} {
		for _, n := range set {
			if !slices.Contains(play, n) {
				t.Errorf("skipped row %q is not a play row", n)
			}
		}
	}
}

func TestRulesSlotsAreDistinct(t *testing.T) {
	seen := map[string]bool{}
	var all []string
	all = append(all, wakeBefore...)
	for _, s := range beforeFirstRule {
		all = append(all, s.name)
	}
	all = append(all, wakeAfter...)
	for _, n := range all {
		if seen[n] {
			t.Errorf("slot %q listed twice", n)
		}
		seen[n] = true
	}
	// The 18 calls of docs/new-brain.md, 15 ticks (the ground-pile line's
	// among them), the three filters and the trip, and the hand-over's tick
	// (#1658).
	if len(beforeFirstRule) != 20 {
		t.Errorf("%d slots before the first rule, want the 16 calls, 3 filters and the trip", len(beforeFirstRule))
	}
	for _, n := range kernelSlots {
		if !seen[n] {
			t.Errorf("kernel slot %q is in no list", n)
		}
	}
	for _, n := range sentNames {
		if seen[n] {
			t.Errorf("name %q is a slot and a hook", n)
		}
	}
}

func TestRulesSupplyIsChecked(t *testing.T) {
	ok := rule{run: func(time.Time) (botclient.Action, bool) { return botclient.Action{}, false }}
	tests := []struct {
		name string
		do   func(b *Brain)
		want string
	}{
		{"a row for a name not in the table", func(b *Brain) { b.supplyRule(botclient.FeatureDeath, "nothing", ok) }, `"nothing" is not a row of the play table`},
		{"a row of another feature", func(b *Brain) { b.supplyRule(botclient.FeatureCombat, "dead", ok) }, `belongs to death`},
		{"a store row of a play-only name", func(b *Brain) { b.supplyStoreRule(botclient.FeatureCombat, "critical", ok) }, `is not a row of the store table`},
		{"a row supplied twice", func(b *Brain) {
			b.supplyRule(botclient.FeatureDeath, "dead", ok)
			b.supplyRule(botclient.FeatureDeath, "dead", ok)
		}, `supplied twice`},
		{"a row of a feature the persona does not name", func(b *Brain) { b.supplyRule(botclient.FeaturePrompts, "prompt", ok) }, `persona does not name`},
		{"a row with no run", func(b *Brain) { b.supplyRule(botclient.FeatureDeath, "dead", rule{}) }, `has no run`},
		{"a store row with a stop", func(b *Brain) {
			b.supplyStoreRule(botclient.FeatureDeath, "dead", rule{run: ok.run, stop: func() {}})
		}, `has a stop`},
		{"a call not in the list", func(b *Brain) { b.supplyCall("nothing", func(time.Time) {}) }, `call "nothing" is not in the list`},
		{"a filter named as a call", func(b *Brain) { b.supplyCall("bufferStays", func(time.Time) {}) }, `is not in the list`},
		{"a call named as a filter", func(b *Brain) { b.supplyFilter("projectTick", func(time.Time) skipSet { return nil }) }, `is not in the list`},
		{"the kernel's karma filter", func(b *Brain) { b.supplyFilter("karma", func(time.Time) skipSet { return nil }) }, `the kernel's own`},
		{"the kernel's decision", func(b *Brain) { b.supplyAfter("decision", func(string, botclient.Action, time.Time) {}) }, `the kernel's own`},
		{"a call supplied twice", func(b *Brain) {
			b.supplyCall("projectTick", func(time.Time) {})
			b.supplyCall("projectTick", func(time.Time) {})
		}, `supplied twice`},
		{"the store fact twice", func(b *Brain) {
			b.supplyStoreFact(&facts.Store{})
			b.supplyStoreFact(&facts.Store{})
		}, `store fact is supplied twice`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got any
			func() {
				defer func() { got = recover() }()
				ruleRig(t, nil, ruleEntry(botclient.FeatureDeath, tc.do))
			}()
			if msg, _ := got.(string); !strings.Contains(msg, tc.want) {
				t.Fatalf("panic = %v, want one containing %q", got, tc.want)
			}
		})
	}
}

func TestRulesDecide(t *testing.T) {
	hit := ruleMove()
	type rowSpec struct {
		f       botclient.Feature
		name    string
		matches bool
	}
	tests := []struct {
		name    string
		rows    []rowSpec
		mod     func(r *rig)
		filters map[string]skipSet
		store   []rowSpec
		want    string
		ran     []string
	}{
		{
			name: "the first match wins and later rows do not run",
			rows: []rowSpec{{botclient.FeatureDeath, "dead", false}, {botclient.FeatureCombat, "critical", true}, {botclient.FeatureCombat, "heal", true}},
			want: "critical", ran: []string{"dead", "critical"},
		},
		{
			name: "no match is no rule",
			rows: []rowSpec{{botclient.FeatureDeath, "dead", false}, {botclient.FeatureCombat, "critical", false}},
			want: "", ran: []string{"dead", "critical"},
		},
		{
			name: "rows run in the table's order, not the order they were supplied in",
			rows: []rowSpec{{botclient.FeatureIdle, "idle", true}, {botclient.FeatureGoal, "goal", true}, {botclient.FeatureCombat, "heal", false}, {botclient.FeatureDeath, "dead", false}},
			want: "goal", ran: []string{"dead", "heal", "goal"},
		},
		{
			name: "karma skips the karma rows only",
			rows: []rowSpec{{botclient.FeatureTraining, "train", true}, {botclient.FeatureCombat, "heal", false}, {botclient.FeatureSpots, "spot", true}},
			mod:  func(r *rig) { r.b.world.Self.Karma = 5 },
			want: "spot", ran: []string{"heal", "spot"},
		},
		{
			name: "no karma skips nothing",
			rows: []rowSpec{{botclient.FeatureTraining, "train", true}, {botclient.FeatureSpots, "spot", true}},
			want: "train", ran: []string{"train"},
		},
		{
			name:    "a stays filter skips the stays rows and not the other karma ones",
			rows:    []rowSpec{{botclient.FeatureTraining, "train", true}, {botclient.FeatureWorkshop, "workshop", true}, {botclient.FeatureSpots, "spot", true}},
			filters: map[string]skipSet{"bufferStays": staysRows},
			want:    "workshop", ran: []string{"workshop"},
		},
		{
			name:    "the player-town filter skips the same rows",
			rows:    []rowSpec{{botclient.FeatureTraining, "train", true}, {botclient.FeatureSpots, "spot", true}},
			filters: map[string]skipSet{"playerTown": staysRows},
			want:    "spot", ran: []string{"spot"},
		},
		{
			name:  "the store type chooses the store table",
			rows:  []rowSpec{{botclient.FeatureDeath, "dead", false}, {botclient.FeatureCombat, "critical", true}},
			store: []rowSpec{{botclient.FeatureDeath, "dead", false}, {botclient.FeatureStore, "store", true}},
			mod:   func(r *rig) { r.b.world.Self.StoreType = 1 },
			want:  "store", ran: []string{"store-dead", "store-store"},
		},
		{
			name:    "the filters skip no row of the store table",
			rows:    []rowSpec{{botclient.FeatureTrade, "handover", true}},
			store:   []rowSpec{{botclient.FeatureTrade, "handover", true}},
			mod:     func(r *rig) { r.b.world.Self.StoreType, r.b.world.Self.Karma = 1, 5 },
			filters: map[string]skipSet{"bufferStays": staysRows},
			want:    "handover", ran: []string{"store-handover"},
		},
		{
			name:  "the play table plays with no store",
			rows:  []rowSpec{{botclient.FeatureDeath, "dead", false}, {botclient.FeatureCombat, "critical", true}},
			store: []rowSpec{{botclient.FeatureStore, "store", true}},
			want:  "critical", ran: []string{"dead", "critical"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var tr ruleTrace
			byFeature := map[botclient.Feature][]func(b *Brain){}
			var order []botclient.Feature
			add := func(f botclient.Feature, do func(b *Brain)) {
				if _, ok := byFeature[f]; !ok {
					order = append(order, f)
				}
				byFeature[f] = append(byFeature[f], do)
			}
			for _, s := range tc.rows {
				add(s.f, func(b *Brain) { b.supplyRule(s.f, s.name, tr.row(s.name, s.matches, hit)) })
			}
			for _, s := range tc.store {
				add(s.f, func(b *Brain) { b.supplyStoreRule(s.f, s.name, tr.row("store-"+s.name, s.matches, hit)) })
			}
			for name, set := range tc.filters {
				add(botclient.FeatureParty, func(b *Brain) { b.supplyFilter(name, func(time.Time) skipSet { return set }) })
			}
			var table []featureEntry
			for _, f := range order {
				table = append(table, ruleEntry(f, func(b *Brain) {
					for _, do := range byFeature[f] {
						do(b)
					}
				}))
			}
			r := ruleRig(t, nil, table...)
			if tc.mod != nil {
				tc.mod(r)
			}
			name, a := r.b.decide(t0)
			if name != tc.want {
				t.Errorf("rule = %q, want %q", name, tc.want)
			}
			if (name != "") != (a.Kind() == botclient.ActMove) {
				t.Errorf("rule %q, action %v", name, a.Kind())
			}
			if !slices.Equal(tr.steps, tc.ran) {
				t.Errorf("rows run = %v, want %v", tr.steps, tc.ran)
			}
			if r.b.decided != name {
				t.Errorf("decided = %q, want %q", r.b.decided, name)
			}
		})
	}
}

func TestRulesMatchWithNoFrameEndsTheDecision(t *testing.T) {
	var tr ruleTrace
	r := ruleRig(t, nil,
		ruleEntry(botclient.FeatureDeath, func(b *Brain) {
			b.supplyRule(botclient.FeatureDeath, "dead", tr.row("dead", true, botclient.Action{}))
		}),
		ruleEntry(botclient.FeatureIdle, func(b *Brain) {
			b.supplyRule(botclient.FeatureIdle, "idle", tr.row("idle", true, ruleMove()))
		}))
	name, a := r.b.decide(t0)
	if name != "dead" || a.Kind() != botclient.ActHold || !slices.Equal(tr.steps, []string{"dead"}) {
		t.Fatalf("rule %q kind %v ran %v", name, a.Kind(), tr.steps)
	}
}

func TestRulesAFeatureThatIsOffHasNoRows(t *testing.T) {
	var tr ruleTrace
	wire := func(f botclient.Feature, name string) featureEntry {
		return ruleEntry(f, func(b *Brain) { b.supplyRule(f, name, tr.row(name, false, botclient.Action{})) })
	}
	table := []featureEntry{wire(botclient.FeatureDeath, "dead"), wire(botclient.FeatureCombat, "critical"), wire(botclient.FeatureIdle, "idle")}
	var cfg botclient.BrainConfig
	cfg.Persona = personaOf(botclient.FeatureDeath, botclient.FeatureIdle)
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	b := newBrain(w, botclient.NewEvents(8), newRecorder(), newFakeClock(t0), cfg, table)
	b.decide(t0)
	if !slices.Equal(tr.steps, []string{"dead", "idle"}) {
		t.Errorf("rows run = %v, want the rows of the two features the persona names", tr.steps)
	}
}

// TestRulesCallsRunInOrder supplies every call and filter in the reverse of
// the list's order and holds the run to the list's.
func TestRulesCallsRunInOrder(t *testing.T) {
	var tr ruleTrace
	var want []string
	want = append(want, wakeBefore...)
	for _, s := range beforeFirstRule {
		want = append(want, s.name)
	}
	r := ruleRig(t, nil, ruleEntry(botclient.FeatureParty, func(b *Brain) {
		for _, n := range slices.Backward(wakeBefore) {
			b.supplyCall(n, func(time.Time) { tr.add(n) })
		}
		for _, s := range slices.Backward(beforeFirstRule) {
			switch {
			case s.name == "karma":
				want = slices.DeleteFunc(want, func(n string) bool { return n == "karma" })
			case s.filter:
				b.supplyFilter(s.name, func(time.Time) skipSet { tr.add(s.name); return staysRows })
			default:
				b.supplyCall(s.name, func(time.Time) { tr.add(s.name) })
			}
		}
		b.supplyRule(botclient.FeatureParty, "party", rule{run: func(time.Time) (botclient.Action, bool) {
			tr.add("rows")
			return botclient.Action{}, false
		}})
	}))
	r.b.decide(t0)
	i := slices.Index(want, "tripToBotLeader")
	want = append(want[:i+1], "rows")
	if !slices.Equal(tr.steps, want) {
		t.Errorf("order:\n got %v\nwant %v", tr.steps, want)
	}
	// The two orders that matter: the join trip ends before the trip to the
	// leader goes, and the filters are computed before any row.
	at := func(n string) int { return slices.Index(tr.steps, n) }
	if !(at("endJoinTrip") < at("tripToBotLeader") && at("bufferStays") < at("rows") && at("playerTown") < at("rows") && at("bufferStays") < at("tripToBotLeader")) {
		t.Errorf("order broke the verdicts: %v", tr.steps)
	}
}

func TestRulesPlayerTownRunsWhateverTheBufferSays(t *testing.T) {
	var tr ruleTrace
	r := ruleRig(t, nil, ruleEntry(botclient.FeatureParty, func(b *Brain) {
		b.supplyFilter("bufferStays", func(time.Time) skipSet { tr.add("bufferStays"); return staysRows })
		b.supplyFilter("playerTown", func(time.Time) skipSet { tr.add("playerTown"); return nil })
	}))
	r.b.decide(t0)
	if !slices.Equal(tr.steps, []string{"bufferStays", "playerTown"}) {
		t.Errorf("filters run = %v", tr.steps)
	}
}

func TestRulesFiltersAreComputedAfterTheTableAndTheCalls(t *testing.T) {
	var tr ruleTrace
	r := ruleRig(t, nil,
		ruleEntry(botclient.FeatureParty, func(b *Brain) {
			// A call raising karma runs before the karma filter reads it, and one
			// opening a store runs after the table was chosen.
			b.supplyCall("karmaTick", func(time.Time) { b.world.Self.Karma = 1 })
			b.supplyCall("projectTick", func(time.Time) { b.world.Self.StoreType = 1 })
		}),
		ruleEntry(botclient.FeatureTraining, func(b *Brain) { b.supplyRule(botclient.FeatureTraining, "train", tr.row("train", true, ruleMove())) }),
		ruleEntry(botclient.FeatureSpots, func(b *Brain) { b.supplyRule(botclient.FeatureSpots, "spot", tr.row("spot", true, ruleMove())) }),
		ruleEntry(botclient.FeatureStore, func(b *Brain) {
			b.supplyStoreRule(botclient.FeatureStore, "store", tr.row("store", true, ruleMove()))
		}))
	if name, _ := r.b.decide(t0); name != "spot" {
		t.Errorf("rule = %q, want spot: the table is chosen before the calls, the karma read after them", name)
	}
	// The next decision sees the store the call opened.
	if name, _ := r.b.decide(t0); name != "store" {
		t.Errorf("rule = %q, want store", name)
	}
}

func TestRulesStoreFactChoosesTheTable(t *testing.T) {
	var tr ruleTrace
	var fact facts.Store
	r := ruleRig(t, nil,
		ruleEntry(botclient.FeatureCombat, func(b *Brain) {
			b.supplyRule(botclient.FeatureCombat, "critical", tr.row("critical", true, ruleMove()))
		}),
		ruleEntry(botclient.FeatureStore, func(b *Brain) {
			b.supplyStoreFact(&fact)
			b.supplyStoreRule(botclient.FeatureStore, "store", tr.row("store", true, ruleMove()))
		}))
	if name, _ := r.b.decide(t0); name != "critical" {
		t.Errorf("rule = %q, want critical", name)
	}
	fact.Active = true
	if name, _ := r.b.decide(t0); name != "store" {
		t.Errorf("rule = %q, want store", name)
	}
}

func TestRulesAfterCalls(t *testing.T) {
	reg := botmetrics.NewRegistry(botclient.RuleNames()...)
	var tr ruleTrace
	var r *rig
	r = ruleRig(t, func(cfg *botclient.BrainConfig) { cfg.Metrics = reg.NewBot() },
		ruleEntry(botclient.FeatureParty, func(b *Brain) {
			for _, n := range slices.Backward(wakeAfter) {
				if slices.Contains(kernelSlots, n) {
					continue
				}
				b.supplyAfter(n, func(rule string, a botclient.Action, _ time.Time) {
					tr.add(fmt.Sprintf("%s(%s,%v) decided=%q", n, rule, a.Kind(), r.b.decided))
				})
			}
		}),
		ruleEntry(botclient.FeatureTraining, func(b *Brain) { b.supplyRule(botclient.FeatureTraining, "train", tr.row("train", true, ruleMove())) }))
	r.b.decide(t0)
	want := []string{
		"train",
		fmt.Sprintf("entrySettled(train,%v) decided=\"\"", botclient.ActMove),
		fmt.Sprintf("trailRuled(train,%v) decided=\"train\"", botclient.ActMove),
		fmt.Sprintf("standDieCheck(train,%v) decided=\"train\"", botclient.ActMove),
		fmt.Sprintf("publishStatus(train,%v) decided=\"train\"", botclient.ActMove),
	}
	if !slices.Equal(tr.steps, want) {
		t.Errorf("order:\n got %q\nwant %q", tr.steps, want)
	}
	if d := r.b.rules.decision; d != (facts.Decision{Rule: "train", Stays: true}) {
		t.Errorf("decision fact = %+v", d)
	}
	if got := reg.Collect(t0).Rules["train"]; got != 1 {
		t.Errorf("rule counted %d times, want once", got)
	}
	// A decision with no rule publishes none and counts none.
	r.b.rules.playRows = nil
	r.b.decide(t0)
	if d := r.b.rules.decision; d != (facts.Decision{}) {
		t.Errorf("decision fact = %+v, want none", d)
	}
}

// TestRulesStopColumn holds the stop column to the table's order, whatever
// order the features wired in, run when Run ends.
func TestRulesStopColumn(t *testing.T) {
	var log []string
	stop := func(n string) func() { return func() { log = append(log, n) } }
	row := func(f botclient.Feature, name string, stop func()) featureEntry {
		return ruleEntry(f, func(b *Brain) {
			b.supplyRule(f, name, rule{run: func(time.Time) (botclient.Action, bool) { return botclient.Action{}, false }, stop: stop})
		})
	}
	// Wired in the reverse of the table's order: spot, craft, store, rooms.
	r := ruleRig(t, nil,
		row(botclient.FeatureSpots, "spot", stop("spot")),
		row(botclient.FeatureCrafting, "craft", stop("craft")),
		row(botclient.FeatureStore, "store", stop("store")),
		row(botclient.FeaturePartyRooms, "rooms", stop("rooms")),
		row(botclient.FeatureCombat, "critical", nil))
	r.b.finish()
	if want := []string{"rooms", "store", "craft", "spot"}; !slices.Equal(log, want) {
		t.Errorf("stops ran %v, want %v", log, want)
	}
}

func TestRulesStopsBeforeEnds(t *testing.T) {
	var log []string
	r := ruleRig(t, nil, ruleEntry(botclient.FeatureSpots, func(b *Brain) {
		b.supplyRule(botclient.FeatureSpots, "spot", rule{
			run:  func(time.Time) (botclient.Action, bool) { return botclient.Action{}, false },
			stop: func() { log = append(log, "stop") },
		})
		b.ends = append(b.ends, func(time.Time) { log = append(log, "end") })
	}))
	r.b.finish()
	if !slices.Equal(log, []string{"stop", "end"}) {
		t.Errorf("order = %v", log)
	}
}

func TestRulesDecideIsTheWakesDecision(t *testing.T) {
	var tr ruleTrace
	r := ruleRig(t, nil, ruleEntry(botclient.FeatureCombat, func(b *Brain) {
		b.supplyRule(botclient.FeatureCombat, "critical", tr.row("critical", true, ruleMove()))
	}))
	r.b.start(t0)
	if err := r.b.wake(r.b.nextTick); err != nil {
		t.Fatal(err)
	}
	if f := <-r.out.wrote; len(f) != 1 || f[0] != 9 {
		t.Fatalf("frame = %x", f)
	}
	if r.b.decided != "critical" || !slices.Equal(tr.steps, []string{"critical"}) {
		t.Errorf("decided %q, ran %v", r.b.decided, tr.steps)
	}
}

func TestRulesNoFeatureHolds(t *testing.T) {
	r := newRig(t, nil)
	if name, a := r.b.decide(t0); name != "" || a.Kind() != botclient.ActHold {
		t.Errorf("a brain with no rows decided %q %v", name, a.Kind())
	}
}

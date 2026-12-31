package brain

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// declarationFaults holds lists to the declarations of the handlers
// registered in reg: a handler on the list of a kind it does not declare, or
// missing from the list of one it does, is a fault, as is a template name
// that declares kinds, a handler that declares every kind and is no template
// name, a declared kind with no list, and a registered handler no list holds.
// A name in a list that no handler is registered under is a feature that is
// off and no fault. It also reports a lists table that holds a kind twice or
// a name twice in one kind's lists. TestEventsDeclarationsHold runs it over
// the handlers the wired features table registers, so it bites as features
// land.
func declarationFaults(kinds []kindLists, derived []derivedList, reg map[string]eventHandler) []string {
	var faults []string
	fault := func(format string, args ...any) { faults = append(faults, fmt.Sprintf(format, args...)) }
	template := map[string]bool{}
	for _, n := range slices.Concat(kindLists{}.before(), kindLists{}.after()) {
		template[n] = true
	}
	lists := map[reflect.Type]map[string]bool{}
	setOf := func(t reflect.Type, names []string) {
		if _, dup := lists[t]; dup {
			fault("%v has two entries", t)
		}
		set := map[string]bool{}
		for _, n := range names {
			if set[n] {
				fault("%v lists %q twice", t, n)
			}
			set[n] = true
		}
		lists[t] = set
	}
	for _, k := range kinds {
		for _, ev := range k.of {
			setOf(reflect.TypeOf(ev), slices.Concat(k.before(), k.after()))
		}
	}
	for _, d := range derived {
		setOf(reflect.TypeOf(d.of), d.names)
		for _, n := range d.names {
			if template[n] {
				fault("%v lists %q, a name of the template, which runs on botclient events only", reflect.TypeOf(d.of), n)
			}
		}
	}
	names := make([]string, 0, len(reg))
	for n := range reg {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, name := range names {
		h := reg[name]
		switch {
		case h.every && !template[name]:
			fault("%q declares every kind and is no name of the template", name)
			continue
		case h.every:
			continue
		case template[name]:
			fault("%q is in the template, which runs on every kind, and declares kinds", name)
			continue
		case len(h.reads) == 0:
			fault("%q declares no kind and is in no list", name)
			continue
		}
		for t := range h.reads {
			set, ok := lists[t]
			switch {
			case !ok:
				fault("%q declares %v, which has no list", name, t)
			case !set[name]:
				fault("%q is missing from the list of %v, which it declares", name, t)
			}
		}
		for t, set := range lists {
			if _, declared := h.reads[t]; set[name] && !declared {
				fault("%q is on the list of %v, which it does not declare", name, t)
			}
		}
	}
	return faults
}

func TestEventsDeclarationFaults(t *testing.T) {
	kinds := []kindLists{
		{of: []botclient.Event{botclient.Die{}}, dying: []string{"a"}, arm: []string{"b"}},
		{of: []botclient.Event{botclient.Attack{}}, arm: []string{"b"}},
	}
	derived := []derivedList{{of: facts.CastRefused{}, names: []string{"c"}}}
	reads := func(vs ...any) eventHandler {
		h := eventHandler{reads: map[reflect.Type]struct{}{}}
		for _, v := range vs {
			h.reads[reflect.TypeOf(v)] = struct{}{}
		}
		return h
	}
	every := eventHandler{every: true}
	die, attack, refused := botclient.Die{}, botclient.Attack{}, facts.CastRefused{}
	tests := []struct {
		name  string
		reg   map[string]eventHandler
		kinds []kindLists
		// derived, when set, replaces the derived lists of the table.
		derived []derivedList
		want    string
	}{
		{name: "a handler no list holds", reg: map[string]eventHandler{"orphan": {}}, want: `"orphan" declares no kind`},
		{name: "declarations equal the lists", reg: map[string]eventHandler{
			"a": reads(die), "b": reads(die, attack), "c": reads(refused), "meter": every, "stay": every,
		}},
		{name: "a feature that is off is absent", reg: map[string]eventHandler{"b": reads(die, attack)}},
		{name: "on a list of a kind it does not declare", reg: map[string]eventHandler{"b": reads(die)}, want: fmt.Sprintf(`"b" is on the list of %v`, reflect.TypeOf(attack))},
		{name: "missing from the list of a kind it declares", reg: map[string]eventHandler{"a": reads(die, attack)}, want: fmt.Sprintf(`"a" is missing from the list of %v`, reflect.TypeOf(attack))},
		{name: "a kind with no list", reg: map[string]eventHandler{"a": reads(die, botclient.StatusUpdate{})}, want: fmt.Sprintf(`"a" declares %v, which has no list`, reflect.TypeFor[botclient.StatusUpdate]())},
		{name: "a derived list holds a handler that reads another kind", reg: map[string]eventHandler{"c": reads(die)}, want: fmt.Sprintf(`"c" is missing from the list of %v`, reflect.TypeOf(die))},
		{name: "every kind and no template name", reg: map[string]eventHandler{"x": every}, want: `"x" declares every kind and is no name`},
		{name: "a template name with kinds", reg: map[string]eventHandler{"meter": reads(die)}, want: `"meter" is in the template`},
		{
			name: "a template name in a derived list", reg: map[string]eventHandler{}, want: `lists "meter", a name of the template`,
			derived: []derivedList{{of: facts.CastRefused{}, names: []string{"meter"}}},
		},
		{
			name: "a kind twice", reg: map[string]eventHandler{}, want: "has two entries",
			kinds: []kindLists{{of: []botclient.Event{botclient.Die{}}}, {of: []botclient.Event{botclient.Die{}}}},
		},
		{
			name: "a name twice in a kind's lists", reg: map[string]eventHandler{}, want: `lists "a" twice`,
			kinds: []kindLists{{of: []botclient.Event{botclient.Die{}}, dying: []string{"a"}, arm: []string{"a"}}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ks := kinds
			if tc.kinds != nil {
				ks = tc.kinds
			}
			ds := derived
			if tc.derived != nil {
				ds = tc.derived
			}
			got := strings.Join(declarationFaults(ks, ds, tc.reg), "\n")
			switch {
			case tc.want == "" && got != "":
				t.Errorf("faults %q, want none", got)
			case tc.want != "" && !strings.Contains(got, tc.want):
				t.Errorf("faults %q, want one holding %q", got, tc.want)
			}
		})
	}
}

// declared is what a stub feature declares for the names of the lists, read
// off the lists themselves: every for the template's, else the kinds that
// list the name.
func declared() (every map[string]bool, reads map[string][]any) {
	every, reads = map[string]bool{}, map[string][]any{}
	for _, n := range slices.Concat(kindLists{}.before(), kindLists{}.after()) {
		every[n] = true
	}
	for _, k := range eventKinds {
		for _, n := range slices.Concat(k.before(), k.after()) {
			if !every[n] {
				for _, ev := range k.of {
					reads[n] = append(reads[n], ev)
				}
			}
		}
	}
	for _, d := range derivedKinds {
		for _, n := range d.names {
			reads[n] = append(reads[n], d.of)
		}
	}
	return every, reads
}

// stub is a feature that registers a handler for each name it takes; a
// handler writes its name to log, after the behavior its name has, if any.
type stub struct {
	b   *Brain
	log []string
	// behave is the behaviors of names, run after the name is logged.
	behave map[string]func(ev any, now time.Time)
	// deadAt, when set, is what a name logs after its own: the world's Dead flag
	// at the handler, for the names that tell before Apply from after.
	deadAt map[string]bool
}

func (s *stub) wire(names func(name string) bool) func(b *Brain) {
	return func(b *Brain) {
		s.b = b
		every, reads := declared()
		all := slices.Concat(kindLists{}.before(), kindLists{}.after())
		for n := range reads {
			all = append(all, n)
		}
		slices.Sort(all)
		for _, name := range slices.Compact(all) {
			// logoutOrdered is the kernel's own.
			if !names(name) || name == "logoutOrdered" {
				continue
			}
			fn := func(ev any, now time.Time) {
				entry := name
				if s.deadAt[name] {
					entry = fmt.Sprintf("%s(dead=%v)", name, b.world.Self.Dead)
				}
				s.log = append(s.log, entry)
				if f := s.behave[name]; f != nil {
					f(ev, now)
				}
			}
			h := eventHandler{fn: fn, every: every[name], reads: map[reflect.Type]struct{}{}}
			for _, r := range reads[name] {
				h.reads[reflect.TypeOf(r)] = struct{}{}
			}
			b.lists.add(name, h)
		}
	}
}

// newStubRig is a brain whose persona names the features and whose table
// holds one entry for each, wired by the wires given.
func newStubRig(t *testing.T, table []featureEntry, fs ...botclient.Feature) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Rand = rand.New(rand.NewPCG(1, 2))
	cfg.Persona = personaOf(fs...)
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, table)
	return r
}

// oneStub is a brain with one feature that registers every name.
func oneStub(t *testing.T) (*rig, *stub) {
	t.Helper()
	s := &stub{behave: map[string]func(any, time.Time){}, deadAt: map[string]bool{}}
	table := []featureEntry{{feature: botclient.FeatureDeath, wire: s.wire(func(string) bool { return true })}}
	return newStubRig(t, table, botclient.FeatureDeath), s
}

func TestEventsTemplate(t *testing.T) {
	full := kindLists{
		early: []string{"e1"}, dying: []string{"d1"}, marked: []string{"m1"},
		applied: []string{"p1"}, fought: []string{"f1"}, ended: []string{"n1"}, arm: []string{"a1", "a2"},
	}
	tests := []struct {
		name          string
		k             kindLists
		before, after string
	}{
		{
			name:   "the template alone",
			before: "meter walk holdParty enteredDead deathMark",
			after:  "trail penaltyLog pvp fightMeter partyEnd reweighSpot stay",
		},
		{
			name:   "a kind's entries sit in the seven slots",
			k:      full,
			before: "meter walk holdParty e1 enteredDead d1 deathMark m1",
			after:  "trail penaltyLog p1 pvp fightMeter f1 partyEnd n1 reweighSpot stay a1 a2",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := strings.Join(tc.k.before(), " "); got != tc.before {
				t.Errorf("before = %q, want %q", got, tc.before)
			}
			if got := strings.Join(tc.k.after(), " "); got != tc.after {
				t.Errorf("after = %q, want %q", got, tc.after)
			}
		})
	}
	// Twelve names are the template's; the thirteenth, the tail, is the
	// kernel's, run by events once the arms have.
	if n := len(kindLists{}.before()) + len(kindLists{}.after()); n != 12 {
		t.Errorf("the template holds %d names, want 12 and the kernel's tail", n)
	}
}

func TestEventsKindTable(t *testing.T) {
	// The lists table is sound on its own: no kind twice, no name twice in a
	// kind's lists (the same check holds the handlers to their declarations).
	if f := declarationFaults(eventKinds, derivedKinds, nil); len(f) != 0 {
		t.Errorf("the lists table: %s", strings.Join(f, "; "))
	}
	for _, k := range eventKinds {
		if len(k.of) == 0 {
			t.Errorf("a kind entry with no kind: %+v", k)
		}
		if got, want := k.before()[:3], []string{"meter", "walk", "holdParty"}; !slices.Equal(got, want) {
			t.Errorf("%T does not start from the template: %v", k.of[0], got)
		}
	}
}

// Every case names the handlers that run, in order, with World.Apply between
// the before list and the after list at "|".
func TestEventsOrder(t *testing.T) {
	const (
		beforeT = "meter walk holdParty"
		afterT  = "trail penaltyLog pvp fightMeter partyEnd reweighSpot stay"
	)
	tests := []struct {
		name string
		ev   botclient.Event
		want string
	}{
		{
			name: "a kind with no entry runs the template alone",
			ev:   botclient.StatusUpdate{ObjectID: self},
			want: beforeT + " enteredDead deathMark | trail penaltyLog pvp fightMeter partyEnd reweighSpot stay",
		},
		{
			name: "the bot's Die: the death's records before Apply, corpse before spoil after it",
			ev:   botclient.Die{ObjectID: self},
			want: beforeT + " enteredDead karma deathMark deathLog recordDeath stayDeath | " +
				"trail penaltyLog pvp fightMeter partyEnd reweighSpot stay " +
				"earn engaged opened forgetOnce forgetSide servitorDied corpse spoil spotDied storeClose",
		},
		{
			name: "a SystemMessage: castRefused runs where castOutcome emits it",
			ev:   botclient.SystemMessage{ID: 109},
			want: beforeT + " walkAnswer partyLead handover fare craftGive enteredDead deathMark | " +
				"trail penaltyLog pvp fightMeter leader partyEnd invite room reweighSpot stay " +
				"spoil corpse castOutcome castRefused raiseProposed shop warehouse recipe craft crystallize dyeRefused lootRefused " +
				"servitorRefused order workshopOrder signsMessage shadowMessage exchangeMessage",
		},
		{
			name: "the bot's own cast: the own cast's list runs inside the MagicSkillUse list",
			ev:   botclient.MagicSkillUse{CasterID: self, TargetID: 9},
			want: beforeT + " enteredDead deathMark | " + afterT +
				" earn ownCast standCaster onceCast servitorBuffStarted castCool castAt unseen castLanded spoil corpse leaderHit mateHit loot",
		},
		{
			name: "another's cast runs no own cast's list",
			ev:   botclient.MagicSkillUse{CasterID: 9, TargetID: self},
			want: beforeT + " enteredDead deathMark | " + afterT + " earn ownCast leaderHit mateHit loot",
		},
		{
			name: "the bot's own teleport: the own warp's list runs after the loot",
			ev:   botclient.TeleportToLocation{ObjectID: self},
			want: beforeT + " walkAnswer enteredDead partyTrip deathMark | " +
				"trail penaltyLog pvp fightMeter leader partyEnd reweighSpot stay loot ownWarp " +
				"anchor stayPause spotArrived gatekeeperFlag trainWarp arenaWarp siegeWarp supplyWarp tripWarp shopWarp shadowWarp exchangeWarp dyesWarp raisedWarp",
		},
		{
			name: "an InventoryUpdate holds the meter's part, an ItemList does not",
			ev:   botclient.InventoryUpdate{},
			want: beforeT + " meterInventory enteredDead deathMark | " + afterT + " " + strings.Join(inventoryArm, " "),
		},
		{
			name: "the kinds that share the inventory arm share its list",
			ev:   botclient.ItemList{},
			want: beforeT + " enteredDead deathMark | " + afterT + " " + strings.Join(inventoryArm, " "),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, s := oneStub(t)
			// ownCast and ownWarp emit only for the bot's own; castOutcome for a
			// refusal: the handlers a feature owns, written as they decide.
			s.behave["ownCast"] = func(ev any, now time.Time) {
				if e := ev.(botclient.MagicSkillUse); e.CasterID == self {
					r.b.emit(facts.OwnCastAnswered{Use: e}, now)
				}
			}
			s.behave["ownWarp"] = func(ev any, now time.Time) {
				if e := ev.(botclient.TeleportToLocation); e.ObjectID == self {
					r.b.emit(facts.OwnWarp{Pos: e.Pos, Fast: e.Fast}, now)
				}
			}
			s.behave["castOutcome"] = func(ev any, now time.Time) {
				r.b.emit(facts.CastRefused{ID: ev.(botclient.SystemMessage).ID}, now)
			}
			if err := r.b.events([]botclient.Event{tc.ev}, t0); err != nil {
				t.Fatal(err)
			}
			// The first name of the after list is the trail.
			i := slices.Index(s.log, "trail")
			if i < 0 {
				t.Fatalf("log %v holds no trail", s.log)
			}
			got := strings.Join(s.log[:i], " ") + " | " + strings.Join(s.log[i:], " ")
			if got != tc.want {
				t.Errorf("order\n got %s\nwant %s", got, tc.want)
			}
		})
	}
}

func TestEventsAroundApply(t *testing.T) {
	r, s := oneStub(t)
	s.deadAt["deathMark"], s.deadAt["trail"] = true, true
	if err := r.b.events([]botclient.Event{botclient.Die{ObjectID: self}}, t0); err != nil {
		t.Fatal(err)
	}
	var seen []string
	for _, n := range s.log {
		if strings.HasPrefix(n, "deathMark") || strings.HasPrefix(n, "trail") {
			seen = append(seen, n)
		}
	}
	want := []string{"deathMark(dead=false)", "trail(dead=true)"}
	if !slices.Equal(seen, want) {
		t.Errorf("the before list sees the world as it was and the after list as it is: %v, want %v", seen, want)
	}
}

func TestEventsFeatureOff(t *testing.T) {
	var death, spots stub
	named := func(names ...string) func(string) bool {
		return func(n string) bool { return slices.Contains(names, n) }
	}
	table := []featureEntry{
		{feature: botclient.FeatureDeath, wire: death.wire(named("meter", "deathLog", "trail"))},
		{feature: botclient.FeatureSpots, wire: spots.wire(named("walk", "recordDeath", "stay"))},
	}
	tests := []struct {
		name                string
		features            []botclient.Feature
		wantDeath, wantSpot []string
	}{
		{"both on", []botclient.Feature{botclient.FeatureDeath, botclient.FeatureSpots}, []string{"meter", "deathLog", "trail"}, []string{"walk", "recordDeath", "stay"}},
		{"the spots off", []botclient.Feature{botclient.FeatureDeath}, []string{"meter", "deathLog", "trail"}, nil},
		{"the death off", []botclient.Feature{botclient.FeatureSpots}, nil, []string{"walk", "recordDeath", "stay"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			death, spots = stub{}, stub{}
			r := newStubRig(t, table, tc.features...)
			if err := r.b.events([]botclient.Event{botclient.Die{ObjectID: self}}, t0); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(death.log, tc.wantDeath) || !slices.Equal(spots.log, tc.wantSpot) {
				t.Errorf("death ran %v and spots ran %v, want %v and %v", death.log, spots.log, tc.wantDeath, tc.wantSpot)
			}
		})
	}
}

func TestEventsRecord(t *testing.T) {
	t.Run("the record is the zero value at each event of a batch", func(t *testing.T) {
		r, s := oneStub(t)
		var got []bool
		s.behave["meter"] = func(any, time.Time) { got = append(got, r.b.rec.InParty) }
		s.behave["holdParty"] = func(any, time.Time) { r.b.rec.InParty = true }
		batch := []botclient.Event{botclient.StatusUpdate{}, botclient.StatusUpdate{}, botclient.StatusUpdate{}}
		if err := r.b.events(batch, t0); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, []bool{false, false, false}) {
			t.Errorf("the meter read the record's InParty as %v", got)
		}
	})

	t.Run("a derived list shares the record of the event that caused it", func(t *testing.T) {
		r, s := oneStub(t)
		var tripSaw bool
		s.behave["ownWarp"] = func(ev any, now time.Time) {
			r.b.emit(facts.OwnWarp{}, now)
		}
		s.behave["gatekeeperFlag"] = func(any, time.Time) { r.b.rec.Gatekeeper = true }
		s.behave["tripWarp"] = func(any, time.Time) { tripSaw = r.b.rec.Gatekeeper }
		if err := r.b.events([]botclient.Event{botclient.TeleportToLocation{ObjectID: self}}, t0); err != nil {
			t.Fatal(err)
		}
		if !tripSaw {
			t.Error("tripWarp did not read the gatekeeper flag gatekeeperFlag set")
		}
	})

	t.Run("a session's end set in a derived list ends the lists and the batch", func(t *testing.T) {
		r, s := oneStub(t)
		cause := errors.New("ended in a derived list")
		s.behave["ownCast"] = func(ev any, now time.Time) {
			r.b.emit(facts.OwnCastAnswered{Use: ev.(botclient.MagicSkillUse)}, now)
		}
		s.behave["castLanded"] = func(any, time.Time) { r.b.endSession(cause) }
		batch := []botclient.Event{botclient.MagicSkillUse{CasterID: self, TargetID: 9}, botclient.StatusUpdate{}}
		err := r.b.events(batch, t0)
		if !errors.Is(err, cause) {
			t.Fatalf("events = %v, want the cause", err)
		}
		for _, n := range []string{"spoil", "corpse", "leaderHit", "loot"} {
			if slices.Contains(s.log, n) {
				t.Errorf("%s ran after the session's end: %v", n, s.log)
			}
		}
		if got := s.log[len(s.log)-1]; got != "castLanded" {
			t.Errorf("the last handler was %s, want castLanded: %v", got, s.log)
		}
	})

	t.Run("an event no derived list names cannot be emitted", func(t *testing.T) {
		r, _ := oneStub(t)
		defer func() {
			if recover() == nil {
				t.Error("emit of a type with no derived list did not panic")
			}
		}()
		r.b.emit(struct{}{}, t0)
	})

	t.Run("the kernel's own handler takes the logout ordered", func(t *testing.T) {
		r := newRig(t, nil)
		r.b.emit(facts.LogoutOrdered{Commanded: true}, at(time.Second))
		if !r.b.logout.Requested || !r.b.logout.Commanded {
			t.Errorf("logout = %+v, want requested and commanded", r.b.logout)
		}
	})
}

// specState is what the spoil, the corpse and the cast refusal of the stubs
// below keep: the cast in flight, and what each handler read of it.
type specState struct {
	castInFlight                bool
	spoilSawCast, corpseSawCast bool
	marks                       map[int32]bool
	corpseSawMark               bool
}

// specRig is a brain whose spoil, corpse, castOutcome and castRefused are
// stubs that keep specState, over lists exchanged by pair when it is not
// empty: "<kind>:<a>,<b>".
func specRig(t *testing.T, pair string) (*rig, *specState) {
	t.Helper()
	r, s := oneStub(t)
	st := &specState{marks: map[int32]bool{5: true}}
	s.behave["spoil"] = func(ev any, now time.Time) {
		switch e := ev.(type) {
		case botclient.SystemMessage:
			st.spoilSawCast = st.castInFlight
		case botclient.Die:
			// spoilEvent forgets the spoil marks of the dead.
			delete(st.marks, e.ObjectID)
		}
	}
	s.behave["corpse"] = func(ev any, now time.Time) {
		switch e := ev.(type) {
		case botclient.SystemMessage:
			st.corpseSawCast = st.castInFlight
		case botclient.Die:
			st.corpseSawMark = st.marks[e.ObjectID]
		}
	}
	s.behave["castOutcome"] = func(ev any, now time.Time) {
		if st.castInFlight {
			r.b.emit(facts.CastRefused{ID: ev.(botclient.SystemMessage).ID}, now)
		}
	}
	s.behave["castRefused"] = func(any, time.Time) { st.castInFlight = false }
	if pair != "" {
		kind, names, _ := strings.Cut(pair, ":")
		a, b, _ := strings.Cut(names, ",")
		kinds := slices.Clone(eventKinds)
		for i, k := range kinds {
			if reflect.TypeOf(k.of[0]).Name() != kind {
				continue
			}
			arm := slices.Clone(k.arm)
			ia, ib := slices.Index(arm, a), slices.Index(arm, b)
			if ia < 0 || ib < 0 {
				t.Fatalf("%s: %s and %s are not both in the arm: %v", kind, a, b, arm)
			}
			arm[ia], arm[ib] = arm[ib], arm[ia]
			kinds[i].arm = arm
		}
		r.b.lists.resolve(kinds, derivedKinds)
	}
	return r, st
}

// TestEventsOrderProofs holds the three orders of docs/brain-orders.md the
// kernel's lists decide alone: each holds on the lists as declared and
// breaks with its pair exchanged, so the lists carry it.
func TestEventsOrderProofs(t *testing.T) {
	tests := []struct {
		name string
		ev   botclient.Event
		pair string
		// held says whether the order held: what the handler that comes second saw.
		held func(st *specState) bool
	}{
		{"spoil before castRefused", botclient.SystemMessage{ID: 109}, "SystemMessage:spoil,castOutcome", func(st *specState) bool { return st.spoilSawCast }},
		{"corpse before castRefused", botclient.SystemMessage{ID: 109}, "SystemMessage:corpse,castOutcome", func(st *specState) bool { return st.corpseSawCast }},
		{"corpse before spoil on Die", botclient.Die{ObjectID: 5}, "Die:corpse,spoil", func(st *specState) bool { return st.corpseSawMark }},
	}
	for _, tc := range tests {
		for _, exchanged := range []bool{false, true} {
			name := tc.name + ": as declared"
			pair := ""
			if exchanged {
				name, pair = tc.name+": exchanged", tc.pair
			}
			t.Run(name, func(t *testing.T) {
				r, st := specRig(t, pair)
				st.castInFlight = true
				if err := r.b.events([]botclient.Event{tc.ev}, t0); err != nil {
					t.Fatal(err)
				}
				if got := tc.held(st); got == exchanged {
					t.Errorf("the order held = %v with exchanged = %v", got, exchanged)
				}
			})
		}
	}
}

// TestEventsDeclarationsHold holds the lists to the declarations of the
// handlers the brain has: the kernel's own, and every feature's once one is
// wired. With every name registered as the lists declare it, the check passes.
func TestEventsDeclarationsHold(t *testing.T) {
	t.Run("the features the brain has", func(t *testing.T) {
		r := newStubRig(t, features())
		if f := declarationFaults(eventKinds, derivedKinds, r.b.lists.handlers); len(f) != 0 {
			t.Errorf("%s", strings.Join(f, "\n"))
		}
	})
	t.Run("a stub that declares what the lists list", func(t *testing.T) {
		r, _ := oneStub(t)
		if f := declarationFaults(eventKinds, derivedKinds, r.b.lists.handlers); len(f) != 0 {
			t.Errorf("%s", strings.Join(f, "\n"))
		}
	})
}

// TestEventsRegister is how a feature registers its handlers: a template
// handler by handleEvery, one kind's by handleKind, several kinds' by handle.
func TestEventsRegister(t *testing.T) {
	var ran []string
	table := []featureEntry{{feature: botclient.FeatureDeath, wire: func(b *Brain) {
		b.handleEvery("meter", func(botclient.Event, time.Time) { ran = append(ran, "meter") })
		handleKind(b, "recordDeath", func(e botclient.Die, _ time.Time) { ran = append(ran, fmt.Sprint("recordDeath ", e.ObjectID)) })
		b.handle("karma", func(ev any, _ time.Time) { ran = append(ran, fmt.Sprintf("karma %T", ev)) }, botclient.Die{}, botclient.DeleteObject{})
		b.handle("loot", func(ev any, _ time.Time) { ran = append(ran, fmt.Sprintf("loot %T", ev)) },
			botclient.Attack{}, botclient.MagicSkillUse{}, botclient.DropItem{}, botclient.SpawnItem{}, botclient.GetItem{}, botclient.DeleteObject{}, botclient.TeleportToLocation{})
	}}}
	r := newStubRig(t, table, botclient.FeatureDeath)
	if f := declarationFaults(eventKinds, derivedKinds, r.b.lists.handlers); len(f) != 0 {
		t.Fatalf("faults: %s", strings.Join(f, "; "))
	}
	if err := r.b.events([]botclient.Event{botclient.Die{ObjectID: 3}, botclient.GetItem{}, botclient.StatusUpdate{}}, t0); err != nil {
		t.Fatal(err)
	}
	want := []string{"meter", "karma " + reflect.TypeFor[botclient.Die]().String(), "recordDeath 3", "meter", "loot " + reflect.TypeFor[botclient.GetItem]().String(), "meter"}
	if !slices.Equal(ran, want) {
		t.Errorf("ran %v, want %v", ran, want)
	}
	t.Run("a name registered twice panics at construction", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("no panic")
			}
		}()
		table := []featureEntry{{feature: botclient.FeatureDeath, wire: func(b *Brain) {
			b.handleEvery("meter", func(botclient.Event, time.Time) {})
			b.handleEvery("meter", func(botclient.Event, time.Time) {})
		}}}
		newStubRig(t, table, botclient.FeatureDeath)
	})
}

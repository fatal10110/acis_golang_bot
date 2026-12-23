package brain

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/prompts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// fakeErrand is an errand of the feature a later lane writes: the kernel's list
// takes it by its name.
type fakeErrand struct {
	name   string
	active bool
	town   bool
	npc    int32
}

func (f *fakeErrand) Name() string { return f.name }
func (f *fakeErrand) Active() bool { return f.active }
func (f *fakeErrand) Town() bool   { return f.town }
func (f *fakeErrand) Drop()        { f.active = false }
func (f *fakeErrand) Visits() []*errand.Visit {
	if !f.active || f.npc == 0 {
		return nil
	}
	v := errand.NewVisit(f.npc, botclient.Point{})
	return []*errand.Visit{&v}
}

// errandRig is tripRig with the prompts and a persona that joins a party, the
// two readers of the errand fact.
func errandRig(t *testing.T) *rig {
	t.Helper()
	var cfg botclient.BrainConfig
	cfg.Persona = personaOf(botclient.FeatureGatekeeperTrip, botclient.FeatureSpots, botclient.FeaturePrompts, botclient.FeatureParty)
	cfg.Persona.JoinParty = func(*botclient.World, string, time.Time) bool { return true }
	cfg.AttachLink()
	cfg.Travel = tripRig(t).b.cfg.Travel
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains([]string{"spots", "status", "trip", "prompts"}, e.place) {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r
}

// TestErrandFactIsCurrent holds the fact the kernel publishes: it reads the
// errands when asked, so a trip begun by a rule is under way for the next
// reader inside the same decision with no event between, and one the bot's own
// warp ended is gone on the next.
func TestErrandFactIsCurrent(t *testing.T) {
	r := errandRig(t)
	tr := peek[*trip.Trip](r.b, "trip")
	if f := r.b.errandFact(); f.Active || f.Name != "" || f.Town || len(f.Visits) != 0 {
		t.Fatalf("no trip: fact %+v, want none", f)
	}
	tr.Begin(0, botclient.Destination{})
	f := r.b.errandFact()
	if !f.Active || f.Name != "travel" || f.Town || len(f.Visits) != 1 {
		t.Errorf("a trip begun: fact %+v, want active, travel, no town errand, one visit", f)
	}
	if err := r.b.events([]botclient.Event{botclient.TeleportToLocation{ObjectID: self, Pos: botclient.Point{X: 90000}}}, t0); err != nil {
		t.Fatal(err)
	}
	if f := r.b.errandFact(); f.Active {
		t.Errorf("the trip ended by the own warp: fact %+v, want none", f)
	}
}

// TestErrandListOrder holds the list to the order of the party's statusErrand
// whatever the order the features add in, the status's name to the first of the
// errands it names (never the trip's), and the fact's town flag to the errands
// of the town: not while a gatekeeper trip is up.
func TestErrandListOrder(t *testing.T) {
	r := errandRig(t)
	shop := &fakeErrand{name: "shop", town: true, npc: 7}
	train := &fakeErrand{name: "train", town: true, npc: 8}
	r.b.addErrand(shop)
	r.b.addErrand(train)
	var names []string
	for _, e := range r.b.errands {
		names = append(names, e.Name())
	}
	if !slices.Equal(names, []string{"train", "shop", "travel"}) {
		t.Fatalf("list %v, want statusErrand's order with the trip last", names)
	}
	tr := peek[*trip.Trip](r.b, "trip")

	tr.Begin(0, botclient.Destination{})
	if got := r.b.statusErrandName(); got != "" {
		t.Errorf("the trip alone: status errand %q, want none (the status judges the trip)", got)
	}
	if f := r.b.errandFact(); f.Name != "travel" || f.Town {
		t.Errorf("the trip alone: fact %+v, want travel and no town errand", f)
	}

	newbie := &fakeErrand{name: "newbie", npc: 9}
	r.b.addErrand(newbie)
	newbie.active = true
	if got := r.b.statusErrandName(); got != "" {
		t.Errorf("a Newbie visit: status errand %q, want none (counted, not named)", got)
	}
	if f := r.b.errandFact(); !f.Active || f.Name != "newbie" || f.Town || !slices.Contains(f.Visits, newbie.npc) {
		t.Errorf("a Newbie visit under the trip: fact %+v, want active, newbie, its visit", f)
	}
	newbie.active = false

	shop.active = true
	f := r.b.errandFact()
	if f.Name != "shop" || f.Town || !slices.Contains(f.Visits, shop.npc) {
		t.Errorf("a shop visit under the trip: fact %+v, want shop, no town errand while the trip is up, the shop's visit", f)
	}
	if got := r.b.statusErrandName(); got != "shop" {
		t.Errorf("status errand %q, want shop", got)
	}

	tr.End(t0, 0)
	train.active = true
	if f, got := r.b.errandFact(), r.b.statusErrandName(); !f.Town || f.Name != "train" || got != "train" {
		t.Errorf("train and shop, no trip: fact %+v, status %q, want a town errand, train first", f, got)
	}
	newbie.active = true
	if f, got := r.b.errandFact(), r.b.statusErrandName(); got != "train" || f.Name != "train" {
		t.Errorf("train and a Newbie visit: fact %+v, status %q, want train first in both", f, got)
	}
	train.active = false
	if got := r.b.statusErrandName(); got != "shop" {
		t.Errorf("shop and a Newbie visit: status errand %q, want shop", got)
	}
	shop.active, newbie.active = false, false
	if f := r.b.errandFact(); f.Active || f.Town {
		t.Errorf("all over: fact %+v, want none", f)
	}
}

// TestErrandUnknownNamePanics holds the list to the table of names: an errand
// feature adds its name to errandOrder with its entry.
func TestErrandUnknownNamePanics(t *testing.T) {
	r := errandRig(t)
	defer func() {
		if recover() == nil {
			t.Error("an errand with no place in errandOrder was held")
		}
	}()
	r.b.addErrand(&fakeErrand{name: "nowhere"})
}

// TestErrandHooksAreTheKernels holds what reads the fact: the status's Errand
// is the kernel's name and the prompts decline a party invitation while an
// errand is under way (the trip counts, as onErrand counts it), both read when
// asked and not when set.
func TestErrandHooksAreTheKernels(t *testing.T) {
	r := errandRig(t)
	r.b.Start(t0)
	shop := &fakeErrand{name: "shop", town: true}
	r.b.addErrand(shop)
	tr := peek[*trip.Trip](r.b, "trip")
	p := peek[*prompts.Prompts](r.b, "prompts")

	answer := func(now time.Time) bool {
		t.Helper()
		if err := r.b.events([]botclient.Event{botclient.AskJoinParty{Requester: "Leader"}}, now); err != nil {
			t.Fatal(err)
		}
		a, ok := p.Rule(now)
		if !ok || a.Kind() != botclient.ActAnswerParty {
			t.Fatalf("answer %v %v, want one to the invitation", a.Kind(), ok)
		}
		return slices.Equal(a.Payload(), botwire.EncodeRequestAnswerJoinParty(true))
	}
	if !answer(t0.Add(time.Second)) {
		t.Error("no errand: the invitation was declined")
	}
	tr.Begin(0, botclient.Destination{})
	if answer(t0.Add(2 * time.Second)) {
		t.Error("a gatekeeper trip under way: the invitation was accepted")
	}
	tr.End(t0, 0)
	shop.active = true
	if answer(t0.Add(3 * time.Second)) {
		t.Error("a shop visit under way: the invitation was accepted")
	}
	r.b.rules.afters["publishStatus"]("farm", botclient.Action{}, t0.Add(4*time.Second))
	if got := r.b.cfg.Link().Board().Load().Errand; got != "shop" {
		t.Errorf("status errand %q, want shop", got)
	}
}

// TestErrandHooksOffAreNil holds a brain with neither status nor prompts: the
// kernel sets nothing and reads nothing from them.
func TestErrandHooksOffAreNil(t *testing.T) {
	r := newRig(t, nil)
	r.b.wireErrands()
	if f := r.b.errandFact(); f.Active {
		t.Errorf("a brain with no errand: fact %+v", f)
	}
}

// TestErrandCountedTownErrands holds the five names the lanes after the warehouse
// use (warehouse, gear, enchant, shadow, exchange): each has a place in the list
// after the arena and before the trip, counts in the fact (a town errand under way
// holds the bot) and the status does not name it (docs/new-brain/errand.md).
func TestErrandCountedTownErrands(t *testing.T) {
	for _, name := range []string{"warehouse", "gear", "enchant", "shadow", "exchange"} {
		t.Run(name, func(t *testing.T) {
			r := errandRig(t)
			e := &fakeErrand{name: name, town: true, npc: 11}
			r.b.addErrand(e)
			rank := errandRank(name)
			if rank < errandRank("arena") || rank > errandRank(trip.ErrandName) {
				t.Fatalf("%s has rank %d, want it after the arena and before the trip", name, rank)
			}
			if kind := errandOrder[rank].kind; kind != errandCounted {
				t.Errorf("%s is kind %d, want counted", name, kind)
			}
			e.active = true
			if f := r.b.errandFact(); !f.Active || f.Name != name || !f.Town || !slices.Contains(f.Visits, e.npc) {
				t.Errorf("fact %+v, want active, %s, a town errand, its visit", f, name)
			}
			if got := r.b.statusErrandName(); got != "" {
				t.Errorf("status errand %q, want none (counted, not named)", got)
			}
			tr := peek[*trip.Trip](r.b, "trip")
			tr.Begin(0, botclient.Destination{})
			if f := r.b.errandFact(); !f.Active || f.Town {
				t.Errorf("under a gatekeeper trip: fact %+v, want active and no town errand", f)
			}
		})
	}
}

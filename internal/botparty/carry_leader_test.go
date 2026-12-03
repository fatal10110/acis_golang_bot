package botparty

import (
	"reflect"
	"testing"
	"time"
)

// carryPolicy is DefaultPolicy with a 25-level spread and no exp cutoff: a level 30 leader may
// carry a level 5 member (#1006, #1007).
func carryPolicy() Policy {
	p := DefaultPolicy()
	p.MaxSpread, p.XPCutoff = 25, XPCutoff{Method: CutoffNone}
	return p
}

// errand is c on the town errand e (Candidate.Errand, #1045).
func errand(c Candidate, e string) Candidate {
	c.Errand = e
	return c
}

// TestPlanStrandedErrand checks no group whose leader is on a town errand takes a stranded
// candidate (#1045): a free leader takes it instead, one 25 levels above it as well; with every
// leader on an errand it stays free. An errand leader still takes a member that is not stranded.
func TestPlanStrandedErrand(t *testing.T) {
	tests := []struct {
		name string
		cs   []Candidate
		want map[string][]string
	}{
		{
			name: "the leader in train passed over for a free one",
			cs: []Candidate{
				errand(farmer("F", 30, 0), "train"), healer("H", 30, 100), farmer("G", 29, 300), healer("I", 29, 400),
				stranded(support("Str", 5, 200)),
			},
			want: map[string][]string{"F": {"H"}, "G": {"I", "Str"}},
		},
		{
			name: "a free leader 25 above carries it",
			cs:   []Candidate{farmer("F", 30, 0), healer("H", 30, 100), stranded(support("Str", 5, 200))},
			want: map[string][]string{"F": {"H", "Str"}},
		},
		{
			name: "the only leader preparing in town: it stays free",
			cs:   []Candidate{errand(farmer("F", 30, 0), "preparing"), healer("H", 30, 100), stranded(support("Str", 5, 200))},
			want: map[string][]string{"F": {"H"}},
		},
		{
			name: "a stranded healer: the errand leader takes another",
			cs:   []Candidate{errand(farmer("F", 12, 0), "shop"), healer("H", 11, 900), stranded(healer("Str", 8, 50))},
			want: map[string][]string{"F": {"H"}},
		},
		{
			name: "an errand leader takes a support that is not stranded",
			cs:   []Candidate{errand(farmer("F", 30, 0), "train"), healer("H", 30, 100), support("S", 29, 200)},
			want: map[string][]string{"F": {"H", "S"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := formed(tt.cs, carryPolicy())
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parties %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPlanStrandedNoWayOut checks no group whose leader holds no spot it can leave for one takes a
// stranded candidate (Candidate.NoWayOut, #1045), and that a group whose leader farms a spot takes
// it before one whose leader holds none, though that one comes first by weight and level.
func TestPlanStrandedNoWayOut(t *testing.T) {
	noWay := func(c Candidate) Candidate { c.NoWayOut = true; return c }
	farming := func(c Candidate) Candidate { c.Spot = "spot"; return c }
	tests := []struct {
		name string
		cs   []Candidate
		want map[string][]string
	}{
		{
			name: "the leader with no way out passed over for a free one",
			cs: []Candidate{
				noWay(farmer("F", 30, 0)), healer("H", 30, 100), farmer("G", 29, 300), healer("I", 29, 400),
				stranded(support("Str", 5, 200)),
			},
			want: map[string][]string{"F": {"H"}, "G": {"I", "Str"}},
		},
		{
			name: "the only leader with no way out: it stays free",
			cs:   []Candidate{noWay(farmer("F", 30, 0)), healer("H", 30, 100), stranded(support("Str", 5, 200))},
			want: map[string][]string{"F": {"H"}},
		},
		{
			name: "a leader with no spot that can leave still carries it",
			cs:   []Candidate{farmer("F", 30, 0), healer("H", 30, 100), stranded(support("Str", 5, 200))},
			want: map[string][]string{"F": {"H", "Str"}},
		},
		{
			name: "the farming leader preferred",
			cs: []Candidate{
				farmer("F", 30, 0), healer("H", 30, 100), farming(farmer("G", 29, 300)), healer("I", 29, 400),
				stranded(support("Str", 5, 200)),
			},
			want: map[string][]string{"F": {"H"}, "G": {"I", "Str"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := formed(tt.cs, carryPolicy())
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parties %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPlanStrandedNoWayOutFill checks a short party whose leader has no way out to a spot takes no
// stranded candidate (#1045), and takes it once the leader has one.
func TestPlanStrandedNoWayOutFill(t *testing.T) {
	st, cs := established(farmer("Farm", 30, 0), healer("Heal", 30, 100))
	cs = append(cs, stranded(support("Str", 5, 200)))
	run(t, st, cs, carryPolicy(), []step{
		{change: mod("farm", func(c *Candidate) { c.NoWayOut = true }), parties: map[string][]string{"Farm": {"Heal"}}},
		{
			at: time.Minute, change: mod("farm", func(c *Candidate) { c.NoWayOut, c.Spot = false, "spot" }),
			want: []string{"heal:join Farm Str", "str:join Farm Heal"}, parties: map[string][]string{"Farm": {"Heal", "Str"}},
		},
	})
}

// TestPlanStrandedErrandFill checks a short party whose leader went on a town errand takes no
// stranded candidate (#1045), and takes it once the errand is over.
func TestPlanStrandedErrandFill(t *testing.T) {
	st, cs := established(farmer("Farm", 30, 0), healer("Heal", 30, 100))
	cs = append(cs, stranded(support("Str", 5, 200)))
	run(t, st, cs, carryPolicy(), []step{
		{change: mod("farm", func(c *Candidate) { c.Errand = "train" }), parties: map[string][]string{"Farm": {"Heal"}}},
		{
			at: time.Minute, change: mod("farm", func(c *Candidate) { c.Errand = "" }),
			want: []string{"heal:join Farm Str", "str:join Farm Heal"}, parties: map[string][]string{"Farm": {"Heal", "Str"}},
		},
	})
}

// TestPlanCarryTripHolds checks a carry party does not break on no spot while its leader's carry
// trip stands (Candidate.CarryTrip, #1045): NoSpotFor holds for the trip and runs on after it from
// where it stood, the no-spot time before the trip counted; a trip landing at a spot clears both
// timers.
func TestPlanCarryTripHolds(t *testing.T) {
	noSpot := func(trip bool) func([]Candidate) {
		return mod("farm", func(c *Candidate) { c.Spot, c.CarryTrip = "", trip })
	}
	timers := func(noSpot, trip time.Duration) func(*testing.T, State) {
		return func(t *testing.T, st State) {
			t.Helper()
			at := func(d time.Duration) time.Time {
				if d < 0 {
					return time.Time{}
				}
				return t0.Add(d)
			}
			pt := partyByID(st, 1)
			if !pt.NoSpotSince.Equal(at(noSpot)) || !pt.CarryTripSince.Equal(at(trip)) {
				t.Errorf("NoSpotSince %v CarryTripSince %v, want %v and %v", pt.NoSpotSince, pt.CarryTripSince, at(noSpot), at(trip))
			}
		}
	}
	all := []string{"farm:unparty", "heal:unparty", "str:unparty"}
	tests := []struct {
		name  string
		steps []step
	}{
		{name: "the trip stands 40 minutes, then 15 more with no spot", steps: []step{
			{change: noSpot(true), check: timers(0, 0)},
			{at: 15 * time.Minute},
			{at: 40 * time.Minute, check: timers(0, 0)},
			{at: 41 * time.Minute, change: noSpot(false), check: timers(41*time.Minute, -1)},
			{at: 55 * time.Minute},
			{at: 56 * time.Minute, want: all, why: WhyNoSpot},
		}},
		{name: "no spot 10 minutes before the trip: 5 after it", steps: []step{
			{change: noSpot(false)},
			{at: 10 * time.Minute, change: noSpot(true), check: timers(0, 10*time.Minute)},
			{at: 30 * time.Minute, change: noSpot(false), check: timers(20*time.Minute, -1)},
			{at: 34 * time.Minute},
			{at: 35 * time.Minute, want: all, why: WhyNoSpot},
		}},
		{name: "a trip between two stretches with no trip", steps: []step{
			{change: noSpot(false)},
			{at: 5 * time.Minute, change: noSpot(true)},
			{at: 6 * time.Minute, change: noSpot(false), check: timers(time.Minute, -1)},
			{at: 7 * time.Minute, change: noSpot(true), check: timers(time.Minute, 7*time.Minute)},
			{at: 30 * time.Minute, change: noSpot(false), check: timers(24*time.Minute, -1)},
			{at: 38 * time.Minute},
			{at: 39 * time.Minute, want: all, why: WhyNoSpot},
		}},
		{name: "the trip lands at a spot: both timers clear", steps: []step{
			{change: noSpot(true)},
			{at: 20 * time.Minute, change: mod("farm", func(c *Candidate) { c.Spot, c.CarryTrip = "Wolves", false }), check: timers(-1, -1)},
			{at: 40 * time.Minute},
		}},
		{name: "a carry trip reported with a spot holds nothing", steps: []step{
			{change: mod("farm", func(c *Candidate) { c.CarryTrip = true }), check: timers(-1, -1)},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st, cs := established(farmer("Farm", 30, 0), healer("Heal", 30, 100), stranded(support("Str", 5, 200)))
			find(cs, "str").Stranded, find(cs, "str").Carried = false, true
			run(t, st, cs, carryPolicy(), tt.steps)
		})
	}
}

// TestPlanNoSpotReformed checks a party re-formed with the leader of one that broke on no spot
// starts its no-spot timer afresh (#1045): nothing of the broken party's timers carries over, so
// it breaks NoSpotFor after its own first pass with no spot, not at once.
func TestPlanNoSpotReformed(t *testing.T) {
	p := carryPolicy()
	st, cs := established(farmer("Farm", 30, 0), healer("Heal", 30, 100), support("Sup", 29, 200))
	cs = append(cs, healer("Heal2", 30, 300), stranded(support("Str", 5, 400)))
	for _, a := range []string{"heal2", "str"} {
		find(cs, a).Online = false
	}
	find(cs, "farm").Spot = ""
	pass := func(d time.Duration) []Order {
		t.Helper()
		next, os := Plan(st, cs, p, t0.Add(d))
		st = next
		return os
	}
	pass(0)
	answer(cs, pass(p.NoSpotFor), AnswerOK)
	if pt := partyByID(st, 1); pt.State != Broken || pt.Why != WhyNoSpot {
		t.Fatalf("party 1 %+v, want broken on no spot", pt)
	}
	for _, a := range []string{"farm", "heal", "sup"} {
		c := find(cs, a)
		c.Leader, c.Members = "", nil
	}
	for _, a := range []string{"heal2", "str"} {
		find(cs, a).Online = true
	}
	// The leader's cooldown over, it leads the two it is not banned with.
	re := p.NoSpotFor + p.Cooldown
	answer(cs, pass(re), AnswerOK)
	pt := partyByID(st, 2)
	if pt == nil || pt.Leader.Account != "farm" || !reflect.DeepEqual(pt.memberNames(), []string{"Heal2", "Str"}) {
		t.Fatalf("party 2 %+v, want Farm leading Heal2 and Str", pt)
	}
	names := map[string][]string{"farm": {"Heal2", "Str"}, "heal2": {"Farm", "Str"}, "str": {"Farm", "Heal2"}}
	for a, ms := range names {
		c := find(cs, a)
		c.Leader, c.Members = "Farm", ms
	}
	pass(re + time.Second)
	pt = partyByID(st, 2)
	if pt.NoSpotSince.Before(t0.Add(re)) || !pt.CarryTripSince.IsZero() {
		t.Fatalf("party 2 NoSpotSince %v CarryTripSince %v, want from %v on, none", pt.NoSpotSince, pt.CarryTripSince, t0.Add(re))
	}
	since := pt.NoSpotSince
	pass(since.Sub(t0) + p.NoSpotFor - time.Second)
	if pt = partyByID(st, 2); pt.State == Broken {
		t.Fatalf("party 2 broken %q before NoSpotFor", pt.Why)
	}
	pass(since.Sub(t0) + p.NoSpotFor)
	if pt = partyByID(st, 2); pt.State != Broken || pt.Why != WhyNoSpot {
		t.Fatalf("party 2 %+v, want broken on no spot NoSpotFor after its own start", pt)
	}
}

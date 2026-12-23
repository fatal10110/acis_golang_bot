package errand

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// fakeErrand is an errand of a feature.
type fakeErrand struct {
	name   string
	active bool
	town   bool
	visits []*Visit
	drops  int
}

func (e *fakeErrand) Name() string     { return e.name }
func (e *fakeErrand) Active() bool     { return e.active }
func (e *fakeErrand) Town() bool       { return e.town }
func (e *fakeErrand) Visits() []*Visit { return e.visits }
func (e *fakeErrand) Drop()            { e.drops++ }

// TestFact publishes the errands under way as the one fact: the first under
// way names it, any under way is active, any town errand makes it a town
// errand, and the visits it holds are those of the errands under way.
func TestFact(t *testing.T) {
	v := func(id int32) *Visit { return &Visit{npcID: id} }
	tests := []struct {
		name    string
		errands []Errand
		want    facts.Errand
	}{
		{name: "none listed"},
		{name: "none under way", errands: []Errand{&fakeErrand{name: "shop", visits: []*Visit{v(1)}}}},
		{
			name: "one under way", errands: []Errand{&fakeErrand{name: "shop", active: true, town: true, visits: []*Visit{v(30001)}}},
			want: facts.Errand{Name: "shop", Active: true, Town: true, Visits: []int32{30001}},
		},
		{name: "the first under way names it, visits of both", errands: []Errand{
			&fakeErrand{name: "dyes"},
			&fakeErrand{name: "shadow", active: true, visits: []*Visit{v(30002), {}}},
			&fakeErrand{name: "exchange", active: true, town: true, visits: []*Visit{v(30003)}},
		}, want: facts.Errand{Name: "shadow", Active: true, Town: true, Visits: []int32{30002, 30003}}},
		{
			name: "an errand under way holding no visit", errands: []Errand{&fakeErrand{name: "supply", active: true}},
			want: facts.Errand{Name: "supply", Active: true},
		},
		{
			name: "a nil entry", errands: []Errand{nil, &fakeErrand{name: "signs", active: true}},
			want: facts.Errand{Name: "signs", Active: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Fact(tt.errands); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Fact = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestNilReceivers calls each exported method of the package's types on a nil
// receiver: it answers as an errand that is off.
func TestNilReceivers(t *testing.T) {
	var v *Visit
	var r *Visitor
	var rec *Recorder
	if v.Active() || v.NPCID() != 0 || v.At() != (Point{}) || v.Obj() != 0 || v.Opened() || v.Clicks() != 0 ||
		v.Why() != ReasonNone || v.Stand() != (Point{}) || v.WalkAt() != (Point{}) || v.Waiting(t0) || v.InFlight(t0) {
		t.Error("a nil Visit answers as a visit")
	}
	v.Reopen(true)
	v.Await(t0)
	v.Sent(botclient.Action{}, t0)
	if v.Page(botclient.NpcHtmlMessage{ObjectID: 1}) {
		t.Error("a nil Visit took a page")
	}
	if got, ok := r.Pick([]int32{guideNPC}, 100, t0); ok || got != (Visit{}) {
		t.Errorf("a nil Visitor picked %+v", got)
	}
	var live Visit
	if a, ok := r.Approach(&live, t0); ok || a.Kind() != ActHold {
		t.Errorf("a nil Visitor approached: %v %v", a.Kind(), ok)
	}
	if r.SpawnWalk(t0)(Point{}) {
		t.Error("a nil Visitor walks to a spawn")
	}
	rec.GiveUp(Trip, StepStart, ReasonNone)
}

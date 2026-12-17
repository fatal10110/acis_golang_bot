package facts

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestBuildZero checks the zero Build, the fact of a persona with no role, is
// the zero compile: no role, no kit, no key.
func TestBuildZero(t *testing.T) {
	var b Build
	if b.Role != botclient.RoleNone || !reflect.DeepEqual(b.Build, botclient.Build{}) || b.Key != (BuildKey{}) {
		t.Errorf("zero Build = %+v, want the zero compile", b)
	}
}

func TestKarmaLine(t *testing.T) {
	from, to := botclient.Point{}, botclient.Point{X: 10}
	var none KarmaLine
	if none.Enters(from, to) {
		t.Error("the zero KarmaLine enters the margin")
	}
	enters := KarmaLine(func(f, t botclient.Point) bool { return f == from && t == to })
	if !enters.Enters(from, to) || enters.Enters(to, from) {
		t.Error("a KarmaLine does not answer by its points")
	}
}

// TestRecordZero checks a new Record is the state the kernel resets each
// event to: nothing captured, no reaction due, no stop.
func TestRecordZero(t *testing.T) {
	var r Record
	if !r.PvPAt.IsZero() || r.Penalty != (PenaltyMark{}) || r.Gatekeeper || r.EnteredDie || r.InParty || r.Member || r.Stop {
		t.Errorf("zero Record = %+v, want nothing set", r)
	}
}

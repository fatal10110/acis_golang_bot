package errand

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestMarketExports calls the market's two exports on nil, and asks for the walk to a stand
// point: a nil Visitor or Visit may click at once, one within arrive of the object clicks, so
// does one with no stand point to walk to; SetWhy records why the walk ended.
func TestMarketExports(t *testing.T) {
	const owner = int32(0x10000050)
	var nilVisitor *Visitor
	var nilVisit *Visit
	if a, walking := nilVisitor.CloseIn(nilVisit, 100, t0); walking || a.Kind() != 0 {
		t.Fatalf("CloseIn on a nil Visitor and Visit = %v %v, want a click", a.Kind(), walking)
	}
	r := newRig(t, nil, Point{}, nil)
	v := NewVisitOf(owner, Point{}, owner)
	if _, walking := nilVisitor.CloseIn(&v, 100, t0); walking {
		t.Fatal("CloseIn on a nil Visitor walks")
	}
	if _, walking := r.visitor.CloseIn(nilVisit, 100, t0); walking {
		t.Fatal("CloseIn on a nil Visit walks")
	}
	nilVisit.SetWhy(ReasonLost)

	r.world.Apply(botclient.CharInfo{ObjectID: owner, Name: "player", Pos: Point{X: 50}}, t0)
	r.walker.BeginDecision()
	if _, walking := r.visitor.CloseIn(&v, 100, t0); walking {
		t.Fatal("CloseIn within arrive walks, want a click")
	}
	r.world.Apply(botclient.CharInfo{ObjectID: owner, Name: "player", Pos: Point{X: 2000}}, t0)
	r.walker.BeginDecision()
	// Beyond arrive with no navigation, no stand point or walk there holds: the bot may click.
	if _, walking := r.visitor.CloseIn(&v, 100, t0); walking {
		t.Fatal("CloseIn beyond arrive with no stand point walks, want a click")
	}
	if v.Why() != ReasonNone {
		t.Fatalf("Why = %v before SetWhy, want none", v.Why())
	}
	v.SetWhy(ReasonLost)
	if v.Why() != ReasonLost {
		t.Fatalf("Why = %v after SetWhy, want lost", v.Why())
	}
}

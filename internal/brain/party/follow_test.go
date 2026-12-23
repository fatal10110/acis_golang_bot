package party

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// moveTo is where a is a MoveBackwardToLocation to; ok false for another frame.
func moveTo(t testing.TB, a Action) (Point, bool) {
	t.Helper()
	if a.Kind() != botclient.ActMove {
		return Point{}, false
	}
	p, err := botwire.DecodeClientPacket(a.Payload())
	if err != nil {
		t.Fatal(err)
	}
	m, ok := p.(botwire.ClientMoveBackwardToLocation)
	if !ok {
		t.Fatalf("a move is %T", p)
	}
	return Point(m.To), true
}

func dist(a, b Point) float64 { return math.Sqrt(float64(horizontal2(a, b))) }

// TestFollowTakesASlotBehindItsLeader: a member of a player's party holds the turn,
// notices its leader 400 off and takes a slot 150 to 350 from it after the delay
// (DelayMin), walking there with one move; nothing goes out before the delay is over.
func TestFollowTakesASlotBehindItsLeader(t *testing.T) {
	f := newFrig(t, frigOpts{nav: true})
	lead := Point{X: home.X + 400, Y: home.Y}
	f.join(lead)
	if a, ok := f.follows(0); !ok || a.Kind() != 0 {
		t.Fatalf("at the notice: %v %v, want the turn held", a.Kind(), ok)
	}
	due, armed := f.p.FollowDue()
	if !armed || !due.Equal(at(f.cfg.Persona.Follow.DelayMin)) {
		t.Fatalf("re-path alarm = %v %v, want armed for the delay %v", due, armed, f.cfg.Persona.Follow.DelayMin)
	}
	if a, ok := f.follows(100 * time.Millisecond); !ok || a.Kind() != 0 {
		t.Fatalf("within the delay: %v %v, want the turn held", a.Kind(), ok)
	}
	a, ok := f.follows(f.cfg.Persona.Follow.DelayMin)
	to, moved := moveTo(t, a)
	if !ok || !moved {
		t.Fatalf("after the delay: %v %v, want a move", a.Kind(), ok)
	}
	if d, pol := dist(to, lead), f.cfg.Persona.Follow; d < float64(pol.MinDist)-60 || d > float64(pol.MaxDist)+60 {
		t.Errorf("walks to %v, %.0f from the leader, want a slot of %d to %d", to, d, pol.MinDist, pol.MaxDist)
	}
	f.p.FollowSpend(at(f.cfg.Persona.Follow.DelayMin))
	if _, armed := f.p.FollowDue(); armed {
		t.Error("the re-path alarm stays armed after it was spent")
	}
}

// TestFollowRepathsOnlyWhenTheLeaderMovesOn: a leader that moved less than Repath
// leaves the slot alone; one that moved on makes the bot take a new slot after the
// delay.
func TestFollowRepathsOnlyWhenTheLeaderMovesOn(t *testing.T) {
	f := newFrig(t, frigOpts{nav: true})
	pol := f.cfg.Persona.Follow
	lead := Point{X: home.X + 400, Y: home.Y}
	f.join(lead)
	f.follows(0)
	f.follows(pol.DelayMin)
	// The bot reaches its slot, the leader steps 100 (under Repath).
	f.p.follow.slot.traveling = false
	f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: Point{X: lead.X + 100, Y: lead.Y}, Running: true}, at(time.Second))
	f.follows(time.Second, 2*time.Second)
	if _, armed := f.p.FollowDue(); armed {
		t.Error("the leader moved under Repath and the bot plans a re-path")
	}
	f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: Point{X: lead.X + 600, Y: lead.Y}, Running: true}, at(3*time.Second))
	f.follows(3 * time.Second)
	if due, armed := f.p.FollowDue(); !armed || !due.Equal(at(3*time.Second+pol.DelayMin)) {
		t.Fatalf("re-path alarm = %v %v, want armed for the delay after the leader moved on", due, armed)
	}
	a, _ := f.follows(3*time.Second + pol.DelayMin)
	if _, moved := moveTo(t, a); !moved {
		t.Errorf("after the delay: %v, want a move to the new slot", a.Kind())
	}
}

// TestFollowMatchesThePaceAndStandsUp: the member toggles walk/run to its leader's
// pace once per settle, and stands up before it moves.
func TestFollowMatchesThePaceAndStandsUp(t *testing.T) {
	f := newFrig(t, frigOpts{nav: true})
	lead := Point{X: home.X + 400, Y: home.Y}
	f.join(lead)
	f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: lead, Running: false}, t0)
	a, ok := f.follows(0)
	if !ok || a.Kind() != botclient.ActWalkRun {
		t.Fatalf("a walking leader, a running bot: %v %v, want the walk/run toggle", a.Kind(), ok)
	}
	f.p.FollowSent(a, at(0))
	if a, _ := f.follows(time.Second); a.Kind() == botclient.ActWalkRun {
		t.Error("toggled again within the settle")
	}
	if a, _ := f.follows(kit.ToggleSettle); a.Kind() != botclient.ActWalkRun {
		t.Errorf("after the settle: %v, want the toggle again (the server never answered)", a.Kind())
	}

	g := newFrig(t, frigOpts{nav: true})
	g.join(lead)
	g.w.Self.Sitting = true
	g.follows(0)
	if a, ok := g.follows(g.cfg.Persona.Follow.DelayMin); !ok || a.Kind() != botclient.ActSitStand {
		t.Errorf("sitting at the re-path: %v %v, want the stand-up", a.Kind(), ok)
	}
}

// TestFollowGoesToTheLastReport: a leader out of sight is followed to its last
// PartyMemberPosition, and not before one is known.
func TestFollowGoesToTheLastReport(t *testing.T) {
	f := newFrig(t, frigOpts{nav: true})
	f.join(Point{X: home.X + 400, Y: home.Y})
	f.w.Apply(botclient.DeleteObject{ObjectID: leaderID}, t0)
	if a, ok := f.follows(0); !ok || a.Kind() != 0 {
		t.Fatalf("a leader never reported: %v %v, want the turn held", a.Kind(), ok)
	}
	if _, armed := f.p.FollowDue(); armed {
		t.Fatal("re-path armed with no place for the leader")
	}
	rep := Point{X: home.X + 1500, Y: home.Y}
	f.w.Apply(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: rep}}}, at(time.Second))
	f.follows(time.Second)
	a, _ := f.follows(time.Second + f.cfg.Persona.Follow.DelayMin)
	to, moved := moveTo(t, a)
	if !moved || dist(to, rep) > float64(f.cfg.Persona.Follow.MaxDist)+60 {
		t.Errorf("walks to %v (%v), want a slot by the report at %v", to, moved, rep)
	}
}

// TestFollowLeavesWhatIsNotItsLeader: with no follow distance, told to follow nobody,
// as the leader itself or in no party, the rule does not match.
func TestFollowLeavesWhatIsNotItsLeader(t *testing.T) {
	f := newFrig(t, frigOpts{nav: true})
	if _, ok := f.follows(0); ok {
		t.Error("followed with no party")
	}
	f.join(Point{X: home.X + 400, Y: home.Y})
	f.cfg.Persona.Follow.MaxDist = 0
	if _, ok := f.follows(time.Second); ok {
		t.Error("followed with MaxDist 0")
	}
	f.cfg.Persona.Follow.MaxDist = 350
	f.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Loot: byTurn, Members: []botclient.PartyMember{{ObjectID: leaderID, Name: "Lead"}}}, at(2*time.Second))
	if _, ok := f.follows(2 * time.Second); ok {
		t.Error("followed itself as the leader")
	}
}

// TestFollowHoldsTheTurnOnATownErrand: a member of a player's party on a town errand
// in the town its leader stands in holds the turn without a slot.
func TestFollowHoldsTheTurnOnATownErrand(t *testing.T) {
	m := leashMap(t)
	f := newFrig(t, frigOpts{nav: true, travel: m})
	f.join(Point{X: townGK.X + 100, Y: townGK.Y})
	f.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: townGK, Fast: true}, t0)
	f.errands = []errand.Errand{&fakeErrand{name: "shop", active: true, town: true}}
	if a, ok := f.follows(0); !ok || a.Kind() != 0 {
		t.Fatalf("on a town errand with its leader: %v %v, want the turn held", a.Kind(), ok)
	}
	if _, armed := f.p.FollowDue(); armed {
		t.Error("a slot is planned on a town errand")
	}
	f.errands = nil
	f.follows(time.Second)
	if _, armed := f.p.FollowDue(); !armed && dist(townGK, Point{X: townGK.X + 100, Y: townGK.Y}) > 50 {
		t.Error("no slot once the errand ended")
	}
}

// TestLeavePartySentResetsTheWatch: a party the bot left on its own loses it no leader.
func TestLeavePartySentResetsTheWatch(t *testing.T) {
	f := newFrig(t, frigOpts{})
	f.join(Point{X: home.X + 100, Y: home.Y})
	f.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: Point{X: 90000}}, at(time.Second))
	if f.death.Watch().Lost.IsZero() {
		t.Fatal("the watch did not see the leader teleport away")
	}
	f.p.LeavePartySent()
	if w := f.death.Watch(); w.ID != 0 || !w.Lost.IsZero() {
		t.Errorf("watch = %+v after the bot left, want it reset", w)
	}
}

// TestPartyTripIsTheMembersFollowTrip: PartyTrip is the trip a member is on at its
// leader's teleport; the rule "follow" leaves it to rule "travel".
func TestPartyTripIsTheMembersFollowTrip(t *testing.T) {
	m := leashMap(t)
	f := newFrig(t, frigOpts{nav: true, travel: m, trip: true})
	f.join(Point{X: home.X + 400, Y: home.Y})
	if f.p.PartyTrip() {
		t.Fatal("on a trip with none begun")
	}
	f.trip.Begin(0, trip.Destination{})
	if f.p.PartyTrip() {
		t.Error("a trip of the bot's own is its leader's")
	}
	f.trip.End(t0, 0)
	f.trip.BeginFollow(0, trip.Destination{})
	if !f.p.PartyTrip() {
		t.Fatal("a member's trip on its leader's teleport is not the party's")
	}
	if _, ok := f.follows(0); ok {
		t.Error("the rule follows on its leader's gatekeeper trip")
	}
}

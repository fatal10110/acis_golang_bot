package siege

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestMemoryOfTheBattlefields: a 283 inside a battlefield records it as running for siegeLength at most, a
// 284 inside one the bot does not walk out of ends it, a notice outside every battlefield is ignored, and
// each battlefield keeps its own block. What reads the memory (FieldSeen, FieldHolds, Blocks, SameField)
// answers by it.
func TestMemoryOfTheBattlefields(t *testing.T) {
	r := newRig(t, false)
	in, out := botclient.Point{X: 5000}, botclient.Point{X: 7200}
	r.at(7200, at(time.Second))
	r.entered(at(time.Second))
	if r.s.FieldSeen(in, at(time.Second)) || r.s.Blocks(in, at(time.Second)) {
		t.Error("a notice outside every battlefield opened one")
	}

	r.at(5000, at(2*time.Second))
	r.entered(at(2 * time.Second))
	now := at(3 * time.Second)
	if !r.s.FieldSeen(in, now) || !r.s.FieldHolds(in, now) || !r.s.Blocks(in, now) || r.s.FieldSeen(out, now) || r.s.FieldHolds(out, now) {
		t.Errorf("after a 283 inside the castle's field: seen %v, holds %v, blocks %v; the clear ground seen %v holds %v",
			r.s.FieldSeen(in, now), r.s.FieldHolds(in, now), r.s.Blocks(in, now), r.s.FieldSeen(out, now), r.s.FieldHolds(out, now))
	}
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: "foe", Pos: botclient.Point{X: 5100}, CollisionRadius: 9}, now)
	r.feed(botclient.CharInfo{ObjectID: foeID + 1, Name: "far", Pos: botclient.Point{X: 8000}, CollisionRadius: 9}, now)
	if !r.s.SameField(foeID, now) || r.s.SameField(foeID+1, now) || r.s.SameField(selfID+9, now) {
		t.Error("SameField does not tell the player of the bot's field from one of another or of none")
	}

	// The block lapses siegeLength after the last 283, and the bot stands in no running field then.
	lapsed := at(2*time.Second + siegeLength)
	if r.s.Blocks(in, lapsed) || r.s.FieldHolds(in, lapsed) {
		t.Error("the block did not lapse after siegeLength")
	}

	// A 284 inside ends it (the zone turned off around the bot).
	r.entered(at(4 * time.Second))
	r.feed(botclient.SystemMessage{ID: botclient.MsgLeftCombatZone}, at(5*time.Second))
	if r.s.Blocks(in, at(6*time.Second)) || r.s.FieldSeen(in, at(6*time.Second)) {
		t.Error("a 284 inside did not end the siege")
	}
}

// TestSiegeStateAndLists: the bot's siege state comes from its UserInfo and asks for a reaction when it
// changes; the list of its side holds its clan's castle, a clan waiting for approval takes no part, and a
// list of the other side or a castle past siegeCastles is none.
func TestSiegeStateAndLists(t *testing.T) {
	r := newRig(t, true)
	if !r.side(0, at(time.Second)).IsZero() {
		t.Error("an unchanged siege state asks for a reaction")
	}
	if r.side(botwire.UserRelationSiegeDefender, at(2*time.Second)).IsZero() {
		t.Error("a new siege state does not ask for a reaction")
	}
	for _, tt := range []struct {
		name     string
		ev       botclient.Event
		castle   int32
		reaction bool
	}{
		{"the attackers' list for a defender", list(castle, false, 0), 0, false},
		{"a castle past the last", list(siegeCastles+1, true, 0), 0, false},
		{"a clan waiting for approval", list(castle, true, botwire.SiegeDefenderPending), 0, false},
		{"its clan, approved", list(castle, true, 0), castle, true},
		{"another list after it", list(3, true, 0), castle, false},
	} {
		got := r.s.Wake(tt.ev, at(3*time.Second))
		if !got.IsZero() != tt.reaction || r.s.s.castle != tt.castle {
			t.Errorf("%s: reaction %v and castle %d, want %v and %d", tt.name, !got.IsZero(), r.s.s.castle, tt.reaction, tt.castle)
		}
	}
	// Its siege ending (the state back to none) forgets the castle and opens its field.
	r.at(5000, at(4*time.Second))
	r.entered(at(4 * time.Second))
	r.side(0, at(5*time.Second))
	if r.s.s.castle != 0 || r.s.Blocks(botclient.Point{X: 5000}, at(6*time.Second)) {
		t.Error("the end of its siege kept its castle or its field's block")
	}
}

// TestListsAsked: the rule asks the lists of its side one castle at a time (the sent hook counts them),
// waits siegeListWait for the last answer and then takes no part; a bot that is not in Siege mode, has no
// siege state or is carried by a party asks none.
func TestListsAsked(t *testing.T) {
	r := newRig(t, true)
	if _, ok := r.s.Rule(at(time.Second)); ok {
		t.Error("a bot with no siege state asks a list")
	}
	r.side(botwire.UserRelationSiegeAttacker, at(time.Second))
	for i := range siegeCastles {
		a, ok := r.s.Rule(at(time.Duration(i+2) * time.Second))
		if !ok || a.Kind() != botclient.ActSiegeList {
			t.Fatalf("request %d = %v %v, want a list request", i+1, a.Kind(), ok)
		}
		if p, err := botwire.DecodeClientPacket(a.Payload()); err != nil || p != (botwire.ClientRequestSiegeAttackerList{CastleID: int32(i + 1)}) {
			t.Fatalf("request %d decodes to %v, %v, want the attackers' list of castle %d", i+1, p, err, i+1)
		}
		r.s.Sent(a, at(time.Duration(i+2)*time.Second))
	}
	last := at(time.Duration(siegeCastles+1) * time.Second)
	r.s.s.answered = siegeCastles - 1
	if a, ok := r.s.Rule(last.Add(time.Second)); ok || r.s.s.quit {
		t.Errorf("Rule = %v %v quit %v before the last list's wait, want a pass", a.Kind(), ok, r.s.s.quit)
	}
	if _, ok := r.s.Rule(last.Add(siegeListWait)); ok || !r.s.s.quit {
		t.Error("the bot did not quit after the last list's wait")
	}

	def := newRig(t, true)
	def.side(botwire.UserRelationSiegeDefender, at(time.Second))
	a, _ := def.s.Rule(at(2 * time.Second))
	if p, err := botwire.DecodeClientPacket(a.Payload()); err != nil || p != (botwire.ClientRequestSiegeDefenderList{CastleID: 1}) {
		t.Errorf("a defender's request decodes to %v, %v, want the defenders' list of castle 1", p, err)
	}

	off := newRig(t, false)
	off.side(botwire.UserRelationSiegeAttacker, at(time.Second))
	if _, ok := off.s.Rule(at(2 * time.Second)); ok {
		t.Error("a bot with Siege mode off asks a list")
	}
}

// TestDeaths: the first deaths of a bot that takes part keep it in; the siegeDeaths-th ends its siege.
// A bot that takes no part keeps no count. A restart's teleport starts the walks afresh.
func TestDeaths(t *testing.T) {
	r := newRig(t, true)
	r.side(botwire.UserRelationSiegeDefender, at(time.Second))
	r.s.Wake(list(castle, true, 0), at(time.Second))
	for i := range siegeDeaths - 1 {
		r.s.Died()
		if r.s.s.quit {
			t.Fatalf("quit after %d deaths", i+1)
		}
	}
	r.s.Died()
	if !r.s.s.quit {
		t.Errorf("not quit after %d deaths", siegeDeaths)
	}
	none := newRig(t, true)
	none.s.Died()
	if none.s.s.deaths != 0 {
		t.Error("a bot with no castle counts a death")
	}

	r.s.s.leaving, r.s.s.stuck, r.s.s.to, r.s.s.tried = 2, 2, botclient.Point{X: 9}, 1
	r.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 100}}, at(time.Minute))
	if r.s.s.leaving != 0 || r.s.s.stuck != 0 || r.s.s.tried != 0 || r.s.s.to != (botclient.Point{}) {
		t.Errorf("a loading-screen teleport left the walk's state %+v", r.s.s)
	}
}

// TestArea: the walker's avoid set keeps within siegeClear of a running battlefield the bot does not fight
// in, but spares the one its ends lie in; a battlefield it fights in is kept out of none.
func TestArea(t *testing.T) {
	r := newRig(t, false)
	if r.s.Area(botclient.Point{}, botclient.Point{X: 100}, t0) != nil {
		t.Error("an area is kept out of with no battlefield running")
	}
	r.at(5000, at(time.Second))
	r.entered(at(time.Second))
	now := at(2 * time.Second)
	from, dest := botclient.Point{X: 1000}, botclient.Point{X: 2000}
	keep := r.s.Area(from, dest, now)
	if keep == nil {
		t.Fatal("no area kept out of a running battlefield")
	}
	if !keep(5000, 0) || !keep(2950, 0) || keep(2800, 0) || keep(5000, 5000) {
		t.Error("the area is not the field and its clear ground")
	}
	if r.s.Area(botclient.Point{X: 5000}, dest, now) != nil {
		t.Error("the field the walk starts in is kept out of: the walk could not leave it")
	}
}

// TestExitsAndEntries: the walk out ends siegeMargin outside the nearest edge, the walk in siegeDepth inside
// it, the nearest edge first.
func TestExitsAndEntries(t *testing.T) {
	z := field(3000, 7000, castle)
	out := exits(z, botclient.Point{X: 3100})
	if len(out) != 4 || out[0].X != 3000-siegeMargin {
		t.Errorf("exits = %v, want four, the west edge's (x %d) first", out, 3000-siegeMargin)
	}
	in := entries(z, botclient.Point{X: 2000})
	if len(in) != 4 || in[0].X != 3000+siegeDepth {
		t.Errorf("entries = %v, want four, the west edge's (x %d) first", in, 3000+siegeDepth)
	}
}

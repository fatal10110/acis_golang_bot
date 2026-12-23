package partyrooms

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID   = int32(0x10000001)
	otherID  = int32(0x10000002)
	leaderNm = "Lea"
)

// room is a room the player Lea leads, free and open to levels 1 to 20.
var room = botclient.PartyRoom{ID: 5, Title: "exp", Location: 1, MinLevel: 1, MaxLevel: 20, Members: 1, MaxMembers: 4, Leader: leaderNm}

var policy = botclient.RoomPolicy{Join: true, ListEvery: 30 * time.Second, Wait: time.Minute, Retry: 2 * time.Minute}

// rig is a level-10 support bot of id selfID volunteering under policy, accepting every
// invitation, over a claim table.
type rig struct {
	t      *testing.T
	w      *botclient.World
	cfg    *botclient.BrainConfig
	claims *botclient.PartyClaims
	r      *Rooms
	ask    facts.RoomAsk
	// errand is whether an errand of the kernel's list is under way.
	errand bool
}

func newRig(t *testing.T) *rig {
	t.Helper()
	cfg := &botclient.BrainConfig{Persona: botclient.Persona{
		Role: botclient.RoleSupport, Rooms: policy,
		JoinParty: func(*botclient.World, string, time.Time) bool { return true },
	}}
	claims := botclient.NewPartyClaims()
	claims.Apply(cfg)
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot1"}, t0)
	w.Self.Level = 10
	g := &rig{t: t, w: w, cfg: cfg, claims: claims}
	g.r = New(Deps{
		World: w, Persona: &cfg.Persona, Cfg: cfg, Ask: &g.ask,
		Errand: func() facts.Errand { return facts.Errand{Active: g.errand} },
	})
	return g
}

// step runs the rule at now and, for a frame, records it as sent, as the kernel's send does.
func (g *rig) step(now time.Time) botclient.ActionKind {
	g.t.Helper()
	a, ok := g.r.Rule(now)
	if !ok {
		return 0
	}
	g.r.Sent(a, now)
	return a.Kind()
}

// listed plays the rule to its first list and hands the list the rooms one second later.
func (g *rig) listed(rooms ...botclient.PartyRoom) time.Time {
	g.t.Helper()
	if k := g.step(t0); k != botclient.ActRoomList {
		g.t.Fatalf("first frame %v, want the room list", k)
	}
	answered := at(time.Second)
	g.r.Event(botclient.PartyMatchList{Rooms: rooms}, answered)
	return answered
}

// TestRuleListsJoinsAndGivesUp: the rule lists the rooms, asks to enter the one a player leads,
// holds the claim on its leader and tells the party claims which room it asked while it waits for
// the invitation, and leaves the room, gives the leader back and holds it for Retry when none comes
// within Wait.
func TestRuleListsJoinsAndGivesUp(t *testing.T) {
	g := newRig(t)
	now := g.listed(room)
	if k := g.step(now); k != botclient.ActRoomJoin {
		t.Fatalf("after the list the frame is %v, want the room join", k)
	}
	if g.ask.Asked() != leaderNm {
		t.Errorf("the party claims are told the room asked is of %q, want %q", g.ask.Asked(), leaderNm)
	}
	if held, _, ok := g.claims.HeldBy(selfID); !ok || held != leaderNm {
		t.Errorf("the bot holds %q (%v), want a claim on %q", held, ok, leaderNm)
	}
	// The server puts the bot into the room.
	g.r.Event(botclient.PartyMatchDetail{RoomID: room.ID}, now)
	if k := g.step(at(30 * time.Second)); k != 0 {
		t.Fatalf("a frame %v while waiting for the invitation", k)
	}
	if k := g.step(now.Add(policy.Wait)); k != botclient.ActRoomWithdraw {
		t.Fatalf("after Wait the frame is %v, want the withdrawal from the room", k)
	}
	if g.ask.Asked() != "" {
		t.Errorf("the room asked is still %q after the bot gave up", g.ask.Asked())
	}
	if held, _, ok := g.claims.HeldBy(selfID); ok {
		t.Errorf("the bot still holds %q after it gave up", held)
	}
}

// TestPickRoom: the first room of the list that the bot may enter is the pick; each of the others
// is skipped for its reason.
func TestPickRoom(t *testing.T) {
	with := func(f func(*botclient.PartyRoom)) botclient.PartyRoom { r := room; f(&r); return r }
	for _, tt := range []struct {
		name  string
		rooms []botclient.PartyRoom
		want  int32
	}{
		{"free room", []botclient.PartyRoom{room}, room.ID},
		{"full", []botclient.PartyRoom{with(func(r *botclient.PartyRoom) { r.Members = r.MaxMembers })}, 0},
		{"level over its range", []botclient.PartyRoom{with(func(r *botclient.PartyRoom) { r.MinLevel = 11 })}, 0},
		{"level under its range", []botclient.PartyRoom{with(func(r *botclient.PartyRoom) { r.MaxLevel = 9 })}, 0},
		{"no leader", []botclient.PartyRoom{with(func(r *botclient.PartyRoom) { r.Leader = "" })}, 0},
		{"its own room", []botclient.PartyRoom{with(func(r *botclient.PartyRoom) { r.Leader = "bot1" })}, 0},
		{"a bot's room", []botclient.PartyRoom{with(func(r *botclient.PartyRoom) { r.Leader = "AbelBot" })}, 0},
		{"the first that fits", []botclient.PartyRoom{with(func(r *botclient.PartyRoom) { r.ID, r.Members = 1, r.MaxMembers }), room}, room.ID},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := newRig(t)
			g.cfg.SetMarkers(botnames.Markers{botnames.DefaultMarker})
			now := g.listed(tt.rooms...)
			a, ok := g.r.Rule(now)
			if tt.want == 0 {
				if ok && a.Kind() == botclient.ActRoomJoin {
					t.Fatalf("asked to enter a room: %+v", a)
				}
				return
			}
			if !ok || a.Kind() != botclient.ActRoomJoin {
				t.Fatalf("the frame is %v (%v), want the join of room %d", a.Kind(), ok, tt.want)
			}
		})
	}
}

// TestPickRoomTakenByAnotherBot: a player another bot of the process holds is no room to ask.
func TestPickRoomTakenByAnotherBot(t *testing.T) {
	g := newRig(t)
	if !g.claims.Claim(leaderNm, otherID, t0) {
		t.Fatal("the other bot could not claim the player")
	}
	now := g.listed(room)
	if a, ok := g.r.Rule(now); ok && a.Kind() == botclient.ActRoomJoin {
		t.Fatal("asked to enter the room of a player another bot holds")
	}
}

// TestNoVolunteeringOnAnErrand: a bot on an errand of the kernel's list lists no rooms.
func TestNoVolunteeringOnAnErrand(t *testing.T) {
	g := newRig(t)
	g.errand = true
	if k := g.step(t0); k != 0 {
		t.Fatalf("a frame %v while an errand is under way", k)
	}
	g.errand = false
	if k := g.step(t0); k != botclient.ActRoomList {
		t.Fatalf("frame %v once the errand ended, want the room list", k)
	}
}

// TestListPacing: the bot lists again no sooner than ListEvery after a list.
func TestListPacing(t *testing.T) {
	g := newRig(t)
	now := g.listed()
	// No room fits: the bot leaves the waiting list, then waits for its next list.
	var kinds []botclient.ActionKind
	for _, d := range []time.Duration{0, 5 * time.Second, 29 * time.Second, 31 * time.Second} {
		if k := g.step(now.Add(d)); k != 0 {
			kinds = append(kinds, k)
		}
	}
	want := []botclient.ActionKind{botclient.ActRoomExit, botclient.ActRoomList}
	if !slices.Equal(kinds, want) {
		t.Fatalf("frames %v, want %v: the exit once, the next list only after ListEvery", kinds, want)
	}
}

// TestAnswerInvite: an invitation to a room is accepted by a bot that may volunteer once it is on the
// waiting list, declined by one that may not, and declined late when no list turn came.
func TestAnswerInvite(t *testing.T) {
	invite := func(g *rig, at time.Time) {
		g.w.Prompts.Room = botclient.RoomInvite{Open: true, Requester: leaderNm, At: at}
	}
	t.Run("accepted on the waiting list", func(t *testing.T) {
		g := newRig(t)
		g.listed()
		invite(g, at(2*time.Second))
		a, ok := g.r.AnswerInvite(at(3 * time.Second))
		if !ok || a.Kind() != botclient.ActRoomAnswer || !a.Yes() {
			t.Fatalf("answer %v yes %v (%v), want an acceptance", a.Kind(), a.Yes(), ok)
		}
		g.r.Sent(a, at(3*time.Second))
		if g.ask.Asked() != leaderNm || g.w.Prompts.Room.Open {
			t.Errorf("after the answer the room asked is %q and the invitation open %v, want %q and closed", g.ask.Asked(), g.w.Prompts.Room.Open, leaderNm)
		}
	})
	t.Run("declined by a bot that may not volunteer", func(t *testing.T) {
		g := newRig(t)
		g.errand = true
		invite(g, t0)
		a, ok := g.r.AnswerInvite(at(time.Second))
		if !ok || a.Kind() != botclient.ActRoomAnswer || a.Yes() {
			t.Fatalf("answer %v yes %v (%v), want a decline", a.Kind(), a.Yes(), ok)
		}
	})
	t.Run("off the waiting list it lists first, and declines past the wait", func(t *testing.T) {
		g := newRig(t)
		invite(g, t0)
		a, ok := g.r.AnswerInvite(at(time.Second))
		if !ok || a.Kind() != botclient.ActRoomRelist {
			t.Fatalf("frame %v (%v), want the list that puts the bot on the waiting list", a.Kind(), ok)
		}
		g.r.Sent(a, at(time.Second))
		a, ok = g.r.AnswerInvite(at(2 * time.Second))
		if !ok || a.Kind() != botclient.ActRoomAnswer || !a.Yes() {
			t.Fatalf("frame %v yes %v (%v), want the acceptance once on the list", a.Kind(), a.Yes(), ok)
		}
	})
	t.Run("late with no list turn", func(t *testing.T) {
		g := newRig(t)
		if !g.claims.ListTurn(at(900 * time.Millisecond)) {
			t.Fatal("no list turn to take")
		}
		invite(g, t0)
		if _, ok := g.r.AnswerInvite(at(time.Second)); ok {
			t.Fatal("answered before the list turn the bot waits for")
		}
		a, ok := g.r.AnswerInvite(at(botclient.RoomInviteLast))
		if !ok || a.Kind() != botclient.ActRoomAnswer || a.Yes() {
			t.Fatalf("frame %v yes %v (%v), want a decline past RoomInviteLast", a.Kind(), a.Yes(), ok)
		}
	})
}

// TestRefusedJoin: the server's refusal 1413 ends the room join in flight, so the leader waits Retry.
func TestRefusedJoin(t *testing.T) {
	g := newRig(t)
	now := g.listed(room)
	if k := g.step(now); k != botclient.ActRoomJoin {
		t.Fatalf("frame %v, want the join", k)
	}
	g.r.Event(botclient.SystemMessage{ID: botclient.MsgCantEnterPartyRoom}, now)
	if g.ask.Asked() != "" {
		t.Errorf("room asked %q after a refusal, want none", g.ask.Asked())
	}
	if _, _, ok := g.claims.HeldBy(selfID); ok {
		t.Error("the bot holds its claim after a refusal")
	}
	g.r.Event(botclient.SystemMessage{ID: 1}, now)
}

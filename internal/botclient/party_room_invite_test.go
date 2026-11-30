package botclient

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The room invitation answers, as the tests name them.
var (
	roomAcceptFrame  = botwire.EncodeAnswerJoinPartyRoom(true)
	roomDeclineFrame = botwire.EncodeAnswerJoinPartyRoom(false)
)

// promptStep runs the prompt rule at now and sends what it decides.
func promptStep(t *testing.T, b *Brain, now time.Time) {
	t.Helper()
	if a, ok := b.rulePrompt(now); ok {
		if sent, err := b.send(a, now); err != nil || !sent {
			t.Fatalf("send %v: %v, %v", a.kind, sent, err)
		}
	}
}

// TestRoomInviteAnswer checks the answer to Lea's room invitation: a bot
// that may volunteer off the waiting list lists the rooms and then
// accepts, one on it accepts at once, and every other declines at once.
func TestRoomInviteAnswer(t *testing.T) {
	tests := []struct {
		name  string
		setup func(b *Brain, c *PartyClaims)
		want  [][]byte
	}{
		{"off the waiting list", nil, [][]byte{roomListFrame, roomAcceptFrame}},
		{"on the waiting list", func(b *Brain, _ *PartyClaims) { b.rooms.waiting = true }, [][]byte{roomAcceptFrame}},
		{"list in flight", func(b *Brain, _ *PartyClaims) {
			b.rooms.listedAt, b.rooms.waiting = t0, true
		}, [][]byte{roomAcceptFrame}},
		{"persona declines", func(b *Brain, _ *PartyClaims) {
			b.persona.JoinParty = func(*World, string, time.Time) bool { return false }
		}, [][]byte{roomDeclineFrame}},
		{"claimed by another bot", func(_ *Brain, c *PartyClaims) { c.claim("Lea", otherBotID, t0) }, [][]byte{roomDeclineFrame}},
		{"in a party", func(b *Brain, _ *PartyClaims) {
			handleAt(t, b, t0, PartySmallWindowAll{LeaderID: leaID, Members: []PartyMember{{ObjectID: leaID, Name: "Lea"}}})
		}, [][]byte{roomDeclineFrame}},
		{"in combat", func(b *Brain, _ *PartyClaims) { b.world.Self.InCombat = true }, [][]byte{roomDeclineFrame}},
		{"on a supply trip", func(b *Brain, _ *PartyClaims) { b.supplyTrip.since = t0 }, [][]byte{roomDeclineFrame}},
		{"damage role", func(b *Brain, _ *PartyClaims) { b.persona.Role = RoleDamage }, [][]byte{roomDeclineFrame}},
		{"asked another room", func(b *Brain, _ *PartyClaims) {
			b.rooms.asked = roomAsk{room: 9, leader: "Kay", at: t0}
		}, [][]byte{roomDeclineFrame}},
		{"in another room", func(b *Brain, _ *PartyClaims) { b.rooms.inRoom = 9 }, [][]byte{roomDeclineFrame}},
		{"keeps a store", func(b *Brain, _ *PartyClaims) { b.world.Self.StoreType = 1 }, [][]byte{roomDeclineFrame}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := NewPartyClaims()
			b, out := roomBrain(t, selfID, claims)
			if tt.setup != nil {
				tt.setup(b, claims)
			}
			handleAt(t, b, t0, ExAskJoinPartyRoom{Requester: "Lea"})
			for d := time.Duration(0); d < partyInviteTimeout; d += time.Second {
				promptStep(t, b, at(d))
			}
			wantFrames(t, out, tt.want...)
			if b.world.Prompts.Room.Open {
				t.Fatalf("the invitation is still open after the answer")
			}
			accepted := bytes.Equal(tt.want[len(tt.want)-1], roomAcceptFrame)
			if got := b.rooms.asked.leader == "Lea"; got != accepted {
				t.Fatalf("asked %q after the answer, accepted %v", b.rooms.asked.leader, accepted)
			}
		})
	}
}

// TestRoomInviteNoListTurn checks that a bot off the waiting list declines
// the invitation once no list turn came within roomInviteLast, giving its
// claim on the requester back, rather than let it lapse.
func TestRoomInviteNoListTurn(t *testing.T) {
	claims := NewPartyClaims()
	b, out := roomBrain(t, selfID, claims)
	handleAt(t, b, t0, ExAskJoinPartyRoom{Requester: "Lea"})
	for d := time.Duration(0); d < partyInviteTimeout; d += time.Second {
		claims.listTurn(at(d)) // another bot of the process takes every turn
		promptStep(t, b, at(d))
		if len(out.frames) == 0 && d >= roomInviteLast {
			t.Fatalf("no answer at %v", d)
		}
	}
	wantFrames(t, out, roomDeclineFrame)
	if n := claims.Held(); n != 0 {
		t.Fatalf("%d claims held after the decline, want 0", n)
	}
}

// TestRoomInviteLateListTurn checks a list turn that frees up only after
// roomInviteLast: the bot declines instead of re-listing, since the answer
// after a re-list would go out on the next tick, after the invitation lapsed.
func TestRoomInviteLateListTurn(t *testing.T) {
	claims := NewPartyClaims()
	b, out := roomBrain(t, selfID, claims)
	handleAt(t, b, t0, ExAskJoinPartyRoom{Requester: "Lea"})
	for d := time.Duration(0); d < roomInviteLast; d += time.Second {
		claims.listTurn(at(d)) // another bot of the process takes every turn
		promptStep(t, b, at(d))
	}
	late := roomInviteLast + roomListGap // the turn is free again
	promptStep(t, b, at(late))
	promptStep(t, b, at(late+time.Second))
	wantFrames(t, out, roomDeclineFrame)
	if n := claims.Held(); n != 0 {
		t.Fatalf("%d claims held after the decline, want 0", n)
	}
}

// TestRoomInviteThenParty checks an accepted invitation: the room it enters
// is its requester's, and the requester's party invitation is accepted
// within RoomPolicy.Wait, past the 15 s claim lapse.
func TestRoomInviteThenParty(t *testing.T) {
	claims := NewPartyClaims()
	b, out := roomBrain(t, selfID, claims)
	b.rooms.waiting = true
	handleAt(t, b, t0, ExAskJoinPartyRoom{Requester: "Lea"})
	promptStep(t, b, t0)
	handleAt(t, b, at(time.Second), PartyMatchDetail{RoomID: 7, MaxMembers: 4, MaxLevel: 20})
	if b.rooms.inRoom != 7 || b.rooms.roomLeader != "Lea" {
		t.Fatalf("in room %d led by %q, want 7 led by Lea", b.rooms.inRoom, b.rooms.roomLeader)
	}
	invited := at(30 * time.Second)
	b.tidyPartyClaim(invited)
	roomStep(t, b, invited)
	handleAt(t, b, invited, AskJoinParty{Requester: "Lea"})
	promptStep(t, b, invited)
	wantFrames(t, out, roomAcceptFrame, botwire.EncodeRequestAnswerJoinParty(true))
}

// TestRoomInviteRefused checks an accepted invitation the server refused
// (1413: full, or a level out of range): the requester waits Retry and the
// bot leaves the waiting list, as after a list.
func TestRoomInviteRefused(t *testing.T) {
	claims := NewPartyClaims()
	b, out := roomBrain(t, selfID, claims)
	handleAt(t, b, t0, ExAskJoinPartyRoom{Requester: "Lea"})
	promptStep(t, b, t0)
	promptStep(t, b, at(time.Second))
	handleAt(t, b, at(2*time.Second), SystemMessage{ID: msgCantEnterPartyRoom})
	roomStep(t, b, at(2*time.Second))
	wantFrames(t, out, roomListFrame, roomAcceptFrame, roomExitFrame)
	if !b.rooms.retry.held("Lea", at(3*time.Second)) {
		t.Fatalf("Lea waits no retry after the refusal")
	}
	if n := claims.Held(); n != 0 {
		t.Fatalf("%d claims held after the refusal, want 0", n)
	}
}

// gmRoomName is a GM's name with the bot marker, as the harness GM's is: a
// known GM's room takes bots all the same.
const gmRoomName = "AdaBot"

// TestRoomFill checks the bots of one process volunteering for a room:
// a known GM's room with N free places gets N of them, no more, and a
// player's room one.
func TestRoomFill(t *testing.T) {
	gmRoom := matchRoom
	gmRoom.Leader, gmRoom.Members, gmRoom.MaxMembers = gmRoomName, 2, 5
	tests := []struct {
		name  string
		room  PartyRoom
		gm    bool
		joins int
	}{
		{"GM room, three places", gmRoom, true, 3},
		{"player room", matchRoom, false, 1},
		{"GM unknown", gmRoom, false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := NewPartyClaims()
			joins := 0
			for i := range int32(5) {
				b, out := roomBrain(t, selfID+i, claims)
				if tt.gm {
					b.world.Objects[gmID] = &Object{Kind: KindPlayer, Name: gmRoomName}
					b.cfg.Authority = NewAuthority(AuthorityConfig{Commanders: []int32{gmID}, Clock: b.clock})
				}
				claims.listed = time.Time{} // each bot lists in a turn of its own
				roomList(t, b, tt.room)
				if len(out.frames) == 2 && bytes.Equal(out.frames[1], roomJoinFrame) {
					joins++
				}
			}
			if joins != tt.joins {
				t.Fatalf("%d bots asked to enter the room, want %d", joins, tt.joins)
			}
		})
	}
}

// TestRoomFillReleases checks that a bot gives its place among a GM room's
// askers back when the server refuses it or it enters the room, so another
// bot may ask.
func TestRoomFillReleases(t *testing.T) {
	gmRoom := matchRoom
	gmRoom.Leader, gmRoom.Members, gmRoom.MaxMembers = gmRoomName, 3, 4
	for _, end := range []Event{SystemMessage{ID: msgCantEnterPartyRoom}, PartyMatchDetail{RoomID: gmRoom.ID}} {
		claims := NewPartyClaims()
		b, _ := roomBrain(t, selfID, claims)
		b.world.Objects[gmID] = &Object{Kind: KindPlayer, Name: gmRoomName}
		b.cfg.Authority = NewAuthority(AuthorityConfig{Commanders: []int32{gmID}, Clock: b.clock})
		answered := roomList(t, b, gmRoom)
		if !claims.claimRoom(gmRoomName, otherBotID, 2) || claims.claimRoom(gmRoomName, otherBotID+1, 2) {
			t.Fatalf("%T: the room's two places hold other than the first bot and one more", end)
		}
		claims.releaseRoom(otherBotID)
		handleAt(t, b, answered, end)
		if !claims.claimRoom(gmRoomName, otherBotID, 1) {
			t.Fatalf("%T: the first bot holds its place after it", end)
		}
	}
}

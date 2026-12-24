package e2e

import (
	"bytes"
	"context"
	"encoding/binary"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Party-matching system messages (acis_golang internal/gameserver/network/
// serverpackets/partymatch.go).
const (
	msgPartyRoomCreated   = 1388
	msgCantEnterPartyRoom = 1413
	msgEnteredPartyRoom   = 1900
	// msgTargetNotFound answers a room invitation answer that reaches no
	// invitation (SystemMessageTargetNotFound).
	msgTargetNotFound = 145
)

// roomJoinBound bounds the bot's room join: its first list comes within
// RoomPolicy.ListEvery of entering the world and each next one within one
// and a half of it, so two lists and a margin.
const roomJoinBound = 3 * time.Minute

// TestLivePartyRoomJoin has a player with an unmarked name open a
// party-matching room next to a partyless support bot: the bot lists the
// rooms near it, asks to enter the player's room, and accepts the player's
// party invitation through the claim table (#438). The GM only brings the
// two together: it carries the bot marker, so a bot enters no room it
// leads (#485).
func TestLivePartyRoomJoin(t *testing.T) {
	t.Parallel()
	livePartyRoomJoin(t, armPresent)
}

// TestLivePartyRoomJoinHunterParty is TestLivePartyRoomJoin for the hunter in a party on the present brain (#1162).
func TestLivePartyRoomJoinHunterParty(t *testing.T) {
	t.Parallel()
	livePartyRoomJoin(t, armPartyPresent)
}

// TestLivePartyRoomJoinNewBrain is TestLivePartyRoomJoinHunterParty on the new brain (internal/brain): the same persona,
// steps and assertions, a bot of an account of its own.
func TestLivePartyRoomJoinNewBrain(t *testing.T) {
	t.Parallel()
	livePartyRoomJoin(t, armPartyNewBrain)
}

// livePartyRoomJoin is the scenario of TestLivePartyRoomJoin for the bot of arm.
func livePartyRoomJoin(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM)
	alone(t, &partyRooms)
	ctx := scenarioCtx(t, 6*time.Minute)
	gm := enterGM(t, ctx, tg)
	gmToOpenGround(t, ctx, gm)
	w := NewWatch(botclient.SystemClock{})
	acc, _ := tg.Account("pr"+arm.suffix, 1)
	volunteer := func() botclient.Persona {
		p := arm.member()()
		p.Rooms.ListEvery = 30 * time.Second
		return p
	}
	claims := botclient.NewPartyClaims()
	b := runBotWith(t, ctx, tg, acc, botSetup{persona: volunteer, tap: w, brain: claims.Apply, session: arm.session})
	name := botOnline(t, ctx, tg, b)
	leaderAcc, _ := tg.Account("pr"+arm.suffix, 2)
	leader := enter(t, ctx, tg, leaderAcc, unmarkedCharacter(t, leaderAcc, roomLeaderNames), nil)
	if botnames.DefaultMarker.Marks(leader.Self.Name) {
		t.Fatalf("the room leader %s carries the bot marker: no bot enters its room", leader.Self.Name)
	}
	recallClient(t, ctx, gm, leader)
	recallBot(t, ctx, tg, gm, name)

	// The leader joins the waiting list, as its window does, then opens a
	// room with places for levels 1-80.
	if err := leader.Send(ctx, botclient.EncodeRequestListPartyWaiting(botclient.RoomsAnywhere, botclient.RoomsAnyLevel)); err != nil {
		t.Fatal(err)
	}
	if _, err := leader.Await(ctx, EntryTimeout, func(ev botclient.Event) bool {
		_, ok := ev.(botclient.PartyMatchList)
		return ok
	}); err != nil {
		t.Fatalf("the leader's rooms list: %v", err)
	}
	if err := leader.Send(ctx, botwire.EncodeRequestManagePartyRoom(0, 4, 1, 80, 0, "e2e room")); err != nil {
		t.Fatal(err)
	}
	if _, err := leader.Await(ctx, EntryTimeout, func(ev botclient.Event) bool {
		m, ok := ev.(botclient.SystemMessage)
		return ok && m.ID == msgPartyRoomCreated
	}); err != nil {
		t.Fatalf("the leader's room opened: %v", err)
	}

	refused := RefusalCheck{
		From:     len(w.Sent()),
		Packet:   func(s Sent) bool { return s.Op == botclient.OpRequestJoinPartyRoom },
		Messages: []int32{msgCantEnterPartyRoom},
	}
	from := w.Len()
	untilServedBy(t, ctx, name+" enters the leader's room", time.Now().Add(roomJoinBound), w, refused, func() string {
		for _, s := range w.Seen(from) {
			if _, ok := s.Event.(botclient.PartyMatchDetail); ok {
				return ""
			}
		}
		return "the room's terms (PartyMatchDetail)"
	})
	if _, err := leader.Await(ctx, EntryTimeout, func(ev botclient.Event) bool {
		m, ok := ev.(botclient.SystemMessage)
		return ok && m.ID == msgEnteredPartyRoom && m.Text[0] == name
	}); err != nil {
		t.Fatalf("the leader hears %s entered its room: %v", name, err)
	}

	if r := invite(t, ctx, leader, name); r != 1 {
		t.Fatalf("%s answered the room leader's invitation %d, want 1", name, r)
	}
	watchUntil(t, ctx, leader, "the room leader leading the bot's party", leaderIs(b, leader.Self.Name), nil)
}

// openRoom puts c on the waiting list, as its window does, then opens a
// room with places for levels 1-80 and maxMembers members.
func openRoom(t *testing.T, ctx context.Context, c *Client, maxMembers int32) {
	t.Helper()
	if err := c.Send(ctx, botclient.EncodeRequestListPartyWaiting(botclient.RoomsAnywhere, botclient.RoomsAnyLevel)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Await(ctx, EntryTimeout, func(ev botclient.Event) bool {
		_, ok := ev.(botclient.PartyMatchList)
		return ok
	}); err != nil {
		t.Fatalf("%s's rooms list: %v", c.Self.Name, err)
	}
	if err := c.Send(ctx, botwire.EncodeRequestManagePartyRoom(0, maxMembers, 1, 80, 0, "e2e room")); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Await(ctx, EntryTimeout, func(ev botclient.Event) bool {
		m, ok := ev.(botclient.SystemMessage)
		return ok && m.ID == msgPartyRoomCreated
	}); err != nil {
		t.Fatalf("%s's room opened: %v", c.Self.Name, err)
	}
}

// heardEntered waits until c hears every bot of names entered its room.
func heardEntered(t *testing.T, ctx context.Context, c *Client, names ...string) {
	t.Helper()
	left := slices.Clone(names)
	if _, err := c.Await(ctx, roomJoinBound, func(ev botclient.Event) bool {
		if m, ok := ev.(botclient.SystemMessage); ok && m.ID == msgEnteredPartyRoom && len(m.Text) > 0 {
			left = slices.DeleteFunc(left, func(n string) bool { return n == m.Text[0] })
		}
		return len(left) == 0
	}); err != nil {
		t.Fatalf("%s hears %v entered its room: %v", c.Self.Name, left, err)
	}
}

// TestLivePartyRoomInvite has a player with an unmarked name invite a
// partyless support bot into its room (RequestAskJoinPartyRoom): the bot,
// off the waiting list, lists the rooms, accepts the invitation and enters
// the room, then accepts the player's party invitation (#845). Its own
// lists are a day apart, so it enters by the invitation alone.
func TestLivePartyRoomInvite(t *testing.T) {
	t.Parallel()
	livePartyRoomInvite(t, armPresent)
}

// TestLivePartyRoomInviteHunterParty is TestLivePartyRoomInvite for the hunter in a party on the present brain (#1162).
func TestLivePartyRoomInviteHunterParty(t *testing.T) {
	t.Parallel()
	livePartyRoomInvite(t, armPartyPresent)
}

// TestLivePartyRoomInviteNewBrain is TestLivePartyRoomInviteHunterParty on the new brain (internal/brain): the same persona,
// steps and assertions, a bot of an account of its own.
func TestLivePartyRoomInviteNewBrain(t *testing.T) {
	t.Parallel()
	livePartyRoomInvite(t, armPartyNewBrain)
}

// livePartyRoomInvite is the scenario of TestLivePartyRoomInvite for the bot of arm.
func livePartyRoomInvite(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM)
	alone(t, &partyRooms)
	ctx := scenarioCtx(t, 6*time.Minute)
	gm := enterGM(t, ctx, tg)
	gmToOpenGround(t, ctx, gm)
	w := NewWatch(botclient.SystemClock{})
	acc, _ := tg.Account("pr"+arm.suffix, 3)
	invitee := func() botclient.Persona {
		p := arm.member()()
		p.Rooms.ListEvery = 24 * time.Hour
		return p
	}
	claims := botclient.NewPartyClaims()
	b := runBotWith(t, ctx, tg, acc, botSetup{persona: invitee, tap: w, brain: claims.Apply, session: arm.session})
	name := botOnline(t, ctx, tg, b)
	leaderAcc, _ := tg.Account("pr"+arm.suffix, 4)
	leader := enter(t, ctx, tg, leaderAcc, unmarkedCharacter(t, leaderAcc, roomLeaderNames), nil)
	if botnames.DefaultMarker.Marks(leader.Self.Name) {
		t.Fatalf("the room leader %s carries the bot marker", leader.Self.Name)
	}
	recallClient(t, ctx, gm, leader)
	recallBot(t, ctx, tg, gm, name)
	openRoom(t, ctx, leader, 4)

	from, seen := len(w.Sent()), w.Len()
	if err := leader.Send(ctx, botwire.EncodeRequestAskJoinPartyRoom(name)); err != nil {
		t.Fatal(err)
	}
	// The invitation lapses after 15 s: the bot answers well within it.
	untilServedBy(t, ctx, name+" enters the leader's room by its invitation", time.Now().Add(20*time.Second), w, RefusalCheck{
		From: from,
		Packet: func(s Sent) bool {
			return s.Op == opcode.GameClientExtended && len(s.Payload) >= 3 &&
				binary.LittleEndian.Uint16(s.Payload[1:3]) == opcode.GameClientAnswerJoinPartyRoom
		},
		Messages: []int32{msgCantEnterPartyRoom, msgTargetNotFound},
	}, func() string {
		for _, s := range w.Seen(seen) {
			if _, ok := s.Event.(botclient.PartyMatchDetail); ok {
				return ""
			}
		}
		return "the room's terms (PartyMatchDetail)"
	})
	heardEntered(t, ctx, leader, name)
	answered := false
	for _, s := range w.Sent()[from:] {
		answered = answered || bytes.Equal(s.Payload, botwire.EncodeAnswerJoinPartyRoom(true))
	}
	if !answered {
		t.Fatalf("%s entered the room with no accepted invitation (AnswerJoinPartyRoom 1)", name)
	}
	if r := invite(t, ctx, leader, name); r != 1 {
		t.Fatalf("%s answered the room leader's invitation %d, want 1", name, r)
	}
	watchUntil(t, ctx, leader, "the room leader leading the bot's party", leaderIs(b, leader.Self.Name), nil)
}

// TestLivePartyRoomGMFill has the GM, a commander of two partyless support
// bots of one process, open a room with three free places next to them:
// both bots list the rooms and enter it, past the one bot per player
// leader, and accept the GM's party invitation (#845).
func TestLivePartyRoomGMFill(t *testing.T) {
	t.Parallel()
	livePartyRoomGMFill(t, armPresent)
}

// TestLivePartyRoomGMFillHunterParty is TestLivePartyRoomGMFill for the hunter in a party on the present brain (#1162).
func TestLivePartyRoomGMFillHunterParty(t *testing.T) {
	t.Parallel()
	livePartyRoomGMFill(t, armPartyPresent)
}

// TestLivePartyRoomGMFillNewBrain is TestLivePartyRoomGMFillHunterParty on the new brain (internal/brain): the same persona,
// steps and assertions, a bot of an account of its own.
func TestLivePartyRoomGMFillNewBrain(t *testing.T) {
	t.Parallel()
	livePartyRoomGMFill(t, armPartyNewBrain)
}

// livePartyRoomGMFill is the scenario of TestLivePartyRoomGMFill for the bot of arm.
func livePartyRoomGMFill(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM)
	alone(t, &partyRooms)
	ctx := scenarioCtx(t, 7*time.Minute)
	gm := enterGM(t, ctx, tg)
	gmToOpenGround(t, ctx, gm)
	volunteer := func() botclient.Persona {
		p := arm.member()()
		p.Rooms.ListEvery = 30 * time.Second
		return p
	}
	claims := botclient.NewPartyClaims()
	setup := func(cfg *botclient.BrainConfig) {
		claims.Apply(cfg)
		commandedBy(gm)(cfg)
	}
	var bots []*botclient.Bot
	var names []string
	var watches []*Watch
	for i := range 2 {
		acc, _ := tg.Account("pr"+arm.suffix, 5+i)
		w := NewWatch(botclient.SystemClock{})
		b := runBotWith(t, ctx, tg, acc, botSetup{persona: volunteer, tap: w, brain: setup, session: arm.session})
		bots, watches = append(bots, b), append(watches, w)
		names = append(names, botOnline(t, ctx, tg, b))
	}
	openRoom(t, ctx, gm.Client, 4)
	for _, name := range names {
		recallBot(t, ctx, tg, gm, name)
	}
	due := time.Now().Add(roomJoinBound)
	for i, w := range watches {
		untilServedBy(t, ctx, names[i]+" enters the GM's room", due, w, RefusalCheck{
			Packet:   func(s Sent) bool { return s.Op == botclient.OpRequestJoinPartyRoom },
			Messages: []int32{msgCantEnterPartyRoom},
		}, func() string {
			for _, s := range w.Seen(0) {
				if _, ok := s.Event.(botclient.PartyMatchDetail); ok {
					return ""
				}
			}
			return "the room's terms (PartyMatchDetail)"
		})
	}
	heardEntered(t, ctx, gm.Client, names...)
	for i, name := range names {
		if r := invite(t, ctx, gm.Client, name); r != 1 {
			t.Fatalf("%s answered the GM's invitation %d, want 1", name, r)
		}
		watchUntil(t, ctx, gm.Client, name+" in the GM's party", leaderIs(bots[i], gm.Self.Name), nil)
	}
}

package botclient_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of the party-matching rooms (docs/parties/rooms.md): a partyless
// support bot lists the rooms players open near it, asks to enter one and
// waits there for the leader's party invitation; and it answers the room
// invitation of a player who found it in the matching list.
//
// The suite has no decoder for the room requests: list, join, withdraw and
// exit. A spec reads those as the bytes of the encoders (the way the duel
// answer is), by the rule that wrote them, and decodes the party invitation
// answers that are decoded.

// pmStep is a frame of the rooms that the bot wrote: what it is, the rule that
// wrote it and when.
type pmStep struct {
	What string
	Rule string
	At   time.Time
}

// pmRoomIDs are the room ids a spec's frame can name.
var pmRoomIDs = []int32{5, 6, 7, 8}

// pmLabel names the room frame f: "list", "exit", "join <room>", "withdraw
// <room>", "answer yes" or "answer no"; "" for any other frame.
func pmLabel(f []byte) string {
	switch {
	case bytes.Equal(f, botwire.EncodeRequestListPartyWaiting(1, -2, 0)):
		return "list"
	case bytes.Equal(f, botwire.EncodeRequestExitPartyMatchingWaitingRoom()):
		return "exit"
	case bytes.Equal(f, botwire.EncodeAnswerJoinPartyRoom(true)):
		return "answer yes"
	case bytes.Equal(f, botwire.EncodeAnswerJoinPartyRoom(false)):
		return "answer no"
	}
	for _, id := range pmRoomIDs {
		switch {
		case bytes.Equal(f, botwire.EncodeRequestJoinPartyRoom(id, -2, 0)):
			return fmt.Sprintf("join %d", id)
		case bytes.Equal(f, botwire.EncodeRequestWithdrawPartyRoom(id)):
			return fmt.Sprintf("withdraw %d", id)
		}
	}
	return ""
}

// pmSteps are the room frames among sent.
func pmSteps(sent []botclient.Sent) []pmStep {
	var steps []pmStep
	for _, f := range sent {
		if what := pmLabel(f.Frame); what != "" {
			steps = append(steps, pmStep{What: what, Rule: f.Rule, At: f.At})
		}
	}
	return steps
}

// roomsFor plays s on for d and returns the room frames it wrote.
func (s *spec) roomsFor(d time.Duration) []pmStep {
	s.t.Helper()
	return pmSteps(s.played(d))
}

// roomNext plays s on to its next room frame, which it must write within the
// bound, and returns it.
func (s *spec) roomNext(within time.Duration) pmStep {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		for len(s.sent) > 0 {
			f := s.sent[0]
			s.sent = s.sent[1:]
			if what := pmLabel(f.Frame); what != "" {
				return pmStep{What: what, Rule: f.Rule, At: f.At}
			}
		}
		due := s.d.Due()
		if due.IsZero() || due.After(deadline) {
			s.t.Fatalf("no room frame within %s", within)
		}
		s.now = due
		if _, err := s.d.Wake(due); err != nil {
			s.t.Fatalf("wake: %v", err)
		}
		s.sent = append(s.sent, s.d.Sent()...)
	}
}

// wantRoom fails the spec unless the next room frame within the bound is what,
// written by rule.
func (s *spec) wantRoom(within time.Duration, rule, what string) pmStep {
	s.t.Helper()
	st := s.roomNext(within)
	if st.What != what || st.Rule != rule {
		s.t.Fatalf("next room frame = %q of rule %q, want %q of rule %q", st.What, st.Rule, what, rule)
	}
	return st
}

// pmVolunteer makes a persona that volunteers for the rooms at the pace the
// floors allow: a support healer, listing every 30 s, waiting a minute for
// the leader's invitation and asking a leader again after 2 minutes.
func pmVolunteer(cfg *botclient.BrainConfig) {
	cfg.Persona.Role = botclient.RoleSupport
	cfg.Persona.Rooms = botclient.RoomPolicy{Join: true, ListEvery: 30 * time.Second, Wait: time.Minute, Retry: 2 * time.Minute}
}

// pmRoom is the room of the player leader, id id: free, open to levels 1-20.
func pmRoom(id int32, leader string) botclient.PartyRoom {
	return botclient.PartyRoom{ID: id, Title: "exp", Location: 1, MinLevel: 1, MaxLevel: 20, Members: 1, MaxMembers: 4, Leader: leader}
}

// pmDetail is the window of the room id that the server shows a bot that
// entered it.
func pmDetail(id int32) botclient.PartyMatchDetail {
	return botclient.PartyMatchDetail{RoomID: id, MaxMembers: 4, MinLevel: 1, MaxLevel: 20, Location: 1, Title: "exp"}
}

// lists plays s to its next list of the rooms, which it writes within the
// bound, and answers it with rooms.
func (s *spec) lists(within time.Duration, rooms ...botclient.PartyRoom) pmStep {
	s.t.Helper()
	st := s.wantRoom(within, "rooms", "list")
	s.feed(botclient.PartyMatchList{Rooms: rooms})
	return st
}

// entersRoom plays s through a list that shows room, its join and the
// server's window of the room: the bot waits for the leader's invitation.
func (s *spec) entersRoom(room botclient.PartyRoom) pmStep {
	s.t.Helper()
	s.lists(30*time.Second, room)
	st := s.wantRoom(5*time.Second, "rooms", fmt.Sprintf("join %d", room.ID))
	s.feed(pmDetail(room.ID))
	return st
}

// invitedBy plays the leader's party invitation: the bot accepts it, and the
// server answers with the party's window.
func (s *spec) invitedBy(requester string) {
	s.t.Helper()
	s.feed(botclient.AskJoinParty{Requester: requester})
	got := s.heard(10*time.Second, botwire.ClientRequestAnswerJoinParty{})
	if got != (botwire.ClientRequestAnswerJoinParty{Accept: true}) {
		s.t.Fatalf("the invitation of %s answered %+v, want an accept", requester, got)
	}
	s.joined(botclient.Point{X: 50})
}

// pmSecond is the second bot of claims, volunteering as the first.
func pmBots(t *testing.T, n int, tweak ...func(*botclient.BrainConfig)) ([]*spec, *botclient.PartyClaims) {
	t.Helper()
	claims := botclient.NewPartyClaims()
	tweak = append([]func(*botclient.BrainConfig){pmVolunteer}, tweak...)
	var bots []*spec
	for i := range n {
		bots = append(bots, pcBot(t, claims, selfID+int32(i)*0x100, fmt.Sprintf("bot%d", i+1), tweak...))
	}
	return bots, claims
}

// Features: partyrooms.
//
// A support bot that is free lists the rooms near it within ListEvery of
// first being free, asks for the levels that fit it, and leaves the waiting
// list when no answer comes within 5 s; its next list comes ListEvery to half
// as much again after the last.
func TestSpecPartyRoomListsOnItsCadence(t *testing.T) {
	bots, _ := pmBots(t, 1)
	s := bots[0]
	start := s.now
	first := s.wantRoom(30*time.Second, "rooms", "list")
	if d := first.At.Sub(start); d > 30*time.Second {
		t.Errorf("the first list came %s in, want within 30 s", d)
	}
	// The server does not answer: the bot leaves the waiting list.
	quit := s.wantRoom(10*time.Second, "rooms", "exit")
	if d := quit.At.Sub(first.At); d < 5*time.Second || d > 7*time.Second {
		t.Errorf("the bot left the waiting list %s after its list, want 5 to 7 s", d)
	}
	second := s.wantRoom(60*time.Second, "rooms", "list")
	if d := second.At.Sub(first.At); d < 30*time.Second || d > 46*time.Second {
		t.Errorf("the second list came %s after the first, want 30 s to 45 s", d)
	}
}

// Features: partyrooms.
//
// A bot lists only while it may volunteer: it is a support (or stranded) bot
// with a JoinParty and a claim table, the policy on, alive and in no party.
func TestSpecPartyRoomListsOnlyWhileFree(t *testing.T) {
	plain := func(t *testing.T, tweak func(*botclient.BrainConfig)) *spec {
		t.Helper()
		claims := botclient.NewPartyClaims()
		return pcBot(t, claims, selfID, "bot1", pmVolunteer, tweak)
	}
	tests := []struct {
		name  string
		lists bool
		build func(t *testing.T) *spec
	}{
		{"free", true, func(t *testing.T) *spec { return plain(t, func(*botclient.BrainConfig) {}) }},
		{"damage role", false, func(t *testing.T) *spec {
			return plain(t, func(cfg *botclient.BrainConfig) { cfg.Persona.Role = botclient.RoleDamage })
		}},
		{"policy off", false, func(t *testing.T) *spec {
			return plain(t, func(cfg *botclient.BrainConfig) { cfg.Persona.Rooms.Join = false })
		}},
		{"no JoinParty", false, func(t *testing.T) *spec {
			return plain(t, func(cfg *botclient.BrainConfig) { cfg.Persona.JoinParty = nil })
		}},
		{"no claim table", false, func(t *testing.T) *spec {
			cfg := specConfig()
			pmVolunteer(&cfg)
			s := newSpec(t, cfg)
			s.enter(me(0, 20, 0), leader)
			return s
		}},
		{"dead", false, func(t *testing.T) *spec {
			s := plain(t, func(*botclient.BrainConfig) {})
			s.feed(botclient.Die{ObjectID: selfID})
			return s
		}},
		{"in a party", false, func(t *testing.T) *spec {
			s := plain(t, func(*botclient.BrainConfig) {})
			s.joins(botclient.Point{X: 50})
			return s
		}},
		{"under a party slot", false, func(t *testing.T) *spec {
			s := plain(t, func(*botclient.BrainConfig) {})
			s.slot(botclient.CommandJoin, leaderName)
			return s
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.build(t)
			listed := false
			for _, st := range s.roomsFor(60 * time.Second) {
				listed = listed || st.What == "list"
			}
			if listed != tt.lists {
				t.Errorf("listed the rooms within a minute = %v, want %v", listed, tt.lists)
			}
		})
	}
}

// Features: partyrooms, errand.
//
// A bot on an errand lists no rooms: the errand is a claim on the bot's
// time, as it is on its invitations.
func TestSpecPartyRoomListsNotOnErrand(t *testing.T) {
	for _, row := range []errandRow{trainerTalking, shopTalking, keeperTalking} {
		t.Run(row.name, func(t *testing.T) {
			cfg := row.config(t)
			pmVolunteer(&cfg)
			botclient.NewPartyClaims().Apply(&cfg)
			s := row.reach(t, cfg)
			for _, st := range s.roomsFor(45 * time.Second) {
				if st.What == "list" {
					t.Fatalf("listed the rooms at %s on its errand", st.At.Sub(specStart))
				}
			}
		})
	}
}

// Features: partyrooms.
//
// A stranded bot, which finds no spot for its level, lists at once: the rooms
// are its way out, so its first list does not wait for a random part of
// ListEvery.
func TestSpecPartyRoomStrandedListsAtOnce(t *testing.T) {
	claims := botclient.NewPartyClaims()
	cfg := specConfig()
	cfg.Persona.Rooms = botclient.RoomPolicy{Join: true, ListEvery: 10 * time.Minute, Wait: time.Minute, Retry: 2 * time.Minute}
	claims.Apply(&cfg)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: "high", MinLevel: 70, MaxLevel: 75, MaximumNPCs: 3}}, 1)
	cfg.Nav = botclient.FixtureNav(t)
	// Held by a claim for its first 15 s, the bot may first volunteer once it
	// found out it is stranded, and lists then, not up to ListEvery later.
	// Without the claim, a bot stranded from its first wake draws a random
	// first list as any other (#1335): the spec does not assert that.
	if !claims.Claim(strangerName, selfID, specStart) {
		t.Fatal("claim refused")
	}
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), leader)
	first := s.wantRoom(30*time.Second, "rooms", "list")
	if d := first.At.Sub(specStart); d < 15*time.Second {
		t.Errorf("listed %s in, before the claim lapsed", d)
	}
}

// Features: partyrooms.
//
// A list is answered by the first room the bot may enter that no other bot
// claimed: with a place, its level range holding the bot's level, led by
// another player who is no bot; else the bot leaves the waiting list.
func TestSpecPartyRoomPicksARoom(t *testing.T) {
	full, high, own, botLed := pmRoom(5, "Lea"), pmRoom(5, "Lea"), pmRoom(5, "bot1"), pmRoom(5, "PiaBot")
	full.Members = full.MaxMembers
	high.MinLevel = 21
	tests := []struct {
		name  string
		rooms []botclient.PartyRoom
		held  string // a player some other bot of the process holds
		want  string
	}{
		{name: "an open room", rooms: []botclient.PartyRoom{pmRoom(5, "Lea")}, want: "join 5"},
		{name: "no room", want: "exit"},
		{name: "room full", rooms: []botclient.PartyRoom{full}, want: "exit"},
		{name: "level out of range", rooms: []botclient.PartyRoom{high}, want: "exit"},
		{name: "its own room", rooms: []botclient.PartyRoom{own}, want: "exit"},
		{name: "a bot leads it", rooms: []botclient.PartyRoom{botLed}, want: "exit"},
		{name: "another bot holds the leader", rooms: []botclient.PartyRoom{pmRoom(5, "Lea")}, held: "Lea", want: "exit"},
		{name: "the second room fits", rooms: []botclient.PartyRoom{full, pmRoom(6, "Lea")}, want: "join 6"},
		{name: "the first of two", rooms: []botclient.PartyRoom{pmRoom(5, "Lea"), pmRoom(6, "Mia")}, want: "join 5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bots, claims := pmBots(t, 1)
			if tt.held != "" && !claims.Claim(tt.held, pcOtherID, specStart) {
				t.Fatal("claim refused")
			}
			s := bots[0]
			s.lists(30*time.Second, tt.rooms...)
			s.wantRoom(5*time.Second, "rooms", tt.want)
			// A room asked for is the bot's claim on its leader.
			if strings.HasPrefix(tt.want, "join") {
				if got, _, ok := claims.HeldBy(selfID); !ok || got == "" {
					t.Errorf("the bot asked for a room and holds no leader")
				}
			}
		})
	}
}

// Features: partyrooms, partyclaim.
//
// The bot that asked to enter a room keeps its claim on the leader through the
// 15 s a claim lasts without a party, waiting there for the invitation; when
// none comes within Wait it leaves the room, gives the leader back, and asks
// that leader's room again only after Retry (2 min at least).
func TestSpecPartyRoomGivesUpAndRetries(t *testing.T) {
	bots, claims := pmBots(t, 1)
	s := bots[0]
	room := pmRoom(5, leaderName)
	s.entersRoom(room)
	if got := s.roomsFor(57 * time.Second); len(got) != 0 {
		t.Fatalf("room frames while waiting for the invitation: %+v", got)
	}
	if got := pcHolds(claims, selfID); got != leaderName {
		t.Errorf("57 s into its wait the bot holds %q, want %q", got, leaderName)
	}
	left := s.wantRoom(10*time.Second, "rooms", "withdraw 5")
	if got := pcHolds(claims, selfID); got != "" {
		t.Errorf("after giving up the bot holds %q, want none", got)
	}
	// The next list comes a whole ListEvery after, the room's leader is held
	// back for 2 minutes: the bot leaves the waiting list on every list until then.
	var joined time.Time
	for first := true; joined.IsZero(); first = false {
		listed := s.lists(60*time.Second, room)
		if d := listed.At.Sub(left.At); first && d < 30*time.Second {
			t.Fatalf("listed %s after giving up, want 30 s at least", d)
		}
		if st := s.roomNext(5 * time.Second); st.What == "join 5" {
			joined = st.At
		} else if st.What != "exit" {
			t.Fatalf("after a list, %q", st.What)
		}
		if s.now.Sub(left.At) > 4*time.Minute {
			t.Fatal("never asked the room again")
		}
	}
	if d := joined.Sub(left.At); d < 2*time.Minute || d > 170*time.Second {
		t.Errorf("asked the room again %s after giving up, want 2 min to 2 min 50 s", d)
	}
}

// Features: partyrooms, partyclaim.
//
// A refused join (system message 1413) leaves the bot on the waiting list: it
// gives the leader back, leaves the list and asks the leader again only
// after Retry.
func TestSpecPartyRoomRefusedJoin(t *testing.T) {
	bots, claims := pmBots(t, 1)
	s := bots[0]
	room := pmRoom(5, leaderName)
	s.lists(30*time.Second, room)
	refused := s.wantRoom(5*time.Second, "rooms", "join 5")
	s.feed(botclient.SystemMessage{ID: 1413})
	s.wantRoom(5*time.Second, "rooms", "exit")
	if got := pcHolds(claims, selfID); got != "" {
		t.Errorf("after the refusal the bot holds %q, want none", got)
	}
	// The next list shows the room again; its leader is held back.
	listed := s.lists(60*time.Second, room)
	if d := listed.At.Sub(refused.At); d < 30*time.Second || d > 50*time.Second {
		t.Errorf("listed %s after the refusal, want 30 s to 50 s", d)
	}
	s.wantRoom(5*time.Second, "rooms", "exit")
}

// Features: partyrooms, partyclaim.
//
// Only the refusal of a room join (1413) is one: another system message
// leaves the leader claimed and the bot waiting for its invitation.
func TestSpecPartyRoomIgnoresOtherMessages(t *testing.T) {
	bots, claims := pmBots(t, 1)
	s := bots[0]
	s.entersRoom(pmRoom(5, leaderName))
	s.feed(botclient.SystemMessage{ID: 1414})
	if got := s.roomsFor(30 * time.Second); len(got) != 0 {
		t.Errorf("room frames after an unrelated message: %+v", got)
	}
	if got := pcHolds(claims, selfID); got != leaderName {
		t.Errorf("the bot holds %q, want %q", got, leaderName)
	}
}

// Features: partyrooms, party.
//
// The leader's invitation answers the bot's wait: it joins and stays in the
// room for as long as its party lasts, then withdraws from the room when the
// party ends, or when another player than the room's leader leads it.
func TestSpecPartyRoomInPartyWithdrawsAtEnd(t *testing.T) {
	for _, tc := range []struct {
		name string
		// ends is what the server shows when the party goes.
		ends []botclient.Event
	}{
		{"party ends", []botclient.Event{botclient.PartySmallWindowDeleteAll{}}},
		{"another leads it", []botclient.Event{
			botclient.PartySmallWindowDeleteAll{},
			botclient.PartySmallWindowAll{LeaderID: strangerID, Members: []botclient.PartyMember{
				{ObjectID: strangerID, Name: strangerName, HP: 100, MaxHP: 100, Level: 20},
				leaderRow,
			}},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bots, _ := pmBots(t, 1)
			s := bots[0]
			s.entersRoom(pmRoom(5, leaderName))
			s.invitedBy(leaderName)
			if got := s.roomsFor(2 * time.Minute); len(got) != 0 {
				t.Fatalf("room frames while in the room's party: %+v", got)
			}
			s.feed(tc.ends...)
			s.wantRoom(5*time.Second, "rooms", "withdraw 5")
		})
	}
}

// Features: partyrooms.
//
// A room closed under the bot (its leader disbanded it, or ousted the bot)
// puts it back on the waiting list, which it leaves at once.
func TestSpecPartyRoomClosedLeavesWaitingList(t *testing.T) {
	bots, _ := pmBots(t, 1)
	s := bots[0]
	s.entersRoom(pmRoom(5, leaderName))
	s.invitedBy(leaderName)
	s.feed(botclient.ExClosePartyRoom{})
	s.wantRoom(5*time.Second, "rooms", "exit")
	// In its party, and out of the room: it asks for nothing more.
	if got := s.roomsFor(2 * time.Minute); len(got) != 0 {
		t.Errorf("room frames after the room closed: %+v", got)
	}
}

// pmInvited is the invitation into the room of requester, handed to s.
func (s *spec) pmInvited(requester string) {
	s.t.Helper()
	s.feed(botclient.ExAskJoinPartyRoom{Requester: requester})
}

// Features: partyrooms, prompts.
//
// A room invitation a volunteering bot accepts: off the waiting list it lists
// the rooms first (rule prompt), since the server takes it into the room only
// from there, and answers yes on the next tick; the leader is its claim, and
// it waits for the party invitation as for a room it asked for.
func TestSpecPartyRoomInviteAccepted(t *testing.T) {
	bots, claims := pmBots(t, 1)
	s := bots[0]
	s.pmInvited(leaderName)
	s.wantRoom(5*time.Second, "prompt", "list")
	s.wantRoom(5*time.Second, "prompt", "answer yes")
	if got := pcHolds(claims, selfID); got != leaderName {
		t.Errorf("the bot that took the invitation holds %q, want %q", got, leaderName)
	}
	s.feed(pmDetail(7))
	s.invitedBy(leaderName)
	if got := s.roomsFor(2 * time.Minute); len(got) != 0 {
		t.Errorf("room frames in the party its invitation led to: %+v", got)
	}
	if got := pcHolds(claims, selfID); got != leaderName {
		t.Errorf("in the party the bot holds %q, want %q", got, leaderName)
	}
}

// Features: partyrooms, prompts.
//
// A bot already on the waiting list answers the invitation at once, with no
// list of its own.
func TestSpecPartyRoomInviteAnsweredOnWaitingList(t *testing.T) {
	bots, _ := pmBots(t, 1)
	s := bots[0]
	s.wantRoom(30*time.Second, "rooms", "list")
	s.feed(botclient.PartyMatchList{})
	s.pmInvited(leaderName)
	if st := s.roomNext(5 * time.Second); st.What != "answer yes" || st.Rule != "prompt" {
		t.Errorf("the bot on the waiting list wrote %q of rule %q first, want %q of rule prompt", st.What, st.Rule, "answer yes")
	}
}

// Features: partyrooms, partyclaim.
//
// An accepted room invitation whose party invitation never comes is a wait
// like any other: after Wait the bot leaves the room and gives the leader
// back.
func TestSpecPartyRoomInviteNoPartyInvitation(t *testing.T) {
	bots, claims := pmBots(t, 1)
	s := bots[0]
	s.pmInvited(leaderName)
	s.wantRoom(5*time.Second, "prompt", "list")
	yes := s.wantRoom(5*time.Second, "prompt", "answer yes")
	s.feed(pmDetail(7))
	if got := s.roomsFor(57 * time.Second); len(got) != 0 {
		t.Fatalf("room frames while waiting: %+v", got)
	}
	if got := pcHolds(claims, selfID); got != leaderName {
		t.Errorf("57 s on the bot holds %q, want %q", got, leaderName)
	}
	left := s.wantRoom(10*time.Second, "rooms", "withdraw 7")
	if d := left.At.Sub(yes.At); d < time.Minute || d > 63*time.Second {
		t.Errorf("left the room %s after accepting, want a minute", d)
	}
	if got := pcHolds(claims, selfID); got != "" {
		t.Errorf("after giving up the bot holds %q, want none", got)
	}
}

// Features: partyrooms, prompts.
//
// A bot that finds no list turn within 10 s of the invitation declines it
// rather than let it lapse, and gives the leader back: other bots of the
// process listing the rooms keep it waiting.
func TestSpecPartyRoomInviteNoListTurn(t *testing.T) {
	bots, claims := pmBots(t, 1)
	s := bots[0]
	s.pmInvited(leaderName)
	var steps []pmStep
	// Another bot of the process lists the rooms at every moment of the
	// bot's wakes (a turn is one list per 500 ms), so none is left for it.
	for end := s.now.Add(12 * time.Second); ; {
		due := s.d.Due()
		if due.After(end) {
			break
		}
		claims.ListTurn(due)
		s.now = due
		if _, err := s.d.Wake(due); err != nil {
			t.Fatalf("wake: %v", err)
		}
		steps = append(steps, pmSteps(s.d.Sent())...)
	}
	if len(steps) != 1 || steps[0].What != "answer no" || steps[0].Rule != "prompt" {
		t.Fatalf("room frames = %+v, want one decline of rule prompt", steps)
	}
	if d := steps[0].At.Sub(specStart); d < 10*time.Second {
		t.Errorf("declined %s after the invitation, want at 10 s or later", d)
	}
	if got := pcHolds(claims, selfID); got != "" {
		t.Errorf("the bot that declined holds %q", got)
	}
}

// Features: partyrooms, prompts.
//
// A room invitation the bot cannot take is declined at once, by rule prompt
// and with no list of its own: it is not a volunteer, its persona refuses the
// leader, another bot holds the leader, it holds another leader or is in a
// party, or the leader is the bot itself.
func TestSpecPartyRoomInviteDeclined(t *testing.T) {
	tests := []struct {
		name  string
		tweak func(*botclient.BrainConfig)
		setup func(t *testing.T, s *spec, claims *botclient.PartyClaims)
	}{
		{name: "damage role", tweak: func(cfg *botclient.BrainConfig) { cfg.Persona.Role = botclient.RoleDamage }},
		{name: "policy off", tweak: func(cfg *botclient.BrainConfig) { cfg.Persona.Rooms.Join = false }},
		{name: "no JoinParty", tweak: func(cfg *botclient.BrainConfig) { cfg.Persona.JoinParty = nil }},
		{name: "persona refuses", tweak: func(cfg *botclient.BrainConfig) {
			cfg.Persona.JoinParty = func(*botclient.World, string, time.Time) bool { return false }
		}},
		{name: "leader held by another bot", setup: func(t *testing.T, _ *spec, claims *botclient.PartyClaims) {
			if !claims.Claim(leaderName, pcOtherID, specStart) {
				t.Fatal("claim refused")
			}
		}},
		{name: "holds another leader", setup: func(t *testing.T, _ *spec, claims *botclient.PartyClaims) {
			if !claims.Claim(strangerName, selfID, specStart) {
				t.Fatal("claim refused")
			}
		}},
		{name: "in a party", setup: func(_ *testing.T, s *spec, _ *botclient.PartyClaims) { s.joins(botclient.Point{X: 50}) }},
		{name: "own name", setup: func(*testing.T, *spec, *botclient.PartyClaims) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := botclient.NewPartyClaims()
			var tweaks []func(*botclient.BrainConfig)
			tweaks = append(tweaks, pmVolunteer)
			if tt.tweak != nil {
				tweaks = append(tweaks, tt.tweak)
			}
			s := pcBot(t, claims, selfID, "bot1", tweaks...)
			if tt.setup != nil {
				tt.setup(t, s, claims)
			}
			requester := leaderName
			if tt.name == "own name" {
				requester = "bot1"
			}
			s.pmInvited(requester)
			// The rule of the rooms may list meanwhile, as any free bot does.
			var answers []pmStep
			for _, st := range s.roomsFor(12 * time.Second) {
				if st.Rule == "prompt" {
					answers = append(answers, st)
				}
			}
			if len(answers) != 1 || answers[0].What != "answer no" {
				t.Errorf("frames of rule prompt = %+v, want one decline", answers)
			}
		})
	}
}

// Features: partyrooms, prompts.
//
// Once the bot asked for a room, an invitation into another room is declined:
// one room join at a time.
func TestSpecPartyRoomInviteWhileAsked(t *testing.T) {
	bots, _ := pmBots(t, 1)
	s := bots[0]
	s.entersRoom(pmRoom(5, leaderName))
	s.pmInvited(strangerName)
	if st := s.roomNext(5 * time.Second); st.What != "answer no" || st.Rule != "prompt" {
		t.Errorf("room frame %q of rule %q, want the decline of rule prompt", st.What, st.Rule)
	}
}

// Features: partyrooms, partyclaim, kernel.
//
// A player's room takes one bot of the process, as a party invitation does; a
// room of a GM the bots know takes as many bots as it has places (the GM keeps
// every bot, docs/parties/rooms.md).
func TestSpecPartyRoomFill(t *testing.T) {
	gm := func(cfg *botclient.BrainConfig) {
		cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{pcGM}, Clock: botclient.NewFakeClock(specStart)})
	}
	gmInSight := botclient.CharInfo{ObjectID: pcGM, Name: "GM", Pos: botclient.Point{X: 50}}
	tests := []struct {
		name   string
		leader string
		free   int32
		// want is what each of three bots does with the list that shows the room.
		want [3]string
	}{
		{name: "a player's room", leader: "Lea", free: 3, want: [3]string{"join 5", "exit", "exit"}},
		{name: "a GM's room of two places", leader: "GM", free: 2, want: [3]string{"join 5", "join 5", "exit"}},
		{name: "a GM's room of one place", leader: "GM", free: 1, want: [3]string{"join 5", "exit", "exit"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bots, claims := pmBots(t, 3, gm)
			room := pmRoom(5, tt.leader)
			room.MaxMembers = room.Members + tt.free
			for i, s := range bots {
				s.feed(gmInSight)
				s.lists(30*time.Second, room)
				if st := s.roomNext(5 * time.Second); st.What != tt.want[i] || st.Rule != "rooms" {
					t.Errorf("bot %d wrote %q of rule %q, want %q of rule rooms", i+1, st.What, st.Rule, tt.want[i])
				}
			}
			// A GM is never claimed as a player is.
			if got := claims.Held(); tt.leader == "GM" && got != 0 {
				t.Errorf("%d leaders held for a GM's room, want 0", got)
			}
		})
	}
}

// Features: partyrooms.
//
// A GM's room fills up as its places go: a bot that entered it no longer
// counts among those asking, so a later list that shows the room with one
// place less still lets the next bot ask.
func TestSpecPartyRoomFillAsBotsEnter(t *testing.T) {
	gm := func(cfg *botclient.BrainConfig) {
		cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{pcGM}, Clock: botclient.NewFakeClock(specStart)})
	}
	gmInSight := botclient.CharInfo{ObjectID: pcGM, Name: "GM", Pos: botclient.Point{X: 50}}
	bots, _ := pmBots(t, 2, gm)
	first, second := bots[0], bots[1]
	first.feed(gmInSight)
	second.feed(gmInSight)
	room := pmRoom(5, "GM")
	room.MaxMembers = 3
	first.lists(30*time.Second, room)
	first.wantRoom(5*time.Second, "rooms", "join 5")
	first.feed(pmDetail(5))
	// The room now holds the first bot, and has one place left.
	room.Members = 2
	second.lists(30*time.Second, room)
	second.wantRoom(5*time.Second, "rooms", "join 5")
}

// Features: partyrooms.
//
// The bots of one process ask for the rooms no faster than one list per
// 500 ms between them: two bots invited at the same moment re-list one after
// the other.
func TestSpecPartyRoomListPacingAcrossBots(t *testing.T) {
	bots, _ := pmBots(t, 2)
	a, b := bots[0], bots[1]
	a.pmInvited(leaderName)
	b.pmInvited(strangerName)
	first := a.wantRoom(5*time.Second, "prompt", "list")
	second := b.wantRoom(10*time.Second, "prompt", "list")
	if d := second.At.Sub(first.At); d < 500*time.Millisecond {
		t.Errorf("the second bot listed %s after the first, want 500 ms at least", d)
	}
	// The bots go on to answer, neither declining for want of a turn.
	a.wantRoom(5*time.Second, "prompt", "answer yes")
	b.wantRoom(10*time.Second, "prompt", "answer yes")
}

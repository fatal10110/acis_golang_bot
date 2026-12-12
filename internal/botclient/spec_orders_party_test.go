package botclient_test

// The orders around the bot's party (docs/brain-orders.md).

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// unstuck is the user command of /unstuck.
const unstuck = 52

// joinedBy is the window of a party the leader of sight leads, the bot its
// second member.
var joinedBy = botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}}

// slot puts the bot under the panel's party order c.
func (s *spec) slot(kind botclient.CommandKind, arg string) {
	s.t.Helper()
	if _, err := s.d.Bot().Command(botclient.Command{Kind: kind, Arg: arg}); err != nil {
		s.t.Fatal(err)
	}
	if err := s.d.Mail(s.now); err != nil {
		s.t.Fatal(err)
	}
}

// invites counts the party invitations among frames.
func invites(frames []botwire.ClientPacket) int {
	n := 0
	for _, p := range frames {
		if _, ok := p.(botwire.ClientRequestJoinParty); ok {
			n++
		}
	}
	return n
}

// actsOn reports whether frames select or talk to the object id.
func actsOn(frames []botwire.ClientPacket, id int32) bool {
	for _, p := range frames {
		if a, ok := p.(botwire.ClientAction); ok && a.ObjectID == id {
			return true
		}
	}
	return false
}

// Features: party lead, party window.
//
// A disbanded party's members are not invited again at once: their names are
// read from the window the disbanding clears.
func TestSpecOrderPartyLeadBeforeApply(t *testing.T) {
	s := newSpec(t, specConfig())
	s.enter(me(0, 20, 0), leader)
	s.slot(botclient.CommandLead, leaderName)
	if invites(s.framesFor(10*time.Second)) == 0 {
		t.Fatal("no invitation")
	}
	s.feed(botclient.JoinParty{Response: 1})
	s.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{leaderRow}})
	s.framesFor(20 * time.Second)
	s.feed(botclient.PartySmallWindowDeleteAll{})
	if n := invites(s.framesFor(20 * time.Second)); n != 0 {
		t.Fatalf("%d invitations right after the disbanding, want none", n)
	}
}

// Features: party travel, party window.
//
// A leader's gatekeeper jump is told by where the leader stood, which the
// jump overwrites.
func TestSpecOrderPartyTripBeforeApply(t *testing.T) {
	const gk int32 = 0x20000009
	at := botclient.Point{X: 2000}
	cfg := specConfig()
	cfg.Nav, cfg.Travel = botclient.FixtureNav(t), botclient.FixtureTravelMap()
	s := newSpec(t, cfg)
	there := leader
	there.Pos = at
	s.enter(me(0, 20, 0), there, botclient.NPCInfo{ObjectID: gk, NPCID: 30006, Pos: at}, itemGained(0x30000009, 57, 5000))
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	s.feed(joinedBy)
	s.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: botclient.Point{X: botclient.TravelDest}})
	if !actsOn(s.framesFor(time.Minute), gk) {
		t.Fatal("did not follow through the gatekeeper")
	}
}

// Features: buffer, party window.
//
// A kit buff that lapsed on a member is told by the list the member's new one
// replaces.
func TestSpecOrderBuffLapseBeforeApply(t *testing.T) {
	const cleric, might, shield = 15, 1068, 1040
	s := newSpec(t, specConfig())
	s.enter(me(cleric, 40, 0), leader, knows(might, shield))
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	s.feed(joinedBy)
	had := []botclient.Effect{{SkillID: might, Left: time.Hour}, {SkillID: shield, Left: time.Hour}}
	s.feed(botclient.PartySpelled{ObjectID: leaderID, Effects: had})
	s.feed(botclient.PartySpelled{ObjectID: leaderID})
	s.framesFor(3 * time.Second)
	if got := s.d.Bot().Status().BuffsLapsed; got != 2 {
		t.Fatalf("%d buffs lapsed, want 2", got)
	}
}

// Features: spots, party window.
//
// A bot that joins a party it does not lead gives its spot up: the party in
// the applied window, against the membership of before it.
func TestSpecOrderSpotJoinAfterApply(t *testing.T) {
	spots := botclient.NewSpotRegistry([]datapack.Spot{{Maker: hereSpot, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}}, 1)
	cfg := specConfig()
	cfg.Spots, cfg.Nav = spots, botclient.FixtureNav(t)
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), leader)
	s.framesFor(10 * time.Second)
	if spots.Held(0) != 1 {
		t.Fatal("the bot holds no spot")
	}
	s.feed(joinedBy)
	if got := spots.Held(0); got != 0 {
		t.Fatalf("spot weight %d after joining, want it given up", got)
	}
}

// Features: spots, party lead.
//
// A leader's spot claim weighs its party, which the applied window holds.
func TestSpecOrderSpotWeightAfterApply(t *testing.T) {
	spots := botclient.NewSpotRegistry([]datapack.Spot{{Maker: hereSpot, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}}, 1)
	cfg := specConfig()
	cfg.Spots, cfg.Nav = spots, botclient.FixtureNav(t)
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), leader)
	s.slot(botclient.CommandLead, leaderName)
	s.framesFor(10 * time.Second)
	if spots.Held(0) != 1 {
		t.Fatal("the bot holds no spot")
	}
	s.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{leaderRow}})
	if got := spots.Held(0); got != 2 {
		t.Fatalf("spot weight %d with a member, want 2", got)
	}
}

// Features: party slot, party window.
//
// A join order ends when a player the order does not name leads the bot's
// party: the leader of the applied window.
func TestSpecOrderSlotPartyAfterApply(t *testing.T) {
	s := newSpec(t, specConfig())
	s.enter(me(0, 20, 0), leader)
	s.slot(botclient.CommandJoin, "Beth")
	s.framesFor(2 * time.Second)
	s.feed(joinedBy)
	s.framesFor(2 * time.Second)
	if got := s.d.Bot().Status().Party; got != "" {
		t.Fatalf("party slot %q under a stranger, want none", got)
	}
}

// Features: leader watch, party window.
//
// The leader is watched from the window that names it, so a jump that follows
// in the same read is one of a watched leader: the bot unstucks to follow it.
func TestSpecOrderLeaderWatchAfterApply(t *testing.T) {
	cfg := specConfig()
	cfg.Nav = botclient.FixtureNav(t)
	cfg.Persona.Recover.LeaderWait = 5 * time.Second
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), leader)
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	s.feed(joinedBy, botclient.TeleportToLocation{ObjectID: leaderID, Pos: botclient.Point{X: 40000}})
	for _, p := range s.framesFor(time.Minute) {
		if p == botwire.ClientPacket(botwire.ClientRequestUserCommand{ID: unstuck}) {
			return
		}
	}
	t.Fatal("did not unstuck after its lost leader")
}

// Features: stranding, party window.
//
// A bot that found no spot of its level and then joins a party is carried by
// it: the applied window says it is in one.
func TestSpecOrderPartyEndAfterApply(t *testing.T) {
	claims := botclient.NewPartyClaims()
	cfg := specConfig()
	claims.Apply(&cfg)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: "high", MinLevel: 70, MaxLevel: 75, MaximumNPCs: 3}}, 1)
	cfg.Nav = botclient.FixtureNav(t)
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), leader)
	s.framesFor(10 * time.Second)
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	s.feed(joinedBy)
	s.framesFor(3 * time.Second)
	if _, ok := claims.Purse("bot1"); !ok {
		t.Fatal("a stranded bot that joined a party is not carried")
	}
}

// Features: party travel, gatekeeper trip.
//
// A member's own gatekeeper trip, planned before it joined, ends before the
// trip to its bot leader's town is weighed: with the own trip still on, no
// path is planned and the member would leave the party over it.
func TestSpecOrderJoinTripBeforeFollowTrip(t *testing.T) {
	cfg := specConfig()
	// Two towns a wall apart, the gatekeeper of the near one selling the way.
	cfg.Nav, cfg.Travel, _ = botclient.FixtureGateTrip(t)
	far := datapack.Spot{Maker: "far", Center: datapack.Point{X: botclient.TravelDest}, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{far}, 1)
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0), itemGained(0x30000009, 57, 5000))
	s.framesFor(5 * time.Second) // on its way to the gatekeeper
	s.slot(botclient.CommandJoin, leaderName)
	// The window and the leader's place arrive in one read.
	s.feed(joinedBy, botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: botclient.Point{X: botclient.TravelDest + 30}}}})
	for _, p := range s.framesFor(time.Minute) {
		if p == botwire.ClientPacket(botwire.ClientRequestWithdrawParty{}) {
			t.Fatal("left the party over its own trip")
		}
	}
}

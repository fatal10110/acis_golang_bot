package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of a member left behind by its leader's recall (#1732,
// docs/party-member-deaths.md), the new brain's: a join member of a bot party
// whose leader teleports to the member's own town reads its Scroll of Escape at
// once.

func init() {
	registerSpecs(
		TestSpecLeftMemberReadsItsScroll,
		TestSpecLeftMemberStaysPut,
		TestSpecLeftMemberKeepsItsRecallUnderWay,
		TestSpecLeftMemberStaysWithALeaderBack,
		TestSpecLeftMemberLeavesItsGatekeeperTrip,
	)
}

// leftTown is the one town of the specs' map: 9000 east of followHome.
var leftTown = botclient.Point{X: 10000, Y: 2000}

// leftLanding is where a leader that recalled lands, in leftTown.
var leftLanding = botclient.Point{X: leftTown.X - 200, Y: leftTown.Y}

const leftMessage = "bot: leaving after its leader"

func leftConfig(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := followSlot(specConfig(), 200)
	cfg.Travel = packConfigTowns(leftTown).Travel
	cfg.Nav = botclient.FixtureFlatNav(t, followHome, followAt(100, 0), leftTown, leftLanding)
	return cfg
}

// leftMember is a join member of Leader's bot party standing at at, beside its
// leader, carried in its bag.
func leftMember(t *testing.T, cfg botclient.BrainConfig, at botclient.Point, karma int32, carried ...botclient.Event) *logged {
	t.Helper()
	if !onNewBrain(t) {
		t.Skip("a member's recall after its leader under attack is the new brain's")
	}
	l := newLogged(t, cfg)
	self := me(0, 20, 0)
	self.Pos, self.Karma = at, karma
	lead := followLeader()
	lead.Pos = botclient.Point{X: at.X + 100, Y: at.Y}
	l.enter(append([]botclient.Event{self, lead}, carried...)...)
	l.slot(botclient.CommandJoin, leaderName)
	l.feed(joinedBy)
	l.framesFor(10 * time.Second)
	return l
}

// leaderRecalls is the leader's teleport to to, which takes it out of sight.
func (l *logged) leaderRecalls(to botclient.Point) {
	l.t.Helper()
	l.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: to}, botclient.DeleteObject{ObjectID: leaderID},
		botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: to}}})
}

// Features: death, party.
//
// A member whose leader recalled to its town reads its scroll at once, standing
// or seated, with nothing about or with a monster on it, and once home walks to
// its leader with no second read.
func TestSpecLeftMemberReadsItsScroll(t *testing.T) {
	foe := monster(0x20000001, packNPC, followAt(40, 0))
	hit := botclient.Attack{AttackerID: 0x20000001, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}
	for _, tt := range []struct {
		name    string
		before  []botclient.Event
		sitting bool
	}{
		{name: "quiet"},
		{name: "under attack", before: []botclient.Event{foe, botclient.AutoAttackStart{ObjectID: selfID}, hit}},
		{name: "seated", sitting: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := leftMember(t, leftConfig(t), followHome, 0, carriesEscape...)
			if tt.sitting {
				l.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
			}
			l.feed(tt.before...)
			l.framesFor(time.Second)
			l.leaderRecalls(leftLanding)
			jump := l.now
			if tt.sitting {
				l.want(5*time.Second, "leave", botwire.ClientRequestActionUse{ID: botwire.ActionSitStand})
				l.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitStanding})
			}
			l.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
			if d := l.now.Sub(jump); d > 5*time.Second {
				t.Fatalf("read %s after the leader left", d)
			}
			if r := l.record(leftMessage); r["means"] != "scroll" {
				t.Fatalf("record = %v, want means scroll", r)
			}
			l.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: packEscape, HitTime: packEscapeCast})
			if got := l.played(packEscapeCast - time.Second); len(got) != 0 {
				t.Fatalf("%d frames during the recall, the first of rule %q", len(got), got[0].Rule)
			}
			l.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: leftTown.X - 900, Y: leftTown.Y}},
				botclient.AutoAttackStop{ObjectID: selfID}, botclient.DeleteObject{ObjectID: 0x20000001})
			frames := l.followPlay(30*time.Second, true)
			east, walked := followLast(frames)
			if !walked || east.X <= leftTown.X-700 {
				t.Fatalf("walk to %v (%v) after the landing, want one to the leader", east, walked)
			}
			for _, f := range frames {
				if f.rule == "leave" {
					t.Fatalf("frame %#v of rule leave after the landing", f.p)
				}
			}
		})
	}
}

// Features: death, party.
//
// A member reads no scroll after a leader it does not get to by it, or that is
// no leader of its bot party, and none where a raised bot reads none.
func TestSpecLeftMemberStaysPut(t *testing.T) {
	away := botclient.Point{X: 40000, Y: 2000}
	for _, tt := range []struct {
		name   string
		config func(*botclient.BrainConfig)
		at     botclient.Point
		karma  int32
		scroll bool
		before []botclient.Event
		land   botclient.Point
	}{
		{name: "no scroll", at: followHome, land: leftLanding},
		{name: "the leader lands in another town", at: followHome, scroll: true, land: away},
		{name: "already in the leader's town", at: botclient.Point{X: leftTown.X - 1200, Y: leftTown.Y}, scroll: true, land: leftLanding},
		{name: "karma", at: followHome, karma: 100, scroll: true, land: leftLanding},
		{
			name: "a combat zone", at: followHome, scroll: true, land: leftLanding,
			before: []botclient.Event{botclient.SystemMessage{ID: botclient.MsgEnteredCombatZone}},
		},
		{name: "no travel map", config: func(c *botclient.BrainConfig) { c.Travel = nil }, at: followHome, scroll: true, land: leftLanding},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := leftConfig(t)
			if tt.config != nil {
				tt.config(&cfg)
			}
			var carried []botclient.Event
			if tt.scroll {
				carried = carriesEscape
			}
			l := leftMember(t, cfg, tt.at, tt.karma, carried...)
			l.feed(tt.before...)
			l.leaderRecalls(tt.land)
			if _, leaves := l.escapes(30 * time.Second); leaves != 0 {
				t.Fatalf("%d frames of rule leave", leaves)
			}
		})
	}
	t.Run("a player's party", func(t *testing.T) {
		if !onNewBrain(t) {
			t.Skip("a member's recall after its leader under attack is the new brain's")
		}
		s := followJoined(t, leftConfig(t), followLeader(), carriesEscape...)
		l := &logged{spec: s}
		l.leaderRecalls(leftLanding)
		if _, leaves := l.escapes(30 * time.Second); leaves != 0 {
			t.Fatalf("%d frames of rule leave", leaves)
		}
	})
}

// Features: death, party.
//
// A member raised beside a pack that has read its scroll reads no second one
// when its leader recalls, before the cast starts or after.
func TestSpecLeftMemberKeepsItsRecallUnderWay(t *testing.T) {
	for _, casting := range []bool{false, true} {
		l := leftMember(t, leftConfig(t), followHome, 0, carriesEscape...)
		l.feed(sessionDie(true), botclient.ConfirmDlg{MessageID: packRaiseID, Name: passerName, RequesterID: passerID})
		l.want(5*time.Second, "dead", botwire.ClientDlgAnswer{MessageID: packRaiseID, Accept: true, RequesterID: passerID})
		l.feed(packOf(0x20000001, 3, followHome)...)
		l.feed(botclient.Revive{ObjectID: selfID}, vitals(70, 100))
		l.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
		if casting {
			l.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: packEscape, HitTime: packEscapeCast})
		}
		l.leaderRecalls(leftLanding)
		if reads, _ := l.escapes(4 * time.Second); reads != 0 {
			t.Fatalf("casting %v: %d more reads", casting, reads)
		}
		if got := l.records(leftMessage); len(got) != 0 {
			t.Fatalf("casting %v: records %v", casting, got)
		}
	}
}

// Features: death, party.
//
// A recall not read yet is dropped once the leader is back in sight, or another
// leads the party.
func TestSpecLeftMemberStaysWithALeaderBack(t *testing.T) {
	const mateID, mateName = int32(0x10000777), "Mate"
	mate := botclient.PartyMember{ObjectID: mateID, Name: mateName, HP: 100, MaxHP: 100, MP: 100, MaxMP: 100, Level: 20}
	back := followLeader()
	back.Pos = followAt(100, 0)
	for _, tt := range []struct {
		name string
		then []botclient.Event
	}{
		{name: "back in sight", then: []botclient.Event{back}},
		{name: "a new leader", then: []botclient.Event{botclient.PartySmallWindowAll{
			LeaderID: mateID,
			Members:  []botclient.PartyMember{mate, leaderRow},
		}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := leftMember(t, leftConfig(t), followHome, 0, carriesEscape...)
			l.slot(botclient.CommandJoin, leaderName+" "+mateName)
			// A cast of its own holds the read back.
			l.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: raiseSkill, HitTime: 6 * time.Second})
			l.leaderRecalls(leftLanding)
			if reads, _ := l.escapes(2 * time.Second); reads != 0 {
				t.Fatalf("%d reads during a cast of its own", reads)
			}
			l.feed(tt.then...)
			if reads, _ := l.escapes(15 * time.Second); reads != 0 {
				t.Fatalf("%d reads", reads)
			}
		})
	}
}

// Features: death, party, trip.
//
// A member that takes its leader's gatekeeper trip reads no scroll, though the
// trip lands in the town the scroll would.
func TestSpecLeftMemberLeavesItsGatekeeperTrip(t *testing.T) {
	cfg := leftConfig(t)
	cfg.Travel = followGate()
	at := botclient.Point{X: 5600}
	l := leftMember(t, cfg, at, 0, append([]botclient.Event{
		itemGained(0x30000009, followAdena, 5000),
		botclient.NPCInfo{ObjectID: followGatekeeper, NPCID: botclient.GatekeeperNPC, Pos: botclient.Point{X: 2000}},
	}, carriesEscape...)...)
	there := followLeader()
	there.Pos = botclient.Point{X: 2000}
	l.feed(there)
	l.feed(botclient.TeleportToLocation{ObjectID: leaderID, Pos: botclient.Point{X: botclient.TravelDest}},
		botclient.DeleteObject{ObjectID: leaderID})
	// A trip that never lands ends in the supply trip's own recall, later and
	// under its own rule.
	if _, leaves := l.escapes(30 * time.Second); leaves != 0 {
		t.Fatalf("%d frames of rule leave on the gatekeeper trip", leaves)
	}
}

package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang/shared/model/zone"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of a member left behind by its leader's recall (#1732,
// docs/party-member-deaths.md), the new brain's: a join member of a bot party
// whose leader teleports to where the member's Scroll of Escape goes reads it at
// once.

func init() {
	registerSpecs(
		TestSpecLeftMemberReadsItsScroll,
		TestSpecLeftMemberStaysPut,
		TestSpecLeftMemberKeepsItsRecallUnderWay,
		TestSpecLeftMemberStaysWithALeaderBack,
		TestSpecLeftMemberLeavesItsGatekeeperTrip,
		TestSpecLeftMemberKeepsItsRaisedWayOut,
		TestSpecLeftMemberReadsItsScrollAfterAFarLanding,
		TestSpecLeftMemberWalksNowhereOnACutCast,
	)
}

// leftTown is the town of followHome's restart region, 9000 east of it, and
// leftOtherTown a second town, outside that zone.
var (
	leftTown      = botclient.Point{X: 10000, Y: 2000}
	leftOtherTown = botclient.Point{X: 10000, Y: 20000}
)

// Where a leader that recalled lands: leftLanding in leftTown's circle,
// leftZoneLanding in its zone past the circle, and the places of the region's
// restart point, one past the circle and one by leftOtherTown's gatekeeper.
var (
	leftLanding     = botclient.Point{X: leftTown.X - 200, Y: leftTown.Y}
	leftZoneLanding = botclient.Point{X: leftTown.X, Y: leftTown.Y + 3800}
	leftNearPlace   = botclient.Point{X: leftTown.X + 100, Y: leftTown.Y}
	leftFarPlace    = botclient.Point{X: leftTown.X - 4000, Y: leftTown.Y}
	leftRunePlace   = botclient.Point{X: leftOtherTown.X, Y: leftOtherTown.Y - 300}
)

// leftZone is leftTown's zone, which reaches past the circle northwards.
func leftZone() datapack.Zone {
	form, err := zone.NewCuboid(int(leftTown.X)-1000, int(leftTown.X)+1000, int(leftTown.Y)-500, int(leftTown.Y)+4000, -1000, 1000)
	if err != nil {
		panic(err)
	}
	z, err := datapack.NewZone(form)
	if err != nil {
		panic(err)
	}
	return z
}

// leftMap is the two towns, the zone of leftTown and the restart point of
// followHome's map region: as Rune Township's, its places lie by two gatekeepers,
// most of them by leftTown's.
func leftMap() *botclient.TravelMap {
	npcs := map[int32]datapack.NPC{packNPC: {ID: packNPC, Type: "Monster", Level: 5, AggroRange: 500}}
	teleports := travel.TeleportTable{}
	var keepers []datapack.Spawn
	for i, at := range []botclient.Point{leftTown, leftOtherTown} {
		keeper := int32(30006 + i)
		npcs[keeper] = datapack.NPC{ID: keeper, Type: "Gatekeeper"}
		teleports[int(keeper)] = []travel.Teleport{{Kind: travel.KindStandard, PriceID: 57, PriceCount: 1000, Location: location.Location{X: 100000}}}
		keepers = append(keepers, datapack.Spawn{NPCID: keeper, Positions: []datapack.Position{{X: at.X, Y: at.Y}}})
	}
	var places []location.Location
	for _, p := range []botclient.Point{leftNearPlace, leftFarPlace, leftRunePlace} {
		places = append(places, location.Location{X: int(p.X), Y: int(p.Y)})
	}
	return botclient.NewTravelMap(&datapack.Datapack{
		NPCs:      npcs,
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "town", Spawns: keepers}}},
		Teleports: teleports,
		Zones:     datapack.Zones{Towns: []datapack.Zone{leftZone()}},
		Restarts: &restart.Table{Points: []restart.Point{{
			Name: "left_town", MapRegions: []location.Point{{X: 20, Y: 18}}, Points: places,
		}}},
	}, botclient.SupplyConfig{})
}

const leftMessage = "bot: leaving after its leader"

func leftConfig(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := followSlot(specConfig(), 200)
	cfg.Travel = leftMap()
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
// A member reads its scroll after a leader that landed anywhere its scroll may
// land it: in the zone of its town past the circle, or at a place of its restart
// region, past the circle or by another town's gatekeeper.
func TestSpecLeftMemberReadsItsScrollAfterAFarLanding(t *testing.T) {
	for _, tt := range []struct {
		name string
		land botclient.Point
	}{
		{name: "in the town zone past the circle", land: leftZoneLanding},
		{name: "a restart place past the circle", land: leftFarPlace},
		{name: "a restart place by another town", land: botclient.Point{X: leftRunePlace.X + 20, Y: leftRunePlace.Y - 20}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := leftMember(t, leftConfig(t), followHome, 0, carriesEscape...)
			l.leaderRecalls(tt.land)
			l.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
		})
	}
}

// Features: death, party.
//
// A member raised beside a pack, not yet overrun, keeps its own way out when its
// leader recalls: with no scroll, or its cast after the leader cut, it walks
// clear once it is overrun, and with the leader back it reads the scroll then.
func TestSpecLeftMemberKeepsItsRaisedWayOut(t *testing.T) {
	// raised is a member raised beside two monsters with its leader near, which
	// are not too many for the two of them.
	raised := func(t *testing.T, carried ...botclient.Event) *logged {
		t.Helper()
		l := leftMember(t, leftConfig(t), followHome, 0, carried...)
		l.feed(sessionDie(true), botclient.ConfirmDlg{MessageID: packRaiseID, Name: passerName, RequesterID: passerID})
		l.want(5*time.Second, "dead", botwire.ClientDlgAnswer{MessageID: packRaiseID, Accept: true, RequesterID: passerID})
		l.feed(packOf(0x20000001, 2, followHome)...)
		l.feed(botclient.Revive{ObjectID: selfID}, vitals(70, 100))
		if _, leaves := l.escapes(time.Second); leaves != 0 {
			t.Fatalf("%d frames of rule leave beside its leader", leaves)
		}
		return l
	}
	cast := botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: packEscape, HitTime: packEscapeCast}
	walks := func(l *logged) {
		l.t.Helper()
		if _, leaves := l.escapes(5 * time.Second); leaves == 0 {
			l.t.Fatal("no walk clear of the pack")
		}
		l.leftBy("walk", 2, 0)
	}
	t.Run("no scroll", func(t *testing.T) {
		l := raised(t)
		l.leaderRecalls(leftLanding)
		walks(l)
		if got := l.records(leftMessage); len(got) != 0 {
			t.Fatalf("records %v", got)
		}
	})
	// The cut cast comes late too: the time gone after the leader is not of the
	// raised bot's window to set out in.
	for _, tt := range []struct {
		name string
		wait time.Duration
	}{{name: "cast cut"}, {name: "cast cut late", wait: 285 * time.Second}} {
		t.Run(tt.name, func(t *testing.T) {
			l := raised(t, carriesEscape...)
			l.played(tt.wait)
			l.leaderRecalls(leftLanding)
			l.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
			l.feed(cast)
			l.played(15 * time.Second)
			l.feed(botclient.MagicSkillCanceled{CasterID: selfID})
			walks(l)
		})
	}
	back := followLeader()
	back.Pos = followAt(100, 0)
	third := monster(0x20000003, packNPC, followAt(100, 80))
	t.Run("leader back", func(t *testing.T) {
		l := raised(t, carriesEscape...)
		// A cast of its own holds the read back.
		l.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: raiseSkill, HitTime: 6 * time.Second})
		l.leaderRecalls(leftLanding)
		l.feed(back, third)
		l.want(15*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
		l.leftBy("scroll", 3, 1)
	})
	t.Run("leader back before the cast starts", func(t *testing.T) {
		l := raised(t, carriesEscape...)
		l.leaderRecalls(leftLanding)
		l.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
		// The scroll asked holds the fight rules, as before the leader came back:
		// a skill or a run sent now would drop it.
		hit := botclient.Attack{AttackerID: 0x20000001, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}
		l.feed(back, botclient.AutoAttackStart{ObjectID: selfID}, vitals(10, 100), hit)
		for range 5 {
			if got := l.played(2 * time.Second); len(got) != 0 {
				t.Fatalf("%d frames before the recall's cast, the first of rule %q", len(got), got[0].Rule)
			}
			l.feed(hit)
		}
	})
}

// Features: death, party.
//
// A member that never was raised walks nowhere after its leader once its cast is
// cut: rule "follow" walks it.
func TestSpecLeftMemberWalksNowhereOnACutCast(t *testing.T) {
	l := leftMember(t, leftConfig(t), followHome, 0, carriesEscape...)
	l.feed(packOf(0x20000001, 3, followHome)...)
	l.leaderRecalls(leftLanding)
	l.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
	l.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: packEscape, HitTime: packEscapeCast},
		botclient.MagicSkillCanceled{CasterID: selfID})
	if _, leaves := l.escapes(30 * time.Second); leaves != 0 {
		t.Fatalf("%d frames of rule leave", leaves)
	}
}

// Features: death, party.
//
// A member reads no scroll after a leader it does not get to by it, or that is
// no leader of its bot party, and none where a raised bot reads none.
func TestSpecLeftMemberStaysPut(t *testing.T) {
	away := botclient.Point{X: 40000, Y: 2000}
	byOther := botclient.Point{X: leftOtherTown.X - 500, Y: leftOtherTown.Y}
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
		{name: "the leader lands in the field", at: followHome, scroll: true, land: away},
		{name: "the leader lands in another town", at: followHome, scroll: true, land: byOther},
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

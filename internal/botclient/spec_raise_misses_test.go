package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// The raises a server walk lost (#1277): the walk of a cast is a straight line
// the server drops where the geodata closes it. The specs are the new brain's.
func init() {
	registerSpecs(
		TestSpecRaiseWalksRoundAWallBetween,
		TestSpecRaiseLetsTheServerWalkAnOpenLine,
		TestSpecRaiseWalksItselfAfterTheServerCutTheWalk,
		TestSpecRaiseGivesUpACorpseNoRouteLeadsTo,
		TestSpecRaiseDoesNotWalkToADeadlyMonster,
		TestSpecRaiseDoesNotWalkWithLittleHP,
	)
}

// castTooFar is SystemMessage 748, DIST_TOO_FAR_CASTING_STOPPED.
const castTooFar = 748

// scene is the fixture spot p of the geodata scenes, moved by dx, dy cells.
func scene(p geotest.Point, dx, dy int) botclient.Point {
	x, y, z := p.World()
	return botclient.Point{X: int32(x + dx*16), Y: int32(y + dy*16), Z: int32(z)}
}

// raiserAt is a level 20 Cleric with Resurrection standing at at, the second
// member of the party its player leader invited it to.
func raiserAt(t *testing.T, cfg botclient.BrainConfig, id int32, at botclient.Point, hp int32) *logged {
	t.Helper()
	l := newLogged(t, cfg)
	self := me(botclient.ClassCleric, 20, 0)
	self.ObjectID, self.Pos, self.HP = id, at, hp
	l.d.Enter(l.now, botclient.Self{ObjectID: id, Name: "bot1"}, self, knows(raiseSkill),
		botclient.CharInfo{ObjectID: leaderID, Name: leaderName, Pos: at})
	l.sent = append(l.sent, l.d.Sent()...)
	l.feed(botclient.AskJoinParty{Requester: leaderName})
	l.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}})
	l.settle()
	return l
}

// dies is the leader, moved to at, dying there.
func dies(at botclient.Point) []botclient.Event {
	return []botclient.Event{
		botclient.CharInfo{ObjectID: leaderID, Name: leaderName, Pos: at},
		botclient.Die{ObjectID: leaderID},
		leaderDown,
	}
}

// walksUpToTheCorpse answers every move of rule "raise" as the server does
// until the raiser selects the corpse, and returns how many moves it sent.
func walksUpToTheCorpse(t *testing.T, l *logged) int {
	t.Helper()
	for moves := 0; moves < 100; {
		rule, p := l.next(time.Minute)
		if rule != "raise" {
			continue
		}
		switch p := p.(type) {
		case botwire.ClientMoveBackwardToLocation:
			moves++
			l.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(p.Origin), Dest: botclient.Point(p.To)})
		case botwire.ClientAction:
			if p.ObjectID != leaderID {
				t.Fatalf("selected %#x, want the corpse", p.ObjectID)
			}
			return moves
		default:
			t.Fatalf("walking to the corpse, rule raise sent %#v", p)
		}
	}
	t.Fatal("still walking after 100 moves")
	return 0
}

// Features: party.
//
// A corpse in sight out of cast range behind a wall is not asked a cast the
// server would walk into the wall: the raiser walks round first, then selects
// the corpse and casts.
func TestSpecRaiseWalksRoundAWallBetween(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raiser's own walk is the new brain's")
	}
	cfg := specConfig()
	cfg.Nav = botclient.FixtureNav(t)
	l := raiserAt(t, cfg, selfID, scene(geotest.UInside, 0, 0), 100)
	l.feed(dies(scene(geotest.UBehind, 0, 0))...)
	if moves := walksUpToTheCorpse(t, l); moves < 2 {
		t.Fatalf("%d moves to the corpse behind the wall, want a walk round it", moves)
	}
	l.feed(botclient.MyTargetSelected{ObjectID: leaderID})
	l.want(5*time.Second, "raise", castOf(raiseSkill))
	if got := l.held(); !slices.Equal(got, []string{"walking", "raising"}) {
		t.Errorf("reasons = %v, want walking, then raising", got)
	}
}

// Features: party.
//
// A corpse out of cast range with an open line to it is raised from where the
// raiser stands: the server walks the cast.
func TestSpecRaiseLetsTheServerWalkAnOpenLine(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raiser's own walk is the new brain's")
	}
	cfg := specConfig()
	cfg.Nav = botclient.FixtureNav(t)
	l := raiserAt(t, cfg, selfID, botclient.Point{}, 100)
	l.feed(dies(botclient.Point{X: 1500})...)
	if moves := walksUpToTheCorpse(t, l); moves != 0 {
		t.Fatalf("%d moves of its own before the cast on an open line", moves)
	}
	l.feed(botclient.MyTargetSelected{ObjectID: leaderID})
	l.want(5*time.Second, "raise", castOf(raiseSkill))
}

// Features: party.
//
// The server cutting the walk of a raise (748) sends the raiser on its own way:
// nothing is asked before the cast timeout, then it walks and casts in reach.
func TestSpecRaiseWalksItselfAfterTheServerCutTheWalk(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raiser's own walk is the new brain's")
	}
	cfg := specConfig()
	cfg.Nav = botclient.FixtureNav(t)
	l := raiserAt(t, cfg, selfID, botclient.Point{}, 100)
	l.feed(dies(botclient.Point{X: 1500})...)
	walksUpToTheCorpse(t, l)
	l.feed(botclient.MyTargetSelected{ObjectID: leaderID})
	l.want(5*time.Second, "raise", castOf(raiseSkill))
	l.feed(botclient.SystemMessage{ID: castTooFar})
	if got := raiseFrames(t, l.played(2500*time.Millisecond)); len(got) != 0 {
		t.Fatalf("within the cast timeout of the cut walk: %#v", got)
	}
	rule, p := l.next(2 * time.Second)
	move, ok := p.(botwire.ClientMoveBackwardToLocation)
	if rule != "raise" || !ok {
		t.Fatalf("after the cut walk: rule %q %#v, want the raiser's own move", rule, p)
	}
	l.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(move.Origin), Dest: botclient.Point(move.To)})
	for range 100 {
		rule, p = l.next(time.Minute)
		if move, ok = p.(botwire.ClientMoveBackwardToLocation); !ok {
			break
		}
		l.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(move.Origin), Dest: botclient.Point(move.To)})
	}
	if cast, ok := p.(botwire.ClientRequestMagicSkillUse); rule != "raise" || !ok || cast.SkillID != raiseSkill {
		t.Fatalf("at the end of the walk: rule %q %#v, want Resurrection", rule, p)
	}
	if got := l.held(); !slices.Equal(got, []string{"raising", "walk_cut", "walking", "raising"}) {
		t.Errorf("reasons = %v, want raising, walk_cut, walking, raising", got)
	}
}

// Features: party.
//
// A corpse no route leads to is left alone and its claim given up: another
// raiser of the process raises it at once.
func TestSpecRaiseGivesUpACorpseNoRouteLeadsTo(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raiser's own walk is the new brain's")
	}
	cfg := specConfig()
	cfg.Nav, cfg.Raises = botclient.FixtureNav(t), botclient.NewRaiseClaims()
	corpse := scene(geotest.PocketInside, 0, 0)
	out := raiserAt(t, cfg, selfID, scene(geotest.PocketOutside, -10, 0), 100)
	out.feed(dies(corpse)...)
	if got := raiseFrames(t, out.played(20*time.Second)); len(got) != 0 {
		t.Fatalf("toward a corpse no route leads to: %#v", got)
	}
	if got := out.held(); !slices.Equal(got, []string{"no_route"}) {
		t.Errorf("reasons = %v, want no_route", got)
	}
	in := raiserAt(t, cfg, selfID+0x100, scene(geotest.PocketInside, -4, 0), 100)
	in.feed(dies(corpse)...)
	rule, p := in.next(5 * time.Second)
	if sel, ok := p.(botwire.ClientAction); rule != "raise" || !ok || sel.ObjectID != leaderID {
		t.Fatalf("the raiser beside the corpse: rule %q %#v, want it selected", rule, p)
	}
}

// Features: party.
//
// A raiser raises no corpse with an aggressive monster it could not take on it,
// neither behind a wall nor on an open line nor in reach, and gives up a claim
// it holds on it; a weak one does not stop it.
func TestSpecRaiseDoesNotWalkToADeadlyMonster(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raiser's own walk is the new brain's")
	}
	const npc = 90001
	behind := func(dx int) botclient.Point { return scene(geotest.UBehind, dx, 0) }
	for _, tc := range []struct {
		name                  string
		level                 int
		from, corpse, monster botclient.Point
		raises                bool
	}{
		{name: "deadly behind a wall", level: 60, from: scene(geotest.UInside, 0, 0), corpse: behind(0), monster: behind(6)},
		{name: "weak behind a wall", level: 5, from: scene(geotest.UInside, 0, 0), corpse: behind(0), monster: behind(6), raises: true},
		{name: "deadly on an open line", level: 60, corpse: botclient.Point{X: 1500}, monster: botclient.Point{X: 1550}},
		{name: "deadly in reach", level: 60, corpse: botclient.Point{X: 100}, monster: botclient.Point{X: 150}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The subtest's name decides the brain: run under the spec's.
			cfg := specConfig()
			cfg.Nav, cfg.Raises = botclient.FixtureNav(t), botclient.NewRaiseClaims()
			cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
				NPCs:      map[int32]datapack.NPC{npc: {ID: npc, Type: "Monster", Level: tc.level, AggroRange: 500}},
				Spawnlist: &datapack.Spawnlist{},
			}, botclient.DefaultSupplyConfig())
			l := raiserAt(t, cfg, selfID, tc.from, 100)
			// As its walk to the corpse out of sight leaves it.
			cfg.Raises.Claim(leaderID, selfID, l.now)
			l.feed(append(dies(tc.corpse), monster(0x20000001, npc, tc.monster))...)
			got := raiseFrames(t, l.played(3*time.Second))
			if raised := len(got) > 0; raised != tc.raises {
				t.Fatalf("frames %#v, want a raise: %v", got, tc.raises)
			}
			if tc.raises {
				return
			}
			if !slices.Equal(l.held(), []string{"danger"}) {
				t.Errorf("reasons = %v, want danger", l.held())
			}
			if !cfg.Raises.Claim(leaderID, selfID+0x100, l.now) {
				t.Error("the claim is kept beside a deadly monster")
			}
		})
	}
}

// Features: party.
//
// The raiser's own walk to a corpse in sight waits for its HP, as the walk to
// a corpse out of sight does.
func TestSpecRaiseDoesNotWalkWithLittleHP(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raiser's own walk is the new brain's")
	}
	cfg := specConfig()
	cfg.Nav = botclient.FixtureNav(t)
	l := raiserAt(t, cfg, selfID, scene(geotest.UInside, 0, 0), 30)
	l.feed(dies(scene(geotest.UBehind, 0, 0))...)
	if got := raiseFrames(t, l.played(3*time.Second)); len(got) != 0 {
		t.Fatalf("with little HP: %#v", got)
	}
	if got := l.held(); !slices.Equal(got, []string{"unsafe"}) {
		t.Errorf("reasons = %v, want unsafe", got)
	}
}

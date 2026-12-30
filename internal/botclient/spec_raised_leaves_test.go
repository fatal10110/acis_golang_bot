package botclient_test

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The specs of #1701, the new brain's: a bot raised where it fell gets clear of
// monsters too many for it, and a raiser waits them out a moment.

func init() {
	registerSpecs(
		TestSpecRaisedBotReadsItsScrollBesideAPack,
		TestSpecRaisedBotStandsUpToReadItsScroll,
		TestSpecRaisedBotCountsItsAttackers,
		TestSpecRaisedRaiserSendsNoCastIntoItsRecall,
		TestSpecRaisedRaiserRaisesFirst,
		TestSpecStrangerPackHoldsTheRaiser,
		TestSpecRaisedMemberDoesNotStandByAPack,
		TestSpecRaiserWaitsForEachDeath,
		TestSpecRaisedBotStaysUntilAPackComes,
		TestSpecRaisedBotStandsWithItsParty,
		TestSpecRaisedBotWalksWithoutAScroll,
		TestSpecRaisedBotLeavesNothingBehind,
		TestSpecRaiserWaitsOutAPack,
		TestSpecRaiserYieldsAPackThatMoves,
		TestSpecStrangerPackIsWaitedOut,
		TestSpecRaisedRaiserDoesNotStandByAPack,
	)
}

const (
	packNPC = 90010
	// packScroll is the Scroll of Escape the bot carries, its template 736, and
	// packEscape its skill, a 20 s cast.
	packScroll       = int32(0x30000736)
	packEscapeItem   = int32(736)
	packEscape       = int32(2013)
	packRaiseID      = int32(1510)
	packEscapeCast   = 20 * time.Second
	packTownDistance = int32(3500)
)

var packTown = botclient.Point{X: packTownDistance}

// packConfig is specConfig with a travel map of one aggressive monster far
// under the bot's level, which no level bound calls deadly, and one town.
func packConfig() botclient.BrainConfig { return packConfigTowns(packTown) }

// packConfigTowns is packConfig with a town at each of towns.
func packConfigTowns(towns ...botclient.Point) botclient.BrainConfig {
	cfg := specConfig()
	// One gatekeeper a town: the travel map reads one spawn of each.
	npcs := map[int32]datapack.NPC{packNPC: {ID: packNPC, Type: "Monster", Level: 5, AggroRange: 500}}
	teleports := travel.TeleportTable{}
	var keepers []datapack.Spawn
	for i, at := range towns {
		keeper := int32(30006 + i)
		npcs[keeper] = datapack.NPC{ID: keeper, Type: "Gatekeeper"}
		teleports[int(keeper)] = []travel.Teleport{{Kind: travel.KindStandard, PriceID: 57, PriceCount: 1000, Location: location.Location{X: 100000}}}
		keepers = append(keepers, datapack.Spawn{NPCID: keeper, Positions: []datapack.Position{{X: at.X, Y: at.Y}}})
	}
	cfg.Travel = botclient.NewTravelMap(&datapack.Datapack{
		NPCs:      npcs,
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "town", Spawns: keepers}}},
		Teleports: teleports,
	}, botclient.SupplyConfig{})
	return cfg
}

// packOf are n of the monster about at, the first of object id first.
func packOf(first int32, n int, at botclient.Point) []botclient.Event {
	var out []botclient.Event
	for i := range n {
		out = append(out, monster(first+int32(i), packNPC, botclient.Point{X: at.X + 100, Y: at.Y + int32(i)*40}))
	}
	return out
}

// fallenBot is a level 20 bot in no party, the events of carried its own, that
// dies, accepts a stranger's raise with the events of seen then in sight, and
// rises.
func fallenBot(t *testing.T, cfg botclient.BrainConfig, carried []botclient.Event, seen ...botclient.Event) *logged {
	t.Helper()
	l := soloBot(t, cfg, carried...)
	l.feed(sessionDie(true), botclient.ConfirmDlg{MessageID: packRaiseID, Name: passerName, RequesterID: passerID})
	l.want(5*time.Second, "dead", botwire.ClientDlgAnswer{MessageID: packRaiseID, Accept: true, RequesterID: passerID})
	l.feed(seen...)
	l.feed(botclient.Revive{ObjectID: selfID}, vitals(70, 100))
	return l
}

var carriesEscape = []botclient.Event{itemGained(packScroll, packEscapeItem, 2)}

// escapes counts the Scrolls of Escape read and the frames of rule "leave" in
// the next d.
func (l *logged) escapes(d time.Duration) (reads, leaves int) {
	l.t.Helper()
	for _, s := range l.played(d) {
		p, err := botwire.DecodeClientPacket(s.Frame)
		if err != nil {
			l.t.Fatalf("decode: %v", err)
		}
		if reflect.DeepEqual(p, botwire.ClientPacket(botwire.ClientUseItem{ObjectID: packScroll})) {
			reads++
		}
		if s.Rule == "leave" {
			leaves++
		}
	}
	return reads, leaves
}

// leftBy is the means of the one "bot: leaving after the raise" record.
func (l *logged) leftBy(means string, monsters, members float64) {
	l.t.Helper()
	r := l.record("bot: leaving after the raise")
	if r["means"] != means || r["monsters"] != monsters || r["members_near"] != members {
		l.t.Fatalf("leaving record = %v, want means %q, %v monsters, %v members", r, means, monsters, members)
	}
}

// Features: death.
//
// A raised bot beside two monsters reads the Scroll of Escape it carries, holds
// the fight rules while it casts, and plays on where it lands.
func TestSpecRaisedBotReadsItsScrollBesideAPack(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	cfg := packConfig()
	cfg.Nav = botclient.FixtureNav(t)
	// With critical HP the bot would run from its attackers.
	cfg.Persona.FleeOutrun = false
	l := fallenBot(t, cfg, carriesEscape, packOf(0x20000001, 2, botclient.Point{})...)
	l.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
	l.leftBy("scroll", 2, 0)
	hit := botclient.Attack{AttackerID: 0x20000001, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}
	other := hit
	other.AttackerID = 0x20000002
	l.feed(botclient.AutoAttackStart{ObjectID: selfID}, vitals(10, 100), hit, other)
	// A critical HP first, which would run the bot, then a whole one, which
	// would turn it on its attacker.
	for _, hp := range []int32{10, 100} {
		l.feed(vitals(hp, 100), hit)
		if got := l.played(2 * time.Second); len(got) != 0 {
			t.Fatalf("%d frames at HP %d before the recall's cast started, the first of rule %q", len(got), hp, got[0].Rule)
		}
	}
	l.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: packEscape, HitTime: packEscapeCast},
		hit)
	if got := l.played(packEscapeCast - time.Second); len(got) != 0 {
		t.Fatalf("%d frames during the recall, the first of rule %q", len(got), got[0].Rule)
	}
	l.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: packTown.X - 500}},
		botclient.AutoAttackStop{ObjectID: selfID}, vitals(100, 100))
	if reads, leaves := l.escapes(time.Minute); reads != 0 || leaves != 0 {
		t.Fatalf("%d reads, %d frames of leave after the landing", reads, leaves)
	}
}

// Features: death.
//
// The scroll waits for the bot: it stands up first, and a cast of its own is
// waited out.
func TestSpecRaisedBotStandsUpToReadItsScroll(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	l := fallenBot(t, packConfig(), carriesEscape, botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
	l.feed(packOf(0x20000001, 2, botclient.Point{})...)
	l.want(5*time.Second, "leave", botwire.ClientRequestActionUse{ID: botwire.ActionSitStand})
	l.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitStanding})
	stood := l.now
	l.want(10*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
	if d := l.now.Sub(stood); d < 3*time.Second {
		t.Fatalf("read %s after standing up", d)
	}

	casting := fallenBot(t, packConfig(), carriesEscape)
	casting.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: raiseSkill, HitTime: 6 * time.Second})
	casting.feed(packOf(0x20000001, 2, botclient.Point{})...)
	if reads, _ := casting.escapes(5 * time.Second); reads != 0 {
		t.Fatalf("%d reads during a cast of its own", reads)
	}
	if reads, _ := casting.escapes(10 * time.Second); reads == 0 {
		t.Fatal("no read after the cast")
	}
}

// Features: death.
//
// Monsters that hit the bot count, aggressive or not; and a raise followed by
// another death leaves the village restart alone.
func TestSpecRaisedBotCountsItsAttackers(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	const quiet = 90011
	hit := func(id int32) botclient.Attack {
		return botclient.Attack{AttackerID: id, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}
	}
	l := fallenBot(t, packConfig(), carriesEscape)
	l.feed(monster(0x20000001, quiet, botclient.Point{X: 100}), monster(0x20000002, quiet, botclient.Point{X: 120}), hit(0x20000001), hit(0x20000002))
	if reads, _ := l.escapes(5 * time.Second); reads == 0 {
		t.Fatal("no read with two monsters hitting")
	}

	again := fallenBot(t, packConfig(), carriesEscape)
	again.framesFor(5 * time.Second)
	again.feed(sessionDie(true))
	again.want(2*time.Minute, "dead", sessionRestart)
	again.feed(botclient.Revive{ObjectID: selfID}, vitals(70, 100))
	again.feed(packOf(0x20000001, 3, botclient.Point{})...)
	if reads, leaves := again.escapes(time.Minute); reads != 0 || leaves != 0 {
		t.Fatalf("%d reads, %d frames of leave after a restart", reads, leaves)
	}
}

// Features: death, party.
//
// A raised bot that can raise a corpse with no pack about it does so before it
// leaves.
func TestSpecRaisedRaiserRaisesFirst(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	l := raiser(t, packConfig(), carriesEscape...)
	l.feed(sessionDie(true), botclient.ConfirmDlg{MessageID: packRaiseID, Name: passerName, RequesterID: passerID})
	l.want(5*time.Second, "dead", botwire.ClientDlgAnswer{MessageID: packRaiseID, Accept: true, RequesterID: passerID})
	// The pack covers the raiser and not the corpse, 600 from it.
	l.feed(packOf(0x20000001, 2, botclient.Point{X: -500})...)
	l.feed(passer(nearBy, true))
	l.feed(botclient.Revive{ObjectID: selfID}, vitals(70, 100))
	l.selectsAndCasts()
	l.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: passerID, SkillID: raiseSkill, HitTime: 6 * time.Second},
		botclient.Revive{ObjectID: passerID})
	l.want(20*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
}

// Features: death, party.
//
// A raised raiser's recall holds its own raise: no cast goes into it.
func TestSpecRaisedRaiserSendsNoCastIntoItsRecall(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	l := raiser(t, packConfig(), carriesEscape...)
	l.feed(sessionDie(true), botclient.ConfirmDlg{MessageID: packRaiseID, Name: passerName, RequesterID: passerID})
	l.want(5*time.Second, "dead", botwire.ClientDlgAnswer{MessageID: packRaiseID, Accept: true, RequesterID: passerID})
	l.feed(botclient.Revive{ObjectID: selfID}, vitals(70, 100))
	l.feed(packOf(0x20000001, 2, botclient.Point{})...)
	l.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
	l.feed(botclient.DeleteObject{ObjectID: 0x20000001}, botclient.DeleteObject{ObjectID: 0x20000002},
		passer(nearBy, true))
	if got := l.played(2 * time.Second); len(got) != 0 {
		t.Fatalf("%d frames into the recall, the first of rule %q", len(got), got[0].Rule)
	}
}

// Features: death.
//
// Raised with one monster about, the bot plays on; a second one coming, it
// leaves. The window of a raise closes: a pack after it is fought as any.
func TestSpecRaisedBotStaysUntilAPackComes(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	l := fallenBot(t, packConfig(), carriesEscape, packOf(0x20000001, 1, botclient.Point{})...)
	if reads, leaves := l.escapes(time.Minute); reads != 0 || leaves != 0 {
		t.Fatalf("%d reads, %d frames of leave beside one monster", reads, leaves)
	}
	l.feed(packOf(0x20000002, 1, botclient.Point{})...)
	if reads, _ := l.escapes(10 * time.Second); reads == 0 {
		t.Fatal("no Scroll of Escape once two monsters stand about")
	}

	late := fallenBot(t, packConfig(), carriesEscape)
	late.framesFor(5 * time.Minute)
	late.feed(packOf(0x20000001, 3, botclient.Point{})...)
	if reads, leaves := late.escapes(time.Minute); reads != 0 || leaves != 0 {
		t.Fatalf("%d reads, %d frames of leave past the window", reads, leaves)
	}
}

// Features: death, party.
//
// Each living member of its party near takes one monster: a member beside it
// holds two, not three, and a dead member holds none.
func TestSpecRaisedBotStandsWithItsParty(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	down := leaderRow
	down.HP = 0
	for _, tt := range []struct {
		name     string
		row      botclient.PartyMember
		monsters int
		leaves   bool
	}{
		{"two beside a member", leaderRow, 2, false},
		{"three beside a member", leaderRow, 3, true},
		{"two beside a dead member", down, 2, true},
		{"two beside a member far off", leaderRow, 2, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := newLogged(t, packConfig())
			at := leader
			if tt.name == "two beside a member far off" {
				at.Pos = botclient.Point{X: 1000}
			}
			l.enter(append([]botclient.Event{me(0, 20, 0), at}, carriesEscape...)...)
			l.feed(botclient.AskJoinParty{Requester: leaderName})
			l.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
			l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{tt.row}})
			l.settle()
			l.feed(sessionDie(true), botclient.ConfirmDlg{MessageID: packRaiseID, Name: leaderName, RequesterID: leaderID})
			l.want(5*time.Second, "dead", botwire.ClientDlgAnswer{MessageID: packRaiseID, Accept: true, RequesterID: leaderID})
			l.feed(packOf(0x20000001, tt.monsters, botclient.Point{})...)
			l.feed(botclient.Revive{ObjectID: selfID}, vitals(70, 100))
			if reads, _ := l.escapes(10 * time.Second); (reads > 0) != tt.leaves {
				t.Fatalf("%d reads, want leaving %v", reads, tt.leaves)
			}
		})
	}
}

// Features: death.
//
// With no Scroll of Escape, or one that took it nowhere, the raised bot walks to
// the nearest town, and goes on once set out though the monsters fall behind.
func TestSpecRaisedBotWalksWithoutAScroll(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	walks := func(l *logged) {
		t.Helper()
		rule, p := l.next(time.Minute)
		m, ok := p.(botwire.ClientMoveBackwardToLocation)
		if rule != "leave" || !ok || m.To.X <= 0 {
			t.Fatalf("rule %q %#v, want a move of leave toward the town", rule, p)
		}
		l.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(m.Origin), Dest: botclient.Point(m.To)})
	}

	cfg := packConfig()
	cfg.Nav = botclient.FixtureNav(t)
	l := fallenBot(t, cfg, nil, packOf(0x20000001, 2, botclient.Point{})...)
	walks(l)
	l.leftBy("walk", 2, 0)
	l.feed(botclient.DeleteObject{ObjectID: 0x20000001}, botclient.DeleteObject{ObjectID: 0x20000002})
	walks(l)

	refused := fallenBot(t, cfg, carriesEscape, packOf(0x20000001, 2, botclient.Point{})...)
	refused.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
	asked := refused.now
	walks(refused)
	if d := refused.now.Sub(asked); d < botclient.SessionRestartRetry {
		t.Fatalf("walked %s after the scroll, before its retry ran out", d)
	}
}

// Features: death.
//
// Only a raise the bot accepted sets it moving: one restarted to the village,
// one with karma and one in a combat zone read no scroll.
func TestSpecRaisedBotLeavesNothingBehind(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	for _, tt := range []struct {
		name  string
		offer bool
		seen  []botclient.Event
	}{
		{name: "restarted"},
		{name: "karma", offer: true, seen: []botclient.Event{botclient.UserInfo{ObjectID: selfID, Name: "bot1", Level: 20, HP: 100, MaxHP: 100, Karma: 100, RunSpeed: 100, Running: true}}},
		{name: "a combat zone", offer: true, seen: []botclient.Event{botclient.SystemMessage{ID: botclient.MsgEnteredCombatZone}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := soloBot(t, packConfig(), carriesEscape...)
			l.feed(tt.seen...)
			if tt.offer {
				l.feed(sessionDie(true), botclient.ConfirmDlg{MessageID: packRaiseID, Name: passerName, RequesterID: passerID})
				l.want(5*time.Second, "dead", botwire.ClientDlgAnswer{MessageID: packRaiseID, Accept: true, RequesterID: passerID})
			} else {
				l.feed(sessionDie(true))
				l.want(5*time.Second, "dead", sessionRestart)
			}
			l.feed(packOf(0x20000001, 3, botclient.Point{})...)
			l.feed(botclient.Revive{ObjectID: selfID}, vitals(70, 100))
			if reads, leaves := l.escapes(time.Minute); reads != 0 || leaves != 0 {
				t.Fatalf("%d reads, %d frames of leave", reads, leaves)
			}
		})
	}
}

// packRaiser is a Cleric of a party whose leader lies dead in reach with n
// monsters about the corpse.
func packRaiser(t *testing.T, n int) *logged {
	t.Helper()
	l := newLogged(t, packConfig())
	l.enter(me(botclient.ClassCleric, 20, 0), knows(raiseSkill), leader)
	l.feed(botclient.AskJoinParty{Requester: leaderName})
	l.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}})
	l.settle()
	l.feed(packOf(0x20000001, n, leader.Pos)...)
	l.feed(botclient.Die{ObjectID: leaderID}, leaderDown)
	return l
}

// selectsAt is how long after its start the raiser's first frame of rule "raise"
// comes, within d.
func (l *logged) selectsAt(d time.Duration) time.Duration {
	l.t.Helper()
	from := l.now
	for {
		if rule, _ := l.next(d); rule == "raise" {
			return l.now.Sub(from)
		}
	}
}

// Features: party.
//
// A raiser waits before it raises a member into a pack, 20 s at most, and sends
// nothing of another rule meanwhile; two monsters beside a member's corpse,
// which the raiser helps hold, are waited for by none.
func TestSpecRaiserWaitsOutAPack(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raiser's wait is the new brain's")
	}
	l := packRaiser(t, 3)
	from := l.now
	if got := l.played(19 * time.Second); len(got) != 0 {
		t.Fatalf("%d frames inside the wait, the first of rule %q", len(got), got[0].Rule)
	}
	if got := l.held(); !slices.Equal(got, []string{"pack"}) {
		t.Fatalf("raise held reasons = %v", got)
	}
	l.selectsAt(10 * time.Second)
	if d := l.now.Sub(from); d < 20*time.Second {
		t.Fatalf("raise %s after the death, want 20 s or more", d)
	}

	two := packRaiser(t, 2)
	if d := two.selectsAt(3 * time.Second); d > time.Second {
		t.Fatalf("raise held %s beside two monsters", d)
	}
}

// Features: party.
//
// A member raised and dead again beside a pack is waited out again.
func TestSpecRaiserWaitsForEachDeath(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raiser's wait is the new brain's")
	}
	l := packRaiser(t, 3)
	l.selectsAt(30 * time.Second)
	up := leaderDown
	up.Member = leaderRow
	l.feed(botclient.Revive{ObjectID: leaderID}, up)
	l.framesFor(30 * time.Second)
	l.feed(botclient.Die{ObjectID: leaderID}, leaderDown)
	if got := raiseFrames(t, l.played(19*time.Second)); len(got) != 0 {
		t.Fatalf("%d frames of raise inside the second wait", len(got))
	}
}

// Features: party.
//
// The pack gone, the raise follows at once.
func TestSpecRaiserYieldsAPackThatMoves(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raiser's wait is the new brain's")
	}
	l := packRaiser(t, 3)
	l.framesFor(5 * time.Second)
	l.feed(botclient.DeleteObject{ObjectID: 0x20000001})
	if d := l.selectsAt(3 * time.Second); d > time.Second {
		t.Fatalf("raise %s after the pack moved on", d)
	}
}

// Features: party.
//
// A stranger's corpse beside a pack is waited for 10 s, inside the minute it
// waits for a raise.
func TestSpecStrangerPackIsWaitedOut(t *testing.T) {
	l := raiser(t, packConfig())
	l.feed(packOf(0x20000001, 2, nearBy)...)
	l.feed(passer(nearBy, true))
	from := l.now
	if casts, _ := l.raiseSent(9 * time.Second); casts != 0 || len(l.framesFor(0)) != 0 {
		t.Fatalf("%d casts inside the wait", casts)
	}
	if got := l.heldStrangers(); !slices.Equal(got, []string{"pack"}) {
		t.Fatalf("raise held reasons = %v", got)
	}
	l.selectsAt(10 * time.Second)
	if d := l.now.Sub(from); d < 10*time.Second {
		t.Fatalf("raise %s after the death, want 10 s or more", d)
	}
}

// Features: party.
//
// A raiser holds its place while it waits a stranger's pack out: nothing walks
// it after its leader meanwhile.
func TestSpecStrangerPackHoldsTheRaiser(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raiser's wait is the new brain's")
	}
	cfg := packConfig()
	cfg.Nav = botclient.FixtureNav(t)
	l := raiserAt(t, cfg, selfID, botclient.Point{}, 100)
	l.feed(botclient.CharInfo{ObjectID: leaderID, Name: leaderName, Pos: botclient.Point{X: 1200}, RunSpeed: 100, Running: true})
	l.feed(packOf(0x20000001, 2, nearBy)...)
	l.feed(passer(nearBy, true))
	if got := l.played(9 * time.Second); len(got) != 0 {
		t.Fatalf("%d frames inside the wait, the first of rule %q", len(got), got[0].Rule)
	}
}

// Features: death, party.
//
// Nor does a raised raiser stand out a dead member's pack that covers it too.
func TestSpecRaisedMemberDoesNotStandByAPack(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	l := newLogged(t, packConfig())
	l.enter(append([]botclient.Event{me(botclient.ClassCleric, 20, 0), knows(raiseSkill), leader}, carriesEscape...)...)
	l.feed(botclient.AskJoinParty{Requester: leaderName})
	l.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}})
	l.settle()
	l.feed(sessionDie(true), botclient.ConfirmDlg{MessageID: packRaiseID, Name: leaderName, RequesterID: leaderID})
	l.want(5*time.Second, "dead", botwire.ClientDlgAnswer{MessageID: packRaiseID, Accept: true, RequesterID: leaderID})
	l.feed(packOf(0x20000001, 3, botclient.Point{})...)
	l.feed(botclient.Die{ObjectID: leaderID}, leaderDown)
	l.feed(botclient.Revive{ObjectID: selfID}, vitals(70, 100))
	l.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
}

// Features: death, party.
//
// A raised raiser with monsters too many about it does not stand out a corpse's
// pack: it leaves.
func TestSpecRaisedRaiserDoesNotStandByAPack(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	l := raiser(t, packConfig(), carriesEscape...)
	l.feed(sessionDie(true), botclient.ConfirmDlg{MessageID: packRaiseID, Name: passerName, RequesterID: passerID})
	l.want(5*time.Second, "dead", botwire.ClientDlgAnswer{MessageID: packRaiseID, Accept: true, RequesterID: passerID})
	l.feed(packOf(0x20000001, 2, botclient.Point{})...)
	l.feed(passer(nearBy, true))
	l.feed(botclient.Revive{ObjectID: selfID}, vitals(70, 100))
	l.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
}

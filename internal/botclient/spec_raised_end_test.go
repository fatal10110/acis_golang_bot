package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of #1701 for how a raised bot's way out ends: at the town, with no
// way there, at a landing, at a cut cast, and what holds or takes the turn
// meanwhile.

func init() {
	registerSpecs(
		TestSpecRaisedWalkEndsInTown,
		TestSpecRaisedWalkWithNoWayEnds,
		TestSpecRaisedBotIsClearOnceItLands,
		TestSpecRaisedBotIsClearFarOff,
		TestSpecRaisedHunterHoldsItsRecall,
		TestSpecRaisedRecallHoldsTheHeal,
		TestSpecRaisedRecallEndsWithItsCutCast,
		TestSpecRaisedBotDoesNotRunFromWhatItCannotOutrun,
	)
}

const packHeal = int32(1011)

// packHits are the two monsters of a pack hitting the bot.
func packHits() []botclient.Event {
	hit := func(id int32) botclient.Attack {
		return botclient.Attack{AttackerID: id, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}}
	}
	return []botclient.Event{botclient.AutoAttackStart{ObjectID: selfID}, hit(0x20000001), hit(0x20000002)}
}

// walksOut answers one move of rule "leave" with the bot at its end, and
// returns it.
func (l *logged) walksOut() botclient.Point {
	l.t.Helper()
	rule, p := l.next(time.Minute)
	m, ok := p.(botwire.ClientMoveBackwardToLocation)
	if rule != "leave" || !ok {
		l.t.Fatalf("rule %q %#v, want a move of leave", rule, p)
	}
	to := botclient.Point(m.To)
	l.feed(placed(to))
	return to
}

// staysPut fails the spec when rule "leave" writes a frame in the next minute.
func (l *logged) staysPut() {
	l.t.Helper()
	if reads, leaves := l.escapes(time.Minute); reads != 0 || leaves != 0 {
		l.t.Fatalf("%d reads, %d frames of leave", reads, leaves)
	}
}

// Features: death.
//
// A walk out ends in the town, though it lies within the clear distance of the
// raise: the bot is free to go where it will after.
func TestSpecRaisedWalkEndsInTown(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	town := botclient.Point{X: 1500}
	cfg := packConfigTowns(town)
	cfg.Nav = botclient.FixtureNav(t)
	l := fallenBot(t, cfg, nil, packOf(0x20000001, 2, botclient.Point{})...)
	for l.walksOut().X < town.X-100 {
	}
	l.feed(botclient.DeleteObject{ObjectID: 0x20000001}, botclient.DeleteObject{ObjectID: 0x20000002}, placed(town))
	l.staysPut()
	l.feed(placed(botclient.Point{X: 800}))
	l.staysPut()
}

// Features: death.
//
// With no way to the nearest town the walk out ends at once: another town coming
// nearest does not take it up again.
func TestSpecRaisedWalkWithNoWayEnds(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	// West of the origin lies no navigation.
	cfg := packConfigTowns(botclient.Point{X: -300}, packTown)
	cfg.Nav = botclient.FixtureNav(t)
	l := fallenBot(t, cfg, nil, packOf(0x20000001, 2, botclient.Point{})...)
	l.staysPut()
	l.leftBy("walk", 2, 0)
	l.feed(placed(botclient.Point{X: 1900}))
	l.staysPut()
}

// Features: death.
//
// The recall's landing clears the bot, however near to where it rose it lands.
func TestSpecRaisedBotIsClearOnceItLands(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	cfg := packConfig()
	cfg.Nav = botclient.FixtureNav(t)
	l := fallenBot(t, cfg, carriesEscape, packOf(0x20000001, 2, botclient.Point{})...)
	l.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
	l.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: packEscape, HitTime: packEscapeCast})
	l.played(packEscapeCast)
	l.feed(botclient.DeleteObject{ObjectID: 0x20000001}, botclient.DeleteObject{ObjectID: 0x20000002},
		botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 1400}})
	l.staysPut()
}

// Features: death.
//
// A walk out ends far enough from where the bot rose, short of the town.
func TestSpecRaisedBotIsClearFarOff(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	cfg := packConfig()
	cfg.Nav = botclient.FixtureNav(t)
	l := fallenBot(t, cfg, nil, packOf(0x20000001, 2, botclient.Point{})...)
	if rule, p := l.next(time.Minute); rule != "leave" {
		t.Fatalf("rule %q %#v, want a move of leave", rule, p)
	}
	l.feed(placed(botclient.Point{X: 2100}))
	l.sent = nil
	l.staysPut()
	l.feed(placed(botclient.Point{X: 800}))
	l.staysPut()
}

// Features: death.
//
// The core hunter, which has no supply trip and so no escaping hold of its own,
// stands out its recall all the same.
func TestSpecRaisedHunterHoldsItsRecall(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	cfg := packConfig()
	cfg.Nav = botclient.FixtureNav(t)
	cfg.Persona = botclient.HunterPersona()
	l := fallenBot(t, cfg, carriesEscape, packOf(0x20000001, 2, botclient.Point{})...)
	l.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
	l.feed(packHits()...)
	if got := l.played(5 * time.Second); len(got) != 0 {
		t.Fatalf("%d frames into the recall, the first of rule %q", len(got), got[0].Rule)
	}
}

// Features: death, combat.
//
// A healer's recall holds its heal, which would drop a scroll still waiting out
// a swing: nothing goes out from the read to the cast's end.
func TestSpecRaisedRecallHoldsTheHeal(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	carried := append([]botclient.Event{me(botclient.ClassCleric, 20, 0), knows(packHeal)}, carriesEscape...)
	l := fallenBot(t, packConfig(), carried, packOf(0x20000001, 2, botclient.Point{})...)
	l.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
	l.feed(append(packHits(), vitals(50, 100))...)
	if got := l.played(2 * time.Second); len(got) != 0 {
		t.Fatalf("%d frames before the cast, the first of rule %q", len(got), got[0].Rule)
	}
	l.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: packEscape, HitTime: packEscapeCast})
	l.feed(packHits()...)
	if got := l.played(5 * time.Second); len(got) != 0 {
		t.Fatalf("%d frames into the recall, the first of rule %q", len(got), got[0].Rule)
	}
}

// Features: death.
//
// A recall whose cast was cut is over: the bot walks at once. Another's canceled
// cast cuts nothing.
func TestSpecRaisedRecallEndsWithItsCutCast(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	cfg := packConfig()
	cfg.Nav = botclient.FixtureNav(t)
	l := fallenBot(t, cfg, carriesEscape, packOf(0x20000001, 2, botclient.Point{})...)
	l.want(5*time.Second, "leave", botwire.ClientUseItem{ObjectID: packScroll})
	l.feed(botclient.MagicSkillCanceled{CasterID: 0x20000001})
	if got := l.played(2 * time.Second); len(got) != 0 {
		t.Fatalf("%d frames into the recall, the first of rule %q", len(got), got[0].Rule)
	}
	l.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: packEscape, HitTime: packEscapeCast})
	l.feed(botclient.MagicSkillCanceled{CasterID: selfID})
	cut := l.now
	l.walksOut()
	if d := l.now.Sub(cut); d > 5*time.Second {
		t.Fatalf("walked %s after the cut", d)
	}
}

// Features: death, combat.
//
// Where no run can end the fight the bot does not turn its back on it: it sets
// out on foot, and goes on, only while its attackers are slower than it.
func TestSpecRaisedBotDoesNotRunFromWhatItCannotOutrun(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the raised bot's escape is the new brain's")
	}
	cfg := packConfig()
	cfg.Nav = botclient.FixtureNav(t)
	quiet := func(l *logged, d time.Duration) {
		t.Helper()
		for range 3 {
			l.feed(packHits()...)
			if _, leaves := l.escapes(d); leaves != 0 {
				t.Fatalf("%d frames of leave among attackers it cannot outrun", leaves)
			}
		}
	}

	// The monsters run at 120, the bot at 100.
	fast := fallenBot(t, cfg, nil)
	fast.feed(append(packOf(0x20000001, 2, botclient.Point{}), packHits()...)...)
	quiet(fast, 2*time.Second)

	// Set out before they hit, it gives the turn back once they do.
	caught := fallenBot(t, cfg, nil, packOf(0x20000001, 2, botclient.Point{})...)
	caught.walksOut()
	caught.feed(packHits()...)
	caught.sent = nil
	quiet(caught, 2*time.Second)

	var slow []botclient.Event
	for _, ev := range packOf(0x20000001, 2, botclient.Point{}) {
		m := ev.(botclient.NPCInfo)
		m.RunSpeed = 50
		slow = append(slow, m)
	}
	outrun := fallenBot(t, cfg, nil, slow...)
	outrun.feed(packHits()...)
	outrun.walksOut()
}

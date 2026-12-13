package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the hunter's combat: fighting back, running and drinking.

// The second wolf, behind the hunter, a healing potion and its item. The
// hunter, a human fighter, is critical under 15 % HP, crowded under 60 % and
// outmatched under 30 %.
const (
	backWolfID    int32 = 0x20000002
	potionObj     int32 = 0x30000021
	healingPotion int32 = 1061
)

// hitsFrom is the creature id, swinging from x, starting to hit the hunter
// for damage, which leaves it at hp.
func hitsFrom(id, x, damage, hp int32) []botclient.Event {
	return []botclient.Event{
		botclient.AutoAttackStart{ObjectID: selfID},
		botclient.Attack{AttackerID: id, Pos: botclient.Point{X: x}, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: damage}}},
		vitals(hp, 100),
	}
}

// meleeAt is a hunter at x 3000, so that the fixture navigation, open ground
// from the world origin, leaves it room to run either way, with wolves 30 and
// 40 ahead of it.
func meleeAt(t *testing.T, speed int32) *spec {
	t.Helper()
	ui := hunter()
	ui.Pos = botclient.Point{X: 3000}
	front, back := wolf(wolfID, 3030), wolf(backWolfID, 3040)
	front.RunSpeed, back.RunSpeed = speed, speed
	s := newSpec(t, hunterConfig(t))
	s.enter(ui, front, back)
	return s
}

// fleeing fails the spec unless the next frame is rule's move back from x
// 3000, away from the wolves ahead.
func (s *spec) fleeing(rule string) {
	s.t.Helper()
	got, p := s.next(5 * time.Second)
	move, ok := p.(botwire.ClientMoveBackwardToLocation)
	if got != rule || !ok || move.To.X >= move.Origin.X {
		s.t.Fatalf("frame = rule %q %#v, want rule %q running away", got, p, rule)
	}
}

// Features: combat.
//
// The hunter fights what hits it: it selects the monster and, once the
// server says it is selected, attacks it.
func TestSpecHunterCombatFightsBack(t *testing.T) {
	s := newHunter(t, hunterConfig(t), wolf(wolfID, 30))
	s.feed(hitBy(wolfID)...)
	s.want(5*time.Second, "attacked", attack(wolfID))
	s.feed(botclient.MyTargetSelected{ObjectID: wolfID})
	rule, p := s.next(5 * time.Second)
	switch p := p.(type) {
	case botwire.ClientAction:
		if p.ObjectID == wolfID && rule == "attacked" {
			return
		}
	case botwire.ClientAttackRequest:
		if p.ObjectID == wolfID && rule == "attacked" {
			return
		}
	}
	t.Fatalf("frame = rule %q %#v, want an attack on the wolf", rule, p)
}

// Features: combat.
//
// A sitting hunter that is hit stands up before it fights.
func TestSpecHunterCombatStandsUp(t *testing.T) {
	s := newHunter(t, hunterConfig(t), wolf(wolfID, 30))
	s.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
	s.feed(hitBy(wolfID)...)
	s.want(5*time.Second, "attacked", sitToggle)
}

// Features: combat.
//
// Of two monsters hitting it the hunter fights the one that dealt more.
func TestSpecHunterCombatPicksTheHardestHitter(t *testing.T) {
	for _, tt := range []struct {
		name        string
		front, back int32
		want        int32
	}{
		{name: "the front one", front: 20, back: 5, want: wolfID},
		{name: "the back one", front: 5, back: 20, want: backWolfID},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newHunter(t, hunterConfig(t), wolf(wolfID, 30), wolf(backWolfID, -30))
			s.feed(append(hitsFrom(wolfID, 30, tt.front, 90), hitsFrom(backWolfID, -30, tt.back, 90)...)...)
			s.want(5*time.Second, "outnumbered", attack(tt.want))
		})
	}
}

// Features: combat.
//
// Outnumbered and outmatched, the hunter runs while the monsters are slower than
// it; from monsters as fast as it, it does not run.
func TestSpecHunterCombatRunsWhenOutnumbered(t *testing.T) {
	for _, tt := range []struct {
		name  string
		hp    int32
		speed int32
		runs  bool
	}{
		{name: "outmatched, slower monsters", hp: 25, speed: 50, runs: true},
		{name: "outmatched, monsters as fast", hp: 25, speed: 100},
		{name: "not outmatched", hp: 35, speed: 50},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := meleeAt(t, tt.speed)
			s.feed(append(hitsFrom(wolfID, 3030, 20, tt.hp), hitsFrom(backWolfID, 3040, 5, tt.hp)...)...)
			if tt.runs {
				s.fleeing("outnumbered")
				return
			}
			rule, p := s.next(5 * time.Second)
			if a, ok := p.(botwire.ClientAction); !ok || rule != "outnumbered" || a.ObjectID != wolfID {
				t.Fatalf("frame = rule %q %#v, want outnumbered fighting the hardest hitter", rule, p)
			}
		})
	}
}

// Features: combat.
//
// At critical HP the hunter drinks a potion it carries, not another inside
// the potions' reuse, and above the critical level it saves them.
func TestSpecHunterCombatDrinksAPotion(t *testing.T) {
	drink := botwire.ClientUseItem{ObjectID: potionObj}
	for _, tt := range []struct {
		name string
		hp   int32
		want bool
	}{
		{name: "critical", hp: 10, want: true},
		{name: "above critical", hp: 20},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newHunter(t, hunterConfig(t), wolf(wolfID, 30))
			s.feed(itemGained(potionObj, healingPotion, 5))
			s.feed(hitsFrom(wolfID, 30, 5, tt.hp)...)
			if !tt.want {
				if got := countFrames[botwire.ClientUseItem](s.framesFor(5 * time.Second)); got != 0 {
					t.Fatalf("drank %d potions", got)
				}
				return
			}
			s.want(5*time.Second, "critical", drink)
			if got := countFrames[botwire.ClientUseItem](s.framesFor(5 * time.Second)); got != 0 {
				t.Fatalf("drank %d more potions inside the reuse", got)
			}
		})
	}
}

// Features: combat.
//
// At critical HP with nothing to drink the hunter runs from the monster it
// fights.
func TestSpecHunterCombatRunsAtCriticalHP(t *testing.T) {
	s := meleeAt(t, 50)
	s.feed(hitsFrom(wolfID, 3030, 5, 90)...)
	s.next(5 * time.Second)
	s.feed(botclient.MyTargetSelected{ObjectID: wolfID}, vitals(10, 100))
	deadline := s.now.Add(10 * time.Second)
	rule, p := s.next(10 * time.Second)
	for rule != "critical" {
		rule, p = s.next(deadline.Sub(s.now))
	}
	move, ok := p.(botwire.ClientMoveBackwardToLocation)
	if !ok || move.To.X >= move.Origin.X {
		t.Fatalf("frame = %#v, want a run away", p)
	}
}

// Features: combat.
//
// Two monsters on a hunter under the crowded HP: it drinks early.
func TestSpecHunterCombatDrinksWhenCrowded(t *testing.T) {
	s := newHunter(t, hunterConfig(t), wolf(wolfID, 30), wolf(backWolfID, -30))
	s.feed(itemGained(potionObj, healingPotion, 5))
	s.feed(append(hitsFrom(wolfID, 30, 20, 50), hitsFrom(backWolfID, -30, 5, 50)...)...)
	s.want(5*time.Second, "critical", botwire.ClientUseItem{ObjectID: potionObj})
}

// Features: combat.
//
// A player who hits the hunter is fought back when the player is flagged or
// has karma, and left alone when not.
func TestSpecHunterCombatFightsFlaggedPlayers(t *testing.T) {
	for _, tt := range []struct {
		name        string
		flag, karma int32
		fights      bool
	}{
		{name: "flagged", flag: 1, fights: true},
		{name: "karma", karma: 100, fights: true},
		{name: "neither"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newHunter(t, hunterConfig(t), botclient.CharInfo{
				ObjectID: strangerID, Name: strangerName, Pos: botclient.Point{X: 30},
				RunSpeed: 100, Running: true, PvPFlag: tt.flag, Karma: tt.karma,
			})
			s.feed(hitBy(strangerID)...)
			if tt.fights {
				s.want(5*time.Second, "attacked", attack(strangerID))
				return
			}
			for _, p := range s.framesFor(5 * time.Second) {
				a, action := p.(botwire.ClientAction)
				r, request := p.(botwire.ClientAttackRequest)
				if action && a.ObjectID == strangerID || request && r.ObjectID == strangerID {
					t.Fatalf("frame %#v on a player with neither flag nor karma", p)
				}
			}
		})
	}
}

// Features: combat.
//
// A healer class hunting heals itself when hurt in a fight: it selects itself
// and casts a heal.
func TestSpecHunterCombatHealsItself(t *testing.T) {
	const (
		cleric     int32 = 15
		heal       int32 = 1011
		battleHeal int32 = 1015
	)
	s := newSpec(t, hunterConfig(t))
	s.enter(me(cleric, 20, 0), wolf(wolfID, 30), knows(heal, battleHeal))
	s.feed(hitsFrom(wolfID, 30, 5, 50)...)
	s.want(5*time.Second, "heal", attack(selfID))
	s.feed(botclient.MyTargetSelected{ObjectID: selfID})
	rule, p := s.next(5 * time.Second)
	if cast, ok := p.(botwire.ClientRequestMagicSkillUse); ok && rule == "heal" && cast.SkillID == heal {
		return
	}
	t.Fatalf("frame = rule %q %#v, want a heal", rule, p)
}

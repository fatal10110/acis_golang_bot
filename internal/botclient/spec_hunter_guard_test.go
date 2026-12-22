package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the hunter's PvP guards.

// foe is a player 30 ahead of the hunter with the PvP flag and karma.
func foe(flag, karma int32) botclient.CharInfo {
	return botclient.CharInfo{
		ObjectID: strangerID, Name: strangerName, Pos: botclient.Point{X: 3030},
		RunSpeed: 100, Running: true, PvPFlag: flag, Karma: karma,
	}
}

// attackingFoe is a hunter at x 3000 that was hit by a flagged or karma
// player and has attacked it.
func attackingFoe(t *testing.T, flag, karma int32, more ...botclient.Event) *spec {
	t.Helper()
	ui := hunter()
	ui.Pos = botclient.Point{X: 3000}
	s := newSpec(t, hunterConfig(t))
	s.enter(append([]botclient.Event{ui, foe(flag, karma)}, more...)...)
	s.feed(hitsFrom(strangerID, 3030, 5, 90)...)
	at := botwire.Point{X: 3000}
	s.want(5*time.Second, "attacked", botwire.ClientAction{ObjectID: strangerID, Origin: at})
	s.feed(botclient.MyTargetSelected{ObjectID: strangerID})
	return s
}

// unflagged is the foe's flag running out, its karma kept.
func unflagged(karma int32) botclient.RelationChanged {
	return botclient.RelationChanged{ObjectID: strangerID, Karma: karma, AutoAttackable: karma > 0}
}

// Features: pvp, guard.
//
// The hunter's attack on a player whose flag ends is stopped by a move, which
// drops the attack; a player with karma stays fair game.
func TestSpecHunterGuardStopsTheAttack(t *testing.T) {
	for _, tt := range []struct {
		name        string
		flag, karma int32
		stops       bool
	}{
		{name: "the flag ends", flag: 1, stops: true},
		{name: "karma", karma: 100},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := attackingFoe(t, tt.flag, tt.karma)
			s.played(3 * time.Second)
			s.feed(unflagged(tt.karma))
			if !tt.stops {
				for _, f := range s.played(3 * time.Second) {
					if f.Rule == "guard" {
						t.Fatalf("guard frame %x on a player with karma", f.Frame)
					}
				}
				return
			}
			rule, p := s.next(time.Second)
			if _, ok := p.(botwire.ClientMoveBackwardToLocation); rule != "guard" || !ok {
				t.Fatalf("frame = rule %q %#v, want a move of rule guard", rule, p)
			}
			for _, p := range s.framesFor(5 * time.Second) {
				if a, ok := p.(botwire.ClientAction); ok && a.ObjectID == strangerID {
					t.Fatalf("frame %#v: the hunter went back to the unflagged player", a)
				}
			}
		})
	}
}

// Features: pvp, guard.
//
// A damage cast in flight on a player whose flag ends is stopped with an Esc,
// while the server still takes one. The hunter is a mystic here: a fighter's
// attack skills wait for a weapon the game data names.
func TestSpecHunterGuardEscapesTheCast(t *testing.T) {
	const windStrike int32 = 1177
	ui := me(botclient.ClassHumanMystic, hunterLevel, 0)
	ui.Pos = botclient.Point{X: 3000}
	s := newSpec(t, hunterConfig(t))
	s.enter(ui, foe(1, 0), knows(windStrike))
	s.feed(hitsFrom(strangerID, 3030, 5, 90)...)
	s.want(5*time.Second, "attacked", botwire.ClientAction{ObjectID: strangerID, Origin: botwire.Point{X: 3000}})
	s.feed(botclient.MyTargetSelected{ObjectID: strangerID})
	s.castWithin(5*time.Second, windStrike)
	s.feed(botclient.MagicSkillUse{CasterID: selfID, TargetID: strangerID, SkillID: windStrike, Level: 1, HitTime: 3 * time.Second, Reuse: 8 * time.Second})
	s.feed(unflagged(0))
	s.want(time.Second, "guard", botwire.ClientRequestTargetCancel{})
}

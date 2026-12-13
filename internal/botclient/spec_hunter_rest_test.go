package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The specs of the hunter's rest. The hunter, a human fighter, sits under
// 35 % HP or 15 % MP and stands at 90 % HP and 70 % MP.

// seatedHunter is a hunter that sat down to rest at hp and mp, the seat
// confirmed by the server.
func seatedHunter(t *testing.T, hp, mp int32) *spec {
	t.Helper()
	s := newHunter(t, hunterConfig(t))
	s.feed(vitals(hp, mp))
	s.want(10*time.Second, "rest", sitToggle)
	s.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
	return s
}

// Features: rest.
//
// Out of combat with HP or MP under its sit level the hunter sits, and at or
// above the level it does not.
func TestSpecHunterRestSits(t *testing.T) {
	for _, tt := range []struct {
		name   string
		hp, mp int32
		sits   bool
	}{
		{name: "low HP", hp: 30, mp: 100, sits: true},
		{name: "low MP", hp: 100, mp: 10, sits: true},
		{name: "HP at the level", hp: 35, mp: 100},
		{name: "MP at the level", hp: 100, mp: 15},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newHunter(t, hunterConfig(t))
			s.feed(vitals(tt.hp, tt.mp))
			if tt.sits {
				s.want(10*time.Second, "rest", sitToggle)
				return
			}
			s.quiet(20 * time.Second)
		})
	}
}

// Features: rest.
//
// The seated hunter stands once what it sat for recovered to the stand level,
// and not before.
func TestSpecHunterRestStands(t *testing.T) {
	for _, tt := range []struct {
		name         string
		hp, mp       int32
		below, above [2]int32
	}{
		{name: "for HP", hp: 30, mp: 100, below: [2]int32{89, 100}, above: [2]int32{90, 100}},
		{name: "for MP", hp: 100, mp: 10, below: [2]int32{100, 69}, above: [2]int32{100, 70}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := seatedHunter(t, tt.hp, tt.mp)
			s.feed(vitals(tt.below[0], tt.below[1]))
			s.quiet(20 * time.Second)
			s.feed(vitals(tt.above[0], tt.above[1]))
			s.want(10*time.Second, "rest", sitToggle)
		})
	}
}

// Features: rest, combat.
//
// The hunter does not sit in combat: it sits once the combat ends.
func TestSpecHunterRestWaitsForTheFight(t *testing.T) {
	s := newHunter(t, hunterConfig(t), wolf(wolfID, 30))
	s.feed(botclient.AutoAttackStart{ObjectID: selfID}, vitals(30, 100))
	if s.says(10*time.Second, sitToggle) {
		t.Fatal("sat in combat")
	}
	s.feed(botclient.AutoAttackStop{ObjectID: selfID}, botclient.DeleteObject{ObjectID: wolfID})
	s.want(10*time.Second, "rest", sitToggle)
}

// Features: rest.
//
// A moving hunter sits once it stands still.
func TestSpecHunterRestSitsAfterTheWalk(t *testing.T) {
	s := newHunter(t, hunterConfig(t))
	s.feed(botclient.MoveToLocation{ObjectID: selfID, Dest: botclient.Point{X: 500}}, vitals(30, 100))
	arrives := s.now.Add(5 * time.Second)
	s.want(20*time.Second, "rest", sitToggle)
	if s.now.Before(arrives) {
		t.Fatalf("sat %s before the walk ended", arrives.Sub(s.now))
	}
}

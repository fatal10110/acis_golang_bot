package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// fightMemo is what one pick learned of the spots' pack fights: packOdds
// per spot and lowestDie per spot and level. A pick asks a spot's fight up
// to ten times (the spots of its level, the lower ones, the starter and
// demand spots, each tier of a trip, each destination of one), always of the
// same bot at the same now: nothing the fight reads (its stats, build,
// servitor, potions and crew, spotInput) changes while the pick runs, so
// the answer is kept until it ends. The brain's one goroutine owns it
// (spotVisit.fights); it lives from openFights to closeFights and never
// outlives a pick.
type fightMemo struct {
	now  time.Time
	odds map[*datapack.Spot]spotOdds
	die  map[lowKey]lowOdds
	// computed counts the fights the memo has run: the ones it did not
	// serve.
	computed int
}

// spotOdds is packOdds's answer for one spot.
type spotOdds struct {
	margin, kill, die float64
	ok                bool
}

// lowKey is the question of lowestDie: a spot and the level of the members.
type lowKey struct {
	s  *datapack.Spot
	lo int
}

// lowOdds is lowestDie's answer.
type lowOdds struct {
	die float64
	ok  bool
}

// openFights starts the memo of a pick at now when none is running, and
// reports whether it did: only that caller closes it (closeFights). A pick
// inside a pick (planTrip from claimSpot) shares the outer one.
func (v *spotVisit) openFights(now time.Time) bool {
	if v.fights != nil {
		return false
	}
	v.fights = &fightMemo{now: now}
	return true
}

// closeFights ends the memo openFights started.
func (v *spotVisit) closeFights(opened bool) {
	if opened {
		v.fights = nil
	}
}

// memo is the running pick's memo when it holds for now, else nil: a fight
// asked at another instant is not the pick's.
func (v *spotVisit) memo(now time.Time) *fightMemo {
	if m := v.fights; m != nil && m.now.Equal(now) {
		return m
	}
	return nil
}

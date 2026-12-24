package spots

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// fightMemo is what one pick learned of the spots' pack fights: PackOdds per
// spot and LowestDie per spot and level. A pick asks a spot's fight up to ten
// times (the spots of its level, the lower ones, the starter and demand
// spots, each tier of a trip, each destination of one), always of the same bot
// at the same now: nothing the fight reads (its stats, build, servitor,
// potions and crew, SpotInput) changes while the pick runs, so the answer is
// kept until it ends. The brain's one goroutine owns it (visit.fights); it
// lives from openFights to closeFights and never outlives a pick.
type fightMemo struct {
	now  time.Time
	odds map[*datapack.Spot]spotOdds
	// read is the odds of the lower demand spots by demandReading (readOdds), apart
	// from odds: a pick that asks a spot both ways gets each its own.
	read map[*datapack.Spot]spotOdds
	die  map[lowKey]lowOdds
	// computed counts the fights the memo has run: the ones it did not serve.
	computed int
}

// spotOdds is PackOdds's answer for one spot.
type spotOdds struct {
	margin, kill, die float64
	ok                bool
}

// lowKey is the question of LowestDie: a spot and the level of the members.
type lowKey struct {
	s  *datapack.Spot
	lo int
}

// lowOdds is LowestDie's answer.
type lowOdds struct {
	die float64
	ok  bool
}

// openFights starts the memo of a pick at now when none is running, and
// reports whether it did: only that caller closes it (closeFights). A pick
// inside a pick (planTrip from claimSpot) shares the outer one.
func (s *Spots) openFights(now time.Time) bool {
	if s.visit.fights != nil {
		return false
	}
	s.visit.fights = &fightMemo{now: now}
	return true
}

// closeFights ends the memo openFights started.
func (s *Spots) closeFights(opened bool) {
	if opened {
		s.visit.fights = nil
	}
}

// memo is the running pick's memo when it holds for now, else nil: a fight
// asked at another instant is not the pick's.
func (s *Spots) memo(now time.Time) *fightMemo {
	if m := s.visit.fights; m != nil && m.now.Equal(now) {
		return m
	}
	return nil
}

// LowestDie is the lowest-lived member's die time at spot sp for members of
// level lo (the party's lowestDie, which compute runs), kept by the running
// pick's memo: the party feature asks it for a wide band's fit (#1013) and
// shares the pick's memo with PackOdds. Not ok when compute finds none.
func (s *Spots) LowestDie(sp *datapack.Spot, lo int, now time.Time, compute func() (float64, bool)) (float64, bool) {
	if s == nil {
		return compute()
	}
	m := s.memo(now)
	if m == nil {
		return compute()
	}
	k := lowKey{sp, lo}
	if o, hit := m.die[k]; hit {
		return o.die, o.ok
	}
	m.computed++
	die, ok := compute()
	if m.die == nil {
		m.die = make(map[lowKey]lowOdds)
	}
	m.die[k] = lowOdds{die: die, ok: ok}
	return die, ok
}

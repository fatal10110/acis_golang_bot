package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestPvPCarried checks a pvp bot its party carries (#957) starts no hunt,
// challenge, duel, arena trip or siege: its party leads it out of where it
// was stranded, and its PvP rules would pull it away. Each holds only while
// carried.
func TestPvPCarried(t *testing.T) {
	hunt := func(carried bool) bool {
		b := huntBrain(t)
		b.partyStrand.carried = carried
		b.handleOne(t, CharInfo{ObjectID: pcID, Name: foeName, Pos: Point{Y: 300}, PvPFlag: 1}, t0)
		return fightsWith(b, "hunt", pcID, at(time.Second))
	}
	challenge := func(carried bool) string {
		b := findBrain(t, nil)
		b.partyStrand.carried = carried
		return challenged(t, b, at(time.Second))
	}
	duel := func(carried bool) (answered, yes bool) {
		b := findBrain(t, nil)
		b.partyStrand.carried = carried
		due := ask(t, b, time.Second)
		if carried {
			return duelAnswer(b, at(time.Second))
		}
		return duelAnswer(b, due)
	}
	arena := func(carried bool) bool {
		b := huntBrain(t)
		b.cfg.Travel.zones.Arenas = []datapack.Zone{box(5000, 5000, 6000, 6000)}
		b.spot.arrived = true
		b.pvp.arena.due = t0
		b.partyStrand.carried = carried
		return b.arenaReady(at(time.Second))
	}
	siege := func(carried bool) bool {
		b := siegeBrain(t, true, Point{X: 3000, Y: 2000})
		b.partyStrand.carried = carried
		b.handleOne(t, SystemMessage{ID: msgEnteredCombatZone}, t0)
		siegeSide(b, botwire.UserRelationSiegeDefender, t0)
		rule, a := b.decide(at(time.Second))
		return rule == "siege" && a.kind == actSiegeList
	}
	t.Run("hunt", func(t *testing.T) {
		if !hunt(false) || hunt(true) {
			t.Fatalf("hunted %v, carried %v: want yes, then no", hunt(false), hunt(true))
		}
	})
	t.Run("challenge", func(t *testing.T) {
		if challenge(false) != foeName || challenge(true) != "" {
			t.Fatalf("challenged %q, carried %q: want %q, then none", challenge(false), challenge(true), foeName)
		}
	})
	t.Run("duel answer", func(t *testing.T) {
		if answered, yes := duel(false); !answered || !yes {
			t.Fatalf("answered %v yes %v: want yes", answered, yes)
		}
		if answered, yes := duel(true); !answered || yes {
			t.Fatalf("carried: answered %v yes %v: want declined at once", answered, yes)
		}
	})
	t.Run("arena trip", func(t *testing.T) {
		if !arena(false) || arena(true) {
			t.Fatalf("arena trip ready %v, carried %v: want yes, then no", arena(false), arena(true))
		}
	})
	t.Run("siege", func(t *testing.T) {
		if !siege(false) || siege(true) {
			t.Fatalf("siege list asked %v, carried %v: want yes, then no", siege(false), siege(true))
		}
	})
}

// TestPartyCarriedStatus checks the carry reaches the organizer (#957): a
// bot that joined its bot party stranded reads Carried, not Stranded, in
// its status while in the party, and neither once the party ended; one
// that joined with a spot of its level in reach reads neither.
func TestPartyCarriedStatus(t *testing.T) {
	far := Point{X: strandTown - 1000}
	for _, stranded := range []bool{true, false} {
		b := newCarryMember(t, stranded, true, far, NewPartyClaims())
		now := at(2 * time.Second)
		b.publishStatus(now, true)
		if st := b.cfg.link.board.load(); st.Carried != stranded || st.Stranded {
			t.Fatalf("stranded %v: status Carried %v Stranded %v, want %v and false", stranded, st.Carried, st.Stranded, stranded)
		}
		handleAt(t, b, at(3*time.Second), PartySmallWindowDeleteAll{})
		b.publishStatus(at(3*time.Second), true)
		if st := b.cfg.link.board.load(); st.Carried {
			t.Fatalf("stranded %v: status Carried after the party ended", stranded)
		}
	}
}

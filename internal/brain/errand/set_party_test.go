package errand

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

type fixedParty struct{ leash Leash }

func (p fixedParty) TownLeash(time.Time) Leash { return p.leash }
func (p fixedParty) SpawnWalk(time.Time) func(botclient.Point) bool {
	return func(botclient.Point) bool { return false }
}

// TestSetPartyWiresTheParty: a visitor built with no party takes the party once it is
// wired, and a nil visitor takes none.
func TestSetPartyWiresTheParty(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	v := NewVisitor(Config{})
	if v.leash(now) != LeashNone {
		t.Fatal("a visitor with no party is leashed")
	}
	v.SetParty(fixedParty{leash: LeashTown})
	if got := v.leash(now); got != LeashTown {
		t.Errorf("leash after SetParty = %v, want the town", got)
	}
	v.SetParty(nil)
	if v.leash(now) != LeashNone {
		t.Error("a nil party leashes")
	}
	var off *Visitor
	off.SetParty(fixedParty{})
}

package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The specs of the items passed over for another bot's claim: the bot takes
// them once that claim has lapsed (#1237).

// Features: loot.
//
// An item the bot passed over for another bot's claim is not clicked while
// that bot renews the claim, however long, and is clicked once the claim has
// lapsed, without coming into sight again.
func TestSpecLootTakesBackLapsedClaim(t *testing.T) {
	for _, tt := range []struct {
		name string
		// start brings lootA into the bot's sight, another bot's claim on it.
		start func(s *spec)
	}{
		{name: "an item it saw", start: func(s *spec) {
			s.enter(me(0, 20, 0))
			s.feed(seen(lies(lootA, adenaTemplate, 20)))
		}},
		{name: "the drop of its own kill", start: func(s *spec) {
			s.enter(me(0, 20, 0), monster(wolfID, 20001, botclient.Point{X: 40}))
			s.feed(hitBy(wolfID)...)
			s.feed(botclient.Die{ObjectID: wolfID}, dropped(wolfID, lies(lootA, adenaTemplate, 20)))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			claims := botclient.NewGroundClaims()
			if !claims.Claim(lootA, otherBot, specStart) {
				t.Fatal("claim refused")
			}
			s := newSpec(t, claimConfig(claims))
			tt.start(s)
			for range 8 {
				if got := s.pickups(5 * time.Second); got != nil {
					t.Fatalf("clicked %v while another bot claims it", got)
				}
				if !claims.Claim(lootA, otherBot, s.now) {
					t.Fatal("the other bot lost its claim")
				}
			}
			// The other bot's last claim, made now, lapses in 15 s.
			if got := s.pickups(14 * time.Second); got != nil {
				t.Fatalf("clicked %v before the claim lapsed", got)
			}
			s.want(5*time.Second, "loot", click(lootA))
		})
	}
}

// Features: loot.
//
// A bot whose claim lapsed, and whose item another bot took over and then
// stopped looting, takes the item back.
func TestSpecLootTakesBackItemTakenOver(t *testing.T) {
	s, claims := clickedA(t)
	// The other bot's claim, made once this bot's has lapsed: held to 31 s on.
	if !claims.Claim(lootA, otherBot, s.now.Add(16*time.Second)) {
		t.Fatal("claim refused")
	}
	if got := s.pickups(30 * time.Second); got != nil {
		t.Fatalf("clicked %v, another bot's item", got)
	}
	if got := s.pickups(6 * time.Second); !slices.Equal(got, []int32{lootA}) {
		t.Fatalf("clicked %v after the claim lapsed, want %d", got, lootA)
	}
}

// Features: loot.
//
// An item passed over for another bot's claim waits while it lies outside the
// loot radius: the lapse of the claim does not send the bot back to it, coming
// back inside the radius does.
func TestSpecLootLapsedClaimWaitsOutOfRadius(t *testing.T) {
	claims := botclient.NewGroundClaims()
	// Held to 25 s on, so it still runs when the bot looks at the item at 15 s.
	if !claims.Claim(lootA, otherBot, specStart.Add(10*time.Second)) {
		t.Fatal("claim refused")
	}
	s := newSpec(t, claimConfig(claims))
	s.enter(me(0, 20, 0))
	s.feed(seen(lies(lootA, adenaTemplate, 20)))
	if got := s.pickups(18 * time.Second); got != nil {
		t.Fatalf("clicked %v while another bot claims it", got)
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 2000}})
	if got := s.pickups(30 * time.Second); got != nil {
		t.Fatalf("clicked %v from outside the loot radius", got)
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{}})
	s.want(5*time.Second, "loot", click(lootA))
}

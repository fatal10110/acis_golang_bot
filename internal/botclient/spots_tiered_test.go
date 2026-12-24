package botclient

import (
	"testing"
	"time"
)

// TestClaimOwnClearsTiered holds the mark of a lower trip (spotState.tiered, cleared when
// the bot claims a spot of its level) on the leader's fallback: claimOwn clears it where it
// claims a spot of the bot's own level, and leaves it where it only keeps the spot held.
func TestClaimOwnClearsTiered(t *testing.T) {
	// Leader 15, member 12: the band spot is in another SCC, so the leader falls back to
	// its own level's.
	s13far, s16 := testSpot("s13", travelFar, 0, 11, 13, 9), testSpot("s16", 3000, 0, 14, 16, 9)
	for _, tt := range []struct {
		name   string
		held   bool
		tiered bool
	}{
		{name: "a claim of its own level"},
		{name: "a held spot of its own level is kept", held: true, tiered: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := newLeadSpotBrain(t, 15, []PartyMember{mate(abelID, 12)}, s13far, s16)
			if tt.held {
				spotAt(b, 1, false, 2)
			}
			b.spot.tiered = true // a lower trip's mark
			b.ruleSpot(at(time.Second))
			if v := &b.spot; !v.held || v.idx != 1 {
				t.Fatalf("spot %+v, want the own level's spot held", *v)
			}
			if b.spot.tiered != tt.tiered {
				t.Errorf("tiered = %v, want %v", b.spot.tiered, tt.tiered)
			}
		})
	}
}

// TestTakeStarterClearsTiered holds that a starter claim clears the mark of a lower trip.
func TestTakeStarterClearsTiered(t *testing.T) {
	b := newSpotBrain(t, 3, testSpot("low", 3000, 0, 3, 3, 9))
	b.spot.tiered = true // a lower trip's mark
	if !b.takeStarter([]spotCand{{i: 0, at: Point{X: 3000}}}) {
		t.Fatal("no starter spot claimed")
	}
	if v := &b.spot; !v.held || v.idx != 0 {
		t.Fatalf("spot %+v, want the starter spot held", *v)
	}
	if b.spot.tiered {
		t.Error("tiered still set after a starter claim")
	}
}

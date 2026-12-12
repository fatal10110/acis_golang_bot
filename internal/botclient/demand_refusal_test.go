package botclient

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// TestHuntSpotRefused: a demand party's leader that does not claim its hunt's
// spot logs why, once for each hunt and reason.
func TestHuntSpotRefused(t *testing.T) {
	far := int32(10 * 1000 * 1000)
	tests := []struct {
		name  string
		spot  string
		x     int32
		setup func(*Brain)
		why   string
	}{
		{name: "no such maker", spot: "gone", x: 3000, why: huntNoSpot},
		{name: "avoided", spot: "low", x: 3000, why: huntNoSpot, setup: func(b *Brain) { b.spot.avoid.set(1, at(time.Hour)) }},
		{name: "full", spot: "low", x: 3000, why: huntFull, setup: func(b *Brain) { b.cfg.Spots.claimN([]int{1}, b.cfg.Spots.caps[1]) }},
		{name: "out of reach", spot: "low", x: far, why: huntFar},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			band, low := testSpot("band", 1000, 0, 32, 35, 9), testSpot("low", tt.x, 0, 22, 24, 9)
			b := newLeadSpotBrain(t, 34, []PartyMember{mate(abelID, 34)}, band, low)
			var logged bytes.Buffer
			b.cfg.log = slog.New(slog.NewTextHandler(&logged, nil))
			b.setPartySlot(Command{Kind: CommandLead, Arg: "Abel Beth Cole", Hunt: &PartyHunt{NPC: 20001, Level: 24, Spot: tt.spot}})
			if tt.setup != nil {
				tt.setup(b)
			}
			here, ok := b.locate(b.standing(at(time.Second)))
			if !ok {
				t.Fatal("the leader is off walkable ground")
			}
			for _, now := range []time.Time{at(time.Second), at(2 * spotRetry)} {
				if b.claimHuntSpot(&here, now) {
					t.Fatalf("claimed spot %d, want it refused", b.spot.idx)
				}
			}
			if got := strings.Count(logged.String(), "hunt spot refused"); got != 1 {
				t.Errorf("logged %d refusals, want 1:\n%s", got, logged.String())
			}
			if want := `why="` + tt.why + `"`; !strings.Contains(logged.String(), want) {
				t.Errorf("log = %s, want %s", logged.String(), want)
			}
		})
	}
}

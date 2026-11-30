package botclient

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestPartyLeaderOwnLevelSpot (#849): a leader whose bot members' band fits
// spots of the map but none it can claim from where it stands (another SCC,
// avoided), with no trip, falls back to its own level for its whole party:
// it claims a spot of its level, shares one past its cap, or farms beside
// one, keeps a held spot its own level fits rather than give it back or hop,
// and gives back only a spot that fits neither. Band spots in reach but full
// leave it beside one. It never idles past spotRetry while a spot it fits is
// in reach, and logs each fruitless band search: INFO while it farms none,
// else DEBUG (docs/parties/spots.md, "Fit by level" and "No gatekeeper
// trip").
func TestPartyLeaderOwnLevelSpot(t *testing.T) {
	// Leader 15, member 12: band [12, 14]. s13 (top 13) fits the band and
	// the leader's own level; s16 and s17 its own level only; s20 neither.
	s17, s16, s20 := testSpot("s17", 1000, 0, 15, 17, 9), testSpot("s16", 3000, 0, 14, 16, 9), testSpot("s20", 0, 3000, 18, 20, 9)
	s13, s13far := testSpot("s13", 0, 2000, 11, 13, 9), testSpot("s13", travelFar, 0, 11, 13, 9)
	member12 := []PartyMember{mate(abelID, 12)}
	tests := []struct {
		name  string
		spots []datapack.Spot
		setup func(b *Brain)
		// spot is the spot farmed after the first decision ("" none), beside
		// whether beside it; counts are each spot's held and beside after it.
		spot   string
		beside bool
		counts [][2]int
		// level is the level of the no-band line logged ("": none).
		level string
		// kept: the spot and counts stand after spotRetry too.
		kept bool
	}{
		{
			name: "band only in another SCC: claims its own level's", spots: []datapack.Spot{s13far, s16},
			spot: "s16", counts: [][2]int{{0, 0}, {2, 0}}, level: "DEBUG", kept: true,
		},
		{
			name: "band spot avoided: claims its own level's", spots: []datapack.Spot{s13, s16},
			setup: func(b *Brain) {
				spotAt(b, 0, false, 2)
				b.moveOn(at(0), b.persona.Spots.AvoidFor)
			},
			spot: "s16", counts: [][2]int{{0, 0}, {2, 0}}, level: "DEBUG",
		},
		{
			name: "own level's full: shares one within its limit", spots: []datapack.Spot{s13far, s16},
			setup: func(b *Brain) { b.cfg.Spots.held[1] = 6 }, // cap 3, limit 9
			spot:  "s16", counts: [][2]int{{0, 0}, {8, 0}}, level: "DEBUG", kept: true,
		},
		{
			name: "own level's at its limit: farms beside one", spots: []datapack.Spot{s13far, s16},
			setup: func(b *Brain) { b.cfg.Spots.held[1] = 9 },
			spot:  "s16", beside: true, counts: [][2]int{{0, 0}, {9, 2}}, level: "DEBUG", kept: true,
		},
		{
			name: "band spot in reach at its limit: farms beside it", spots: []datapack.Spot{s13, s16},
			setup: func(b *Brain) { b.cfg.Spots.held[0] = 9 },
			spot:  "s13", beside: true, counts: [][2]int{{9, 2}, {0, 0}}, kept: true,
		},
		{
			name: "held misfit of its own level: keeps it, no hop", spots: []datapack.Spot{s13far, s17, s16},
			setup: func(b *Brain) { spotAt(b, 1, false, 2) },
			spot:  "s17", counts: [][2]int{{0, 0}, {2, 0}, {0, 0}}, level: "DEBUG", kept: true,
		},
		{
			name: "held misfit of neither: claims its own level's", spots: []datapack.Spot{s13far, s20, s16},
			setup: func(b *Brain) { spotAt(b, 1, false, 2) },
			spot:  "s16", counts: [][2]int{{0, 0}, {0, 0}, {2, 0}}, level: "DEBUG", kept: true,
		},
		{
			name: "held misfit of neither, its level's at their limit: farms beside one", spots: []datapack.Spot{s13far, s20, s16},
			setup: func(b *Brain) { spotAt(b, 1, false, 2); b.cfg.Spots.held[2] = 9 },
			spot:  "s16", beside: true, counts: [][2]int{{0, 0}, {0, 0}, {9, 2}}, level: "DEBUG", kept: true,
		},
		{
			name: "held misfit of neither, nothing of its level in reach: gives it back", spots: []datapack.Spot{s13far, s20},
			setup:  func(b *Brain) { spotAt(b, 1, false, 2) },
			counts: [][2]int{{0, 0}, {0, 0}}, level: "INFO",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newLeadSpotBrain(t, 15, member12, tt.spots...)
			var logs bytes.Buffer
			b.cfg.log = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
			if tt.setup != nil {
				tt.setup(b)
			}
			check := func(when string) {
				t.Helper()
				v := &b.spot
				got := ""
				if v.farming() {
					got = tt.spots[v.idx].Maker
				}
				if got != tt.spot || v.beside != tt.beside {
					t.Fatalf("%s: spot %q beside %v (%+v), want %q beside %v", when, got, v.beside, *v, tt.spot, tt.beside)
				}
				for i, c := range tt.counts {
					wantCounts(t, b, when, i, c[0], c[1])
				}
			}
			b.ruleSpot(at(time.Second))
			check("first pick")
			line := "party leader: no spot of its band in reach"
			switch logged := logs.String(); {
			case tt.level == "" && strings.Contains(logged, line):
				t.Fatalf("logged %q, want no no-band line", logged)
			case tt.level != "" && !strings.Contains(logged, "level="+tt.level+` msg="`+line):
				t.Fatalf("logged %q, want the no-band line at %s", logged, tt.level)
			}
			if tt.kept {
				b.ruleSpot(at(time.Second + spotRetry))
				check("after spotRetry")
			}
		})
	}
}

// TestPartyLeaderKeepsBandSpot (#849): a leader re-picking past the cap of
// the band spot it holds, with no other spot of the band in reach, keeps it
// though its own level does not fit it, rather than hop to a spot of its
// level. Leader 6, member 5: band [5, 6] lets aggro 7 in (Newbie), the
// leader's own level does not; s8 (top 8) fits its own level only.
func TestPartyLeaderKeepsBandSpot(t *testing.T) {
	band := testSpot("band", 0, 1000, 5, 7, 9)
	band.AggroLevel = 7
	s8 := testSpot("s8", 1000, 0, 6, 8, 9)
	b := newLeadSpotBrain(t, 6, []PartyMember{mate(abelID, 5)}, band, s8)
	spotAt(b, 0, false, 2)
	b.cfg.Spots.held[0] = 4 // past its cap 3
	b.ruleSpot(at(time.Second))
	if v := &b.spot; !v.held || v.idx != 0 {
		t.Fatalf("spot %+v, want the band spot kept", *v)
	}
	wantCounts(t, b, "re-pick", 0, 4, 0)
	wantCounts(t, b, "re-pick", 1, 0, 0)
}

package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func init() {
	registerSpecs(TestSpecMarketDemandNearLevel, TestSpecMarketDemandNearLevelHeld)
}

// demandNear is a Scavenger of level self over the near-level demand's spots (band toads of
// level band, the Turek of 24 and, for a bLevel over 0, the B monster of that level), both
// scrolls wanted, the D one at ten times the B one's price, the demand near its level on or off.
func demandNear(t *testing.T, self int32, band, bLevel int, near bool) (*spec, *botclient.StoreRegistry) {
	t.Helper()
	m := botclient.DemandNearTravel()
	r := botclient.DemandNearBoard(m, specStart)
	cfg := demandConfig(t, band, r, m)
	cfg.Nav = flatNav(t, botclient.Point{}, botclient.Point{X: demandBandX}, botclient.Point{X: 2000}, botclient.Point{X: demandTurekX})
	cfg.Spots = botclient.NewSpotRegistry(botclient.DemandNearSpots(band, bLevel), 1)
	cfg.Persona.DemandNearLevel = near
	s := newSpec(t, cfg)
	s.enter(demandSelf(self), knows(botclient.SkillSpoil, botclient.SkillSweeper))
	return s, r
}

// claimed are the scrolls of the two wants the bot has a claim on, lowest first.
func claimed(r *botclient.StoreRegistry, s *spec) []int32 {
	var out []int32
	for _, item := range []int32{botclient.DemandScroll, botclient.DemandScrollB} {
		if slices.Contains(botclient.BoardWantClaims(r, item, s.now), selfID) {
			out = append(out, item)
		}
	}
	return out
}

// Features: market, spots.
//
// A level 63 Scavenger that sells recipe scrolls to a workshop wanting two: the B scroll's
// monster is 6 or 8 levels under it, the D scroll's 39, at ten times the price. With the switch
// off it takes the D one's spot. With the demand near its level (the switch on) it takes the
// nearer spot, the B one's, and with only the D spot it still takes that: no monster is too far
// under the bot to hunt for a want (owner decision on #1501 and #1365, 2026-12-28). A bot of
// the scroll's own level takes the Turek spot, whichever the switch says.
func TestSpecMarketDemandNearLevel(t *testing.T) {
	type row struct {
		name         string
		self         int32
		band, bLevel int
		near         bool
		want         []int32
	}
	rows := []row{
		{"off: both in reach, the D one", 63, 63, 57, false, []int32{botclient.DemandScroll}},
		{"off: only the D one", 63, 63, 0, false, []int32{botclient.DemandScroll}},
		{"the scroll's own level, off", 27, 25, 0, false, []int32{botclient.DemandScroll}},
	}
	if onNewBrain(t) {
		rows = append(rows,
			row{"both in reach, the B one", 63, 63, 57, true, []int32{botclient.DemandScrollB}},
			row{"only the D one, far under, the D one", 63, 63, 0, true, []int32{botclient.DemandScroll}},
			row{"the B monster 8 levels under, the B one", 63, 63, 55, true, []int32{botclient.DemandScrollB}},
			row{"the scroll's own level, unchanged", 27, 25, 0, true, []int32{botclient.DemandScroll}},
		)
	}
	for _, tt := range rows {
		t.Run(tt.name, func(t *testing.T) {
			s, r := demandNear(t, tt.self, tt.band, tt.bLevel, tt.near)
			s.next(20 * time.Second)
			if got := claimed(r, s); !slices.Equal(got, tt.want) {
				t.Fatalf("claims on the scrolls %v, want %v", got, tt.want)
			}
		})
	}
}

// Features: market, spots.
//
// A level 30 Scavenger holds the Turek spot (level 24) for the want with the demand near its
// level. It gains levels to 34, ten over the monster: the hold the want gave it (an hour)
// stays, with the claim, and the spot rule walks it nowhere (owner decision on #1501 and
// #1365, 2026-12-28).
func TestSpecMarketDemandNearLevelHeld(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the switch is read by the new brain only")
	}
	s, r := demandNear(t, 30, 30, 0, true)
	s.next(20 * time.Second)
	if got := claimed(r, s); !slices.Equal(got, []int32{botclient.DemandScroll}) {
		t.Fatalf("claims %v at level 30, want the D scroll's", got)
	}
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 2000}})
	s.feed(monster(demandMonster, botclient.DemandTurek, botclient.Point{X: 2010}))
	if walks := spotWalks(s.played(10 * time.Minute)); len(walks) != 0 {
		t.Fatalf("spot rule walked to %v within the hold at level 30", walks)
	}
	levelled := demandSelf(34)
	levelled.Pos = botclient.Point{X: 2000}
	s.feed(levelled)
	walks := spotWalks(s.played(10 * time.Minute))
	if got := claimed(r, s); !slices.Equal(got, []int32{botclient.DemandScroll}) {
		t.Fatalf("claims %v 10 min after the level gained, want the D scroll's kept", got)
	}
	if len(walks) != 0 {
		t.Fatalf("spot rule walked to %v after the level gained, want the Turek spot held", walks)
	}
}

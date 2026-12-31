package spots

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestBandRefusals holds the counts of the leader's band line (#1373): each spot
// of the band counts once, by the first step of the pick's scan that refuses it,
// and no step is asked of a spot an earlier one refused. The leader is 20 with a
// member of 28, a wide band, at (1000, 2000).
func TestBandRefusals(t *testing.T) {
	band := func(name string, x int32) datapack.Spot { return farmSpot(name, x, 19, 22) }
	covered := packSpot("covered", 2800, 2000, 4, 20, 0)
	covered.MinLevel, covered.MaxLevel = 19, 22
	// In the wall between the two SCCs: no ground of its territory is walkable.
	walled := band("walled", 8220)
	walled.Territory = square(8200, 8240, 1960, 2040)
	spots := []datapack.Spot{
		band("held", 2000), band("route", 2100), band("avoided", 2200), band("far", 50000), band("farDeadly", 60000), band("closed", 2400),
		covered, band("model", 2600), band("member", 2700), band("bars", 2900), walled,
		farmSpot("otherLevel", 2300, 29, 31),
		// Refused by the route question, then avoided longer for a death.
		band("routeThenDied", 2150),
	}
	s := leader(t, splitNav(t), botclient.NewSpotRegistry(spots, 1), 20, 28)
	now := at(time.Second)
	s.visit.held, s.visit.idx = true, 0
	s.visit.route.avoided.Set(1, at(time.Hour))
	s.visit.avoid.Set(1, at(time.Hour))
	s.visit.avoid.Set(2, at(time.Hour))
	s.visit.route.avoided.Set(12, at(time.Hour))
	s.visit.avoid.Set(12, at(2*time.Hour))
	s.visit.pack = packBound{pack: 1, above: -100, until: at(time.Hour)}
	var asked []string
	s.Hooks().SiegeBlocks = func(p Point, _ time.Time) bool { return p.X == 2400 }
	s.Hooks().DeathBars = func(sp *datapack.Spot, _ time.Time) bool {
		asked = append(asked, sp.Maker)
		return sp.Maker == "bars" || sp.Maker == "far"
	}
	s.Hooks().MemberDie = func(sp *datapack.Spot, _ int) (float64, bool) { return 1, sp.Maker == "member" }
	// The pick's memo, holding the odds the pack fights would come to.
	odds := map[*datapack.Spot]spotOdds{}
	for i := range s.registry().Spots() {
		sp := s.spotAt(i)
		odds[sp] = spotOdds{margin: 3, kill: 10, die: 100, ok: true}
		if sp.Maker == "model" || sp.Maker == "farDeadly" {
			odds[sp] = spotOdds{margin: 3, kill: 10, die: 20, ok: true}
		}
	}
	s.visit.fights = &fightMemo{now: now, odds: odds}
	// One gatekeeper 2,000 off, inside MaxTravel.
	s.cfg.Travel = gateAt(Point{X: 3000, Y: 2000})
	here, ok := s.walker.Locate(s.walker.Standing(at(0)))
	if !ok {
		t.Fatal("off the navigation")
	}

	got := map[string]int{}
	attrs := s.bandRefusals(here, now)()
	for i := 0; i+1 < len(attrs); i += 2 {
		got[attrs[i].(string)] = attrs[i+1].(int)
	}
	sum := 0
	for _, tt := range []struct {
		name string
		want int
	}{
		{"held", 1},
		{"route", 1},
		{"avoided", 2},
		{"far", 2},
		{"closed", 1},
		{"covered", 1},
		{"model", 1},
		{"member", 1},
		{"bars", 1},
		{"nav", 1},
	} {
		if got[tt.name] != tt.want {
			t.Errorf("%s = %d, want %d (%v)", tt.name, got[tt.name], tt.want, attrs)
		}
		sum += got[tt.name]
	}
	if got["band_spots"] != sum || sum != 12 {
		t.Errorf("band_spots = %d, counts add up to %d, want 12", got["band_spots"], sum)
	}
	if slices.Contains(asked, "far") {
		t.Errorf("the bars were asked of a spot out of reach: %v", asked)
	}
	// Of the two out of reach, one passes the model: the bars, which would bar
	// it, are not asked.
	if got["far_fit"] != 1 || got["gates"] != 1 {
		t.Errorf("far_fit = %d, gates = %d, want 1 and 1 (%v)", got["far_fit"], got["gates"], attrs)
	}
	s.p.Spots.MaxTravel = 1999
	if attrs = s.bandRefusals(here, now)(); attrs[len(attrs)-1] != 0 {
		t.Errorf("a gatekeeper past MaxTravel is counted: %v", attrs)
	}
}

// TestBandLineCounts holds that the leader's band line carries the counts of what
// the pick's scan saw: a spot of its band that fails only its lowest member is
// counted against the member, though claimOwn takes it as one of the leader's own
// level right after.
func TestBandLineCounts(t *testing.T) {
	spots := []datapack.Spot{farmSpot("own", 2500, 19, 22)}
	s := leader(t, splitNav(t), botclient.NewSpotRegistry(spots, 1), 20, 28)
	s.Hooks().MemberDie = func(*datapack.Spot, int) (float64, bool) { return 1, true }
	s.visit.fights = &fightMemo{now: at(0), odds: map[*datapack.Spot]spotOdds{s.spotAt(0): {margin: 3, kill: 10, die: 100, ok: true}}}
	buf := logTo(s)
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 0 {
		t.Fatalf("farms %+v, want its own level's spot\n%s", f, buf)
	}
	line := ""
	for l := range strings.Lines(buf.String()) {
		if strings.Contains(l, "no spot of its band") {
			line = l
		}
	}
	for _, want := range []string{"band_spots=1 ", "held=0 ", "member=1 ", "model=0 "} {
		if !strings.Contains(line, want) {
			t.Errorf("line lacks %q: %q\n%s", want, line, buf)
		}
	}
}

// TestBandLineModelOnlyForAWrittenLine holds that the far spots are put through
// the model only for a line the logger writes: the line of a leader that claims
// a spot of its own level comes out at DEBUG, which the bots do not log.
func TestBandLineModelOnlyForAWrittenLine(t *testing.T) {
	for _, tt := range []struct {
		level slog.Level
		asked bool
	}{{slog.LevelInfo, false}, {slog.LevelDebug, true}} {
		spots := []datapack.Spot{farmSpot("own", 2500, 19, 22), farmSpot("far", 60000, 19, 22)}
		s := leader(t, splitNav(t), botclient.NewSpotRegistry(spots, 1), 20, 28)
		var asked []string
		s.Hooks().MemberDie = func(sp *datapack.Spot, _ int) (float64, bool) {
			asked = append(asked, sp.Maker)
			// The lowest member lasts only the far spot.
			if sp.Maker == "far" {
				return 100, true
			}
			return 1, true
		}
		odds := spotOdds{margin: 3, kill: 10, die: 100, ok: true}
		s.visit.fights = &fightMemo{now: at(0), odds: map[*datapack.Spot]spotOdds{s.spotAt(0): odds, s.spotAt(1): odds}}
		var buf bytes.Buffer
		s.log = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: tt.level}))
		s.pickSpot(at(0))
		if f := s.Farm(); !f.Held || f.Spot != 0 {
			t.Fatalf("%v: farms %+v, want its own level's spot\n%s", tt.level, f, &buf)
		}
		if got := slices.Contains(asked, "far"); got != tt.asked {
			t.Errorf("%v: the model was asked about the far spot: %v, want %v (%v)\n%s", tt.level, got, tt.asked, asked, &buf)
		}
		if got := strings.Contains(buf.String(), "far_fit=1 "); got != tt.asked {
			t.Errorf("%v: line with far_fit=1 written: %v, want %v\n%s", tt.level, got, tt.asked, &buf)
		}
	}
}

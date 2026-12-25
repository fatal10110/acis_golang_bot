package spots

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// deadly writes the record of a spot the fleet died at: 12 bots, 12 stays, no
// kill, at the bots' level 20 within the minute before at(0).
func deadly(reg *botclient.SpotRegistry, spot int) {
	for i := range 12 {
		reg.NoteDeath(spot, 20, int32(100+i), 16019, false, at(-time.Minute))
		reg.NoteStay(spot, 20, int32(100+i), 0, at(-time.Minute))
	}
}

func fleetSpots() []datapack.Spot {
	return []datapack.Spot{farmSpot("far", 5000, 18, 22), farmSpot("near", 2500, 18, 22)}
}

// TestFleetBarPick holds that the fleet's record bars a spot to the claims of
// a bot: the near spot it would claim is passed over for the far one, and
// every fit of the claim honours it.
func TestFleetBarPick(t *testing.T) {
	for _, tt := range []struct {
		name   string
		record bool
		want   int
	}{{"no record: the near spot", false, 1}, {"a deadly near spot: the far one", true, 0}} {
		t.Run(tt.name, func(t *testing.T) {
			reg := botclient.NewSpotRegistry(fleetSpots(), 1)
			if tt.record {
				deadly(reg, 1)
			}
			s := claimer(t, splitNav(t), reg, 20)
			s.pickSpot(at(0))
			if f := s.Farm(); !f.Held || f.Spot != tt.want {
				t.Errorf("farms %+v, want spot %d", f, tt.want)
			}
			near := s.Spot(1)
			if tt.record {
				for name, fit := range map[string]bool{
					"Fits": s.Fits(near, at(0)), "FitsBand": s.FitsBand(near, 20, 20, at(0)), "StarterFits": s.StarterFits(near, at(0)),
				} {
					if fit {
						t.Errorf("%s passes the barred spot", name)
					}
				}
			}
		})
	}
}

// TestFleetBarYields holds that the bar never leaves a bot with no spot where it has
// one today: the deadly spot is the only one the bot can have, whatever the map
// holds elsewhere (a spot that fits it but lies across a wall, 900,000 units away or
// is avoided), so it claims the barred spot anyway and says so once a spot; with a
// spot it can have besides, it claims that one and the bar is the line it is.
func TestFleetBarYields(t *testing.T) {
	for _, tt := range []struct {
		name  string
		other *datapack.Spot
		avoid bool
		want  int
		line  string
	}{
		{"no other spot", nil, false, 1, "fleet bar yields"},
		{"another SCC", spotAt("beyond", 10500, 18, 22), false, 1, "fleet bar yields"},
		{"900,000 away", spotAt("distant", 900000, 18, 22), false, 1, "fleet bar yields"},
		{"avoided", spotAt("avoided", 5000, 18, 22), true, 1, "fleet bar yields"},
		{"a free spot in reach", spotAt("free", 5000, 18, 22), false, 0, `via=pick`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			spots := []datapack.Spot{farmSpot("near", 2500, 18, 22)}
			if tt.other != nil {
				spots = append(spots, *tt.other)
			}
			reg := botclient.NewSpotRegistry(spots, 1)
			deadly(reg, 0)
			var buf bytes.Buffer
			s := claimer(t, splitNav(t), reg, 20)
			s.log = slog.New(slog.NewTextHandler(&buf, nil))
			if tt.avoid {
				s.visit.avoid.Set(1, at(time.Hour))
			}
			s.pickSpot(at(0))
			if f := s.Farm(); !f.Held || f.Spot != 0 && tt.want == 1 || f.Spot != 1 && tt.want == 0 {
				t.Fatalf("farms %+v, want the %s spot", f, map[int]string{1: "barred", 0: "free"}[tt.want])
			}
			out := buf.String()
			if !strings.Contains(out, tt.line) || strings.Contains(out, "no spot:") || strings.Count(out, "spot=near") != 1 {
				t.Errorf("log lacks %q once for the barred spot, or says no spot:\n%s", tt.line, out)
			}
			// A second bot, a second pick: the line is not written again.
			other := claimer(t, splitNav(t), reg, 20)
			other.log = s.log
			other.pickSpot(at(time.Second))
			if n := strings.Count(buf.String(), tt.line); n != 1 {
				t.Errorf("%d lines with %q, want 1:\n%s", n, tt.line, buf.String())
			}
		})
	}
}

// TestFleetBarTrip holds that a bot the pick sends on a trip is not given the barred
// spot back by the yield: it has somewhere to go, and the record keeps the spot from
// it.
func TestFleetBarTrip(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("near", 2500, 18, 22)}, 1)
	deadly(reg, 0)
	var buf bytes.Buffer
	s := claimer(t, splitNav(t), reg, 20)
	s.log = slog.New(slog.NewTextHandler(&buf, nil))
	var planned int
	s.Hooks().PlanTrip = func(walk.NavPoint, time.Time, bool) { planned++ }
	s.Hooks().TripActive = func() bool { return planned > 0 }
	s.pickSpot(at(0))
	if s.Farm().Held || planned != 1 {
		t.Errorf("farms %+v, trips planned %d: want the trip and no spot", s.Farm(), planned)
	}
	if out := buf.String(); strings.Contains(out, "yields") || strings.Count(out, "via=pick") != 1 {
		t.Errorf("want the bar named once and no yield:\n%s", out)
	}
}

// TestFleetBarDemandYields holds that a refusal that comes through DeathBars, the
// market's check of a demand hunt's spot, lets the bar yield like any other: the only
// spot the bot can hunt at is barred, nothing else is to be had, and the second run,
// with the bar off, claims the hunt's spot as it does today. The spot is above the
// bot's level, so no fit of the pick asks the bar about it: only the hook does.
func TestFleetBarDemandYields(t *testing.T) {
	for _, tt := range []struct {
		name   string
		record bool
		bars   int
	}{{"no record", false, 0}, {"a deadly hunt spot", true, 1}} {
		t.Run(tt.name, func(t *testing.T) {
			reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("hunt", 2500, 40, 45)}, 1)
			if tt.record {
				deadly(reg, 0)
			}
			var buf bytes.Buffer
			s := claimer(t, splitNav(t), reg, 20)
			s.log = slog.New(slog.NewTextHandler(&buf, nil))
			asked := 0
			s.Hooks().DemandCands = func(_ walk.NavPoint, now time.Time) []Cand {
				asked++
				if s.DeathBars(s.Spot(0), now) {
					return nil
				}
				return []Cand{{I: 0, D: 1500, Line: 1500, At: Point{X: 2500, Y: 2000}}}
			}
			s.Hooks().ClaimWantsAt = func(int, bool, time.Time) bool { return true }
			s.pickSpot(at(0))
			if f := s.Farm(); !f.Held || f.Spot != 0 {
				t.Fatalf("farms %+v after %d asks, want the hunt's spot", f, asked)
			}
			out := buf.String()
			if got := strings.Count(out, "via=demand"); got != tt.bars || strings.Count(out, "fleet bar yields") != tt.bars {
				t.Errorf("%d demand lines and %d yields, want %d of each:\n%s", got, strings.Count(out, "fleet bar yields"), tt.bars, out)
			}
		})
	}
}

func spotAt(name string, x int32, min, max int) *datapack.Spot {
	sp := farmSpot(name, x, min, max)
	return &sp
}

// TestFleetBarEarn holds that a bot with a death penalty whose breaker is not
// broken (the one that has just died) is not sent back to a spot the fleet died at:
// the earning mode's orders drop it, and keep it for a bot the record does not bar.
func TestFleetBarEarn(t *testing.T) {
	reg := botclient.NewSpotRegistry(fleetSpots(), 1)
	deadly(reg, 1)
	s := claimer(t, splitNav(t), reg, 20)
	cands := []Cand{{I: 0, D: 5000}, {I: 1, D: 2500}}
	_, low := s.EarnOrder(cands, at(0))
	if slices.Contains(low, 1) || !slices.Contains(low, 0) {
		t.Errorf("EarnOrder low = %v, want the far spot only", low)
	}
	// Outside the band of the dead the record bars nothing.
	free := claimer(t, splitNav(t), reg, 30)
	free.w.Self.Level = 30
	if _, low := free.EarnOrder(cands, at(0)); !slices.Contains(low, 1) {
		t.Errorf("EarnOrder low = %v for a level 30 bot, want both", low)
	}
}

// TestFleetBarHeld holds that the bar never takes a claim from its holder, and
// bars the spot to the others.
func TestFleetBarHeld(t *testing.T) {
	reg := botclient.NewSpotRegistry(fleetSpots(), 1)
	holder := claimer(t, splitNav(t), reg, 20)
	holder.pickSpot(at(0))
	if f := holder.Farm(); !f.Held || f.Spot != 1 {
		t.Fatalf("farms %+v, want the near spot", f)
	}
	deadly(reg, 1)
	other := claimer(t, splitNav(t), reg, 20)
	near := holder.Spot(1)
	if !holder.Fits(near, at(0)) {
		t.Error("the record took the holder's own spot from it")
	}
	if other.Fits(near, at(0)) {
		t.Error("another bot's fit passes the barred spot")
	}
}

// TestFleetBarDemand holds that a demand hunt or a drive to a barred spot is
// barred and says so once the spot (DeathBars is the market's read), while
// another spot fits.
func TestFleetBarDemand(t *testing.T) {
	reg := botclient.NewSpotRegistry(fleetSpots(), 1)
	deadly(reg, 1)
	var buf bytes.Buffer
	s := claimer(t, splitNav(t), reg, 20)
	s.log = slog.New(slog.NewTextHandler(&buf, nil))
	near, far := s.Spot(1), s.Spot(0)
	for range 3 {
		if !s.DeathBars(near, at(0)) || s.DeathBars(far, at(0)) {
			t.Fatal("DeathBars: the deadly spot is not barred, or the other one is")
		}
	}
	if n := strings.Count(buf.String(), "via=demand"); n != 1 || !strings.Contains(buf.String(), "spot=near") {
		t.Errorf("%d demand lines, want 1 naming the spot:\n%s", n, buf.String())
	}
}

// TestFleetBarLevel holds that a bot outside the band of the dead is not barred.
func TestFleetBarLevel(t *testing.T) {
	reg := botclient.NewSpotRegistry(fleetSpots(), 1)
	deadly(reg, 1)
	s := claimer(t, splitNav(t), reg, 27)
	s.w.Self.Level = 27
	if s.deathBars(s.Spot(1), at(0)) {
		t.Error("a level 27 bot is barred by the deaths of level 20s")
	}
}

// TestNoteDeath holds that the record takes the deaths of a bot that holds a
// spot's claim or farms beside one, the way there included, and no other.
func TestNoteDeath(t *testing.T) {
	reg := botclient.NewSpotRegistry(fleetSpots(), 1)
	s := claimer(t, splitNav(t), reg, 20)
	deaths := func() int {
		return reg.FleetBar(s.Spot(1), 20, false, at(time.Second)).Deaths + reg.FleetBar(s.Spot(0), 20, false, at(time.Second)).Deaths
	}
	s.NoteDeath(16019, at(0))
	if deaths() != 0 {
		t.Fatal("a death of a bot with no claim is in the record")
	}
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Arrived || f.Spot != 1 {
		t.Fatalf("farms %+v, want the near spot held and not arrived", f)
	}
	s.NoteDeath(16019, at(0))
	if deaths() != 1 {
		t.Errorf("%d deaths, want the one on the way to the spot", deaths())
	}
	var off *Spots
	off.NoteDeath(1, at(0))
}

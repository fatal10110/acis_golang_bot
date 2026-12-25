package spots

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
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
// one: the only spot that fits is barred and the bot claims it anyway, and says so
// once a spot.
func TestFleetBarYields(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("only", 2500, 18, 22)}, 1)
	deadly(reg, 0)
	var buf bytes.Buffer
	s := claimer(t, splitNav(t), reg, 20)
	s.log = slog.New(slog.NewTextHandler(&buf, nil))
	s.pickSpot(at(0))
	if f := s.Farm(); !f.Held || f.Spot != 0 {
		t.Fatalf("farms %+v, want the barred spot: no other fits", f)
	}
	if s.fitsNone(at(0)) {
		t.Error("fitsNone: the bar left the bot no spot")
	}
	// A second bot, a second pick: the line is not written again.
	other := claimer(t, splitNav(t), reg, 20)
	other.log = s.log
	other.pickSpot(at(time.Second))
	if n := strings.Count(buf.String(), "fleet bar yields"); n != 1 {
		t.Errorf("%d yield lines, want 1:\n%s", n, buf.String())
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

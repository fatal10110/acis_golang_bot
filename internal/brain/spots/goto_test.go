package spots

import (
	"errors"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestGoTo holds the order to a spot to the present goToSpot: the spot is
// claimed and held with weight 1 at its walkable centre, the one held before
// goes back, a spot already held is no change, and a refusal changes nothing.
func TestGoTo(t *testing.T) {
	reg := botclient.NewSpotRegistry([]datapack.Spot{farmSpot("far", 5000, 18, 22), farmSpot("near", 2500, 18, 22)}, 1)
	s := claimer(t, splitNav(t), reg, 20)
	other := claimer(t, splitNav(t), reg, 20)

	for _, tt := range []struct {
		name  string
		bot   *Spots
		spot  string
		want  error
		moved bool
		held  bool
		idx   int
	}{
		{"an unknown spot", s, "nowhere", botclient.ErrUnknownSpot, false, false, 0},
		{"a known spot, in any case", s, "NEAR", nil, true, true, 1},
		{"the spot held again", s, "near", nil, false, true, 1},
		{"another spot gives the first back", s, "far", nil, true, true, 0},
		{"another bot takes the first", other, "near", nil, true, true, 1},
		{"a spot another bot holds is full", s, "near", botclient.ErrSpotFull, false, true, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			moved, err := tt.bot.GoTo(tt.spot, t0)
			if !errors.Is(err, tt.want) || moved != tt.moved {
				t.Fatalf("GoTo(%q) = %v, %v; want %v, %v", tt.spot, moved, err, tt.moved, tt.want)
			}
			f := tt.bot.Farm()
			if f.Held != tt.held || (tt.held && (f.Spot != tt.idx || f.Weight != 1 || f.At.X == 0)) {
				t.Errorf("farm = %+v, want held %t spot %d with weight 1 at its centre", f, tt.held, tt.idx)
			}
		})
	}
	if reg.Held(0) != 1 || reg.Held(1) != 1 {
		t.Errorf("registry holds %d and %d, want one each", reg.Held(0), reg.Held(1))
	}
	s.Leave()
	other.Leave()
	if reg.Held(0)+reg.Held(1) != 0 {
		t.Error("Leave left a claim")
	}
}

// TestGoToNoRegistry holds the refusal of a bot with no spot registry.
func TestGoToNoRegistry(t *testing.T) {
	s := claimer(t, splitNav(t), nil, 20)
	if _, err := s.GoTo("near", t0); !errors.Is(err, botclient.ErrNoSpots) {
		t.Errorf("GoTo with no registry = %v, want %v", err, botclient.ErrNoSpots)
	}
}

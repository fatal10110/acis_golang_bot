package botclient_test

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Features: spots, idle.
//
// A hunter that walked to its spot drifts around the spot, not around the
// point it logged in at: the arrival moves the idle drift's anchor.
func TestSpecIdleDriftAtSpot(t *testing.T) {
	const radius = 800
	spot := botclient.Point{X: 3000}
	cfg := hunterConfig(t)
	cfg.Nav = flatNav(t, botclient.Point{}, spot)
	cfg.Persona.IdleChance = 1
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: "s", Center: datapack.Point{X: spot.X}, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}}, 1)
	s := newSpec(t, cfg)
	s.skipsUndecoded = true
	s.enter(hunter())
	drifts := 0
	for _, f := range s.timedWalking(8 * time.Minute) {
		m, ok := f.p.(botwire.ClientMoveBackwardToLocation)
		if !ok || f.rule != "idle" {
			continue
		}
		drifts++
		if d := math.Hypot(float64(m.To.X-spot.X), float64(m.To.Y-spot.Y)); d > radius {
			t.Fatalf("idle drift to %v, %.0f from the spot, want within %d", m.To, d, radius)
		}
	}
	if drifts == 0 {
		t.Fatal("no idle drift")
	}
}

package trip

import (
	"os"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestShippedDayNightHalves holds why two readings take no half of the day (#1642,
// docs/new-brain/day-night-spots.md): on the shipped datapack no range of levels is fitted
// by spots of one half alone (spots' FitBand asks whether any spot fits one), and no travel
// map point has a spot of a level in reach in one half alone (FarmsNear, WayBack). A
// datapack that breaks either needs the half read there.
func TestShippedDayNightHalves(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := datapack.Load(dir)
	if err != nil {
		t.Fatalf("Load(%s): %v", dir, err)
	}
	spots, p := dp.Spots(), botclient.DefaultPersona().Spots
	// halves is whether a spot of fit is on by day and by night, among.
	halves := func(among []*datapack.Spot, fit func(*datapack.Spot) bool) (day, night bool) {
		for _, s := range among {
			if day && night {
				break
			}
			if fit(s) {
				day = day || s.Half != datapack.NightOnly
				night = night || s.Half != datapack.DayOnly
			}
		}
		return day, night
	}
	var all []*datapack.Spot
	for i := range spots {
		if spots[i].Event == "" {
			all = append(all, &spots[i])
		}
	}
	const top = 85
	for lo := 1; lo <= top; lo++ {
		for hi := lo; hi <= top; hi++ {
			if day, night := halves(all, func(s *datapack.Spot) bool { return p.FitsBand(s, lo, hi) }); day != night {
				t.Errorf("levels %d-%d: fitted by day %v, by night %v", lo, hi, day, night)
			}
		}
	}

	m := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	points := m.Towns()
	for i := range m.Gatekeepers() {
		g := m.Gate(i)
		points = append(points, g.At())
		for _, d := range g.Dests() {
			points = append(points, d.At())
		}
	}
	far := int64(max(p.MaxTravel, p.Wander))
	for _, at := range points {
		var near []*datapack.Spot
		for i := range spots {
			if horizontal2(at, Point{X: spots[i].Center.X, Y: spots[i].Center.Y}) <= far*far {
				near = append(near, &spots[i])
			}
		}
		for level := 1; level <= top; level++ {
			if day, night := halves(near, func(s *datapack.Spot) bool { return p.Fits(s, level) }); day != night {
				t.Errorf("point %+v level %d: farms by day %v, by night %v", at, level, day, night)
			}
		}
	}
	t.Logf("spots=%d travel points=%d", len(spots), len(points))
}

package botclient

import (
	"sync"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/door"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// shutNavs holds FixtureShutNav's two builds: a door table closes its door
// in the engine it is built on, so each state has its own.
var (
	shutNavsMu sync.Mutex
	shutNavs   = map[bool]*Nav{}
)

// FixtureShutNav is navigation over flat ground with a walled room at the
// world origin, about 640 units a side, whose only way out, east, is a door,
// open or closed as told. The builds are shared: a spec only reads one.
func FixtureShutNav(tb testing.TB, open bool) *Nav {
	tb.Helper()
	shutNavsMu.Lock()
	defer shutNavsMu.Unlock()
	if shutNavs[open] == nil {
		shutNavs[open] = buildShutNav(tb, open)
	}
	return shutNavs[open]
}

// buildShutNav is one build of FixtureShutNav, the caller's own.
func buildShutNav(tb testing.TB, open bool) *Nav {
	tb.Helper()
	ter := &geotest.Terrain{}
	ter.Raise(40, 4, 40, 40, geotest.Wall).Raise(0, 40, 40, 40, geotest.Wall)
	n, err := buildTestNav(ter, navWindow(0, 0, 1, 0))
	if err != nil {
		tb.Fatal(err)
	}
	doors, err := door.NewTable([]*door.Template{roomDoorAt(41, 40, 0, 3, open)})
	if err != nil {
		tb.Fatal(err)
	}
	n.Doors = NewDoorTable(n.Engine, doors, discardLog())
	return n
}

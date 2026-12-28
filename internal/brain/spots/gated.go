package spots

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"

	"github.com/fatal10110/acis_golang/shared/model/door"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geodata"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// The check's planner is sized as a walker's: the server's step, the collision
// height of a bot that reported none and the walker's node budget.
const (
	gatedStep   = 36 // a run speed of 180 over one movement step of 200 ms
	gatedHeight = 23
	gatedBudget = 400000
	// gatedMargin is how far past the siege zone's bounds a walk has left it.
	gatedMargin = 256
)

// MarkGated sets datapack.Spot.Gated on each spot of list behind the siege
// gates of its residence (#1633, #1539): its centre lies in a siege zone, a
// walk from there leaves the zone with the residence's gates open (the
// residence's <gates> in clanHalls.xml and castles.xml, the doors of
// doors.xml), and none does with them as the server spawns them, closed. The
// server opens them for the siege alone, and a bot does not fight a clan
// hall's siege; yet the walk's route drops in over a wall (docs/navigation.md,
// "Spots behind siege gates"), so the claim's route question answers yes.
//
// A walk that cannot be judged (the search ran out of its budget, or none
// leaves with the gates open either) marks nothing. It opens the gates in the
// shared engine and closes them again, so it must run before any bot walks:
// cmd/bots calls it at start. A nil n marks nothing.
func MarkGated(list []datapack.Spot, zones []datapack.Zone, xmlDir string, n *botclient.Nav, log *slog.Logger) error {
	if n == nil {
		return nil
	}
	gates, err := datapack.LoadResidenceGates(xmlDir)
	if err != nil {
		return err
	}
	if len(gates) == 0 {
		log.Warn("spots: the datapack lists no residence gates, no spot is behind them", "dir", xmlDir)
		return nil
	}
	doors, err := geodata.LoadDoors(filepath.Join(xmlDir, "doors.xml"), log)
	if err != nil {
		return fmt.Errorf("spots: gated spots: %w", err)
	}
	markGated(list, zones, gates, doors.All(), n, log)
	return nil
}

// markGated is MarkGated over the loaded gates and doors.
func markGated(list []datapack.Spot, zones []datapack.Zone, gates map[int][]string, doors []*door.Template, n *botclient.Nav, log *slog.Logger) {
	p := nav.Planner{Engine: n.Engine, Water: n.Water, Budget: gatedBudget, CollisionHeight: gatedHeight, Lmax: gatedStep}
	if n.Hier != nil {
		p = n.Hier.Planner(p)
	}
	marked := 0
	for i := range list {
		sp := &list[i]
		z, ok := datapack.FindZone(zones, sp.Center.X, sp.Center.Y, sp.Z)
		if !ok {
			continue
		}
		shut := closedGates(gates[z.ResidenceID], doors)
		if len(shut) == 0 {
			continue
		}
		from := location.Location{X: int(sp.Center.X), Y: int(sp.Center.Y), Z: int(sp.Z)}
		out := outside(z.Ring)
		_, closedErr := p.RouteToNearest(from, out)
		if !errors.Is(closedErr, nav.ErrUnreachable) {
			continue
		}
		for _, id := range shut {
			n.Doors.Set(id, false)
		}
		_, openErr := p.RouteToNearest(from, out)
		for _, id := range shut {
			n.Doors.Set(id, true)
		}
		if openErr != nil {
			log.Debug("spots: no walk leaves a spot in a siege zone, gates open or closed", "maker", sp.Maker, "residence", z.ResidenceID, "err", openErr)
			continue
		}
		sp.Gated = z.ResidenceID
		marked++
		log.Info("spots: behind siege gates, not farmed", "maker", sp.Maker, "residence", z.ResidenceID)
	}
	log.Info("spots behind siege gates", "spots", marked)
}

// closedGates are the ids of the doors named names that the server spawns
// closed.
func closedGates(names []string, doors []*door.Template) []int {
	var ids []int
	for _, d := range doors {
		if !d.Opened && slices.Contains(names, d.Name) {
			ids = append(ids, d.ID)
		}
	}
	return ids
}

// outside accepts a cell past the bounds of ring by gatedMargin.
func outside(ring []location.Point) func(nav.Cell) bool {
	lo, hi := ring[0], ring[0]
	for _, p := range ring[1:] {
		lo.X, lo.Y = min(lo.X, p.X), min(lo.Y, p.Y)
		hi.X, hi.Y = max(hi.X, p.X), max(hi.Y, p.Y)
	}
	return func(c nav.Cell) bool {
		w := c.World()
		return w.X < lo.X-gatedMargin || w.X > hi.X+gatedMargin || w.Y < lo.Y-gatedMargin || w.Y > hi.Y+gatedMargin
	}
}

package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The workshop stock and board specs' seam (spec_workshop_more_test.go): the
// names of what the stock request moves.

// WorkshopStone is a stone no recipe of WorkshopTravel takes.
const WorkshopStone = wsStone

// WorkshopTownTravel is WorkshopTravel with its keeper spawned 300 east of the
// origin and a gatekeeper at (400, 0), the town a supply trip on foot ends
// within reach of (the town of MarketChainTownTravel).
func WorkshopTownTravel() *TravelMap {
	m := WorkshopTravel(&Point{X: 300})
	m.gatekeepers = []Gatekeeper{{npcID: townGK, at: Point{X: 400}}}
	m.restarts = regionMap(0)
	return m
}

// WorkshopSpotX is the x of the spot of WorkshopSpots, out of the town the
// gatekeeper of WorkshopTownTravel is at (StoreTownRadius).
const WorkshopSpotX = 5000

// WorkshopSpots is a spot of level 13 to 17 at WorkshopSpotX, the farm of a
// workshop of level 15 on its hunting spell.
func WorkshopSpots() *SpotRegistry {
	return NewSpotRegistry([]datapack.Spot{testSpot("workshop", WorkshopSpotX, 0, 13, 17, 9)}, 1)
}

// AddWorkshopKeeper spawns a keeper of the private warehouse at at on m.
func AddWorkshopKeeper(m *TravelMap, at Point) {
	m.keepers, m.spawns = map[int32]bool{keeperNPC: true}, map[int32][]Point{keeperNPC: {at}}
}

// RosterRead is a workshop's roster entry on the board as a spec reads it: its
// town, Create Item level, the recipes of its book and the scrolls it buys on
// no sale.
type RosterRead struct {
	Town       int
	CreateItem int32
	Book, Skip []int32
}

// BoardRosterOf is workshop owner's roster entry on r at now, false for none.
func BoardRosterOf(r *StoreRegistry, owner int32, now time.Time) (RosterRead, bool) {
	v, _ := r.Snapshot(0, now)
	for _, e := range v.Roster() {
		if e.owner == owner {
			return RosterRead{Town: e.town, CreateItem: e.createItem, Book: e.book, Skip: e.skip}, true
		}
	}
	return RosterRead{}, false
}

// BoardStockOf is the craft stock owner's workshop keeps on r, by item; nil for
// none.
func BoardStockOf(r *StoreRegistry, owner int32) map[int32]int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out map[int32]int64
	for _, c := range r.board.stock[owner] {
		if out == nil {
			out = make(map[int32]int64)
		}
		out[c.item] = c.count
	}
	return out
}

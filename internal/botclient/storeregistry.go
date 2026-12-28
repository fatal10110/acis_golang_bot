package botclient

import (
	"math"
	"sync"
	"sync/atomic"
)

// StoreTownRadius is how far from its town's centre a bot store opens: a
// town is the spawn of a gatekeeper (TravelMap.Towns), and the gatekeepers
// of one town within it are one town. The server needs no town zone for a
// store (jail is its only no-store zone).
const StoreTownRadius = 3000

// StoreRegistry is the bot stores of a process and its market board
// (docs/crafter-market.md section 6): in which town each store stands and
// where, the listings of the open stores, the customers' demand and the
// recipe hand-overs (marketboard.go). Every bot of the process shares one.
// The towns and the ledger index are read-only after NewStoreRegistry; mu
// owns the rest, the limits (SetLimits) too. It starts no goroutine and
// sends nothing: its callers hold no lock of it across a send. Its demand
// ledger (ledger.go) is built by the goroutine the cmd/bots wiring runs
// (RunLedger) and published through ledger: a reader loads it and never
// changes it.
type StoreRegistry struct {
	towns []Point
	index *ledgerIndex
	// ledger is the latest demand ledger, nil before the first build.
	ledger atomic.Pointer[Ledger]

	mu      sync.Mutex
	perTown int
	spacing int32

	stores map[int]storePlace
	nextID int
	board  marketBoard
	// tally is the C-grade scrolls' hunt tally (scrollhunt.go): its names
	// are read-only, the rest is mu's.
	tally scrollTally
	// drive is the recipe drive's board and the scrolls held (surface_drive.go).
	drive driveBoard
	// forgets are the recipes workshops are deleting from their books, by owner, mu's
	// (surface_forget.go).
	forgets map[int32]forgetHold
}

// storePlace is where a bot store stands, and in which town; workshop
// marks a workshop's (roomLocked).
type storePlace struct {
	town     int
	at       Point
	workshop bool
}

// NewStoreRegistry returns a registry of stores in towns (TravelMap.Towns),
// at most perTown in each and none within spacing of another, whose demand
// ledger follows items to their sources on travel (recipes, drops, prices,
// spawned merchants' wares, gear and sets); a nil travel follows none.
func NewStoreRegistry(towns []Point, travel *TravelMap, perTown int, spacing int32) *StoreRegistry {
	return &StoreRegistry{
		towns: towns, index: newLedgerIndex(travel), perTown: perTown, spacing: spacing, stores: make(map[int]storePlace), board: newMarketBoard(), tally: newScrollTally(travel),
	}
}

// SetLimits sets the most stores a town holds and the least distance
// between two, for the stores opened from now on: lowering either closes no
// store open.
func (r *StoreRegistry) SetLimits(perTown int, spacing int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.perTown, r.spacing = perTown, spacing
}

// Limits returns the most stores a town holds and the least distance
// between two.
func (r *StoreRegistry) Limits() (int, int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.perTown, r.spacing
}

// Towns is the number of towns.
func (r *StoreRegistry) Towns() int { return len(r.towns) }

// Open is the number of bot stores open or opening.
func (r *StoreRegistry) Open() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.stores)
}

// TownPoint is where town i stands (the i-th of the towns the registry
// was made with, i below Towns).
func (r *StoreRegistry) TownPoint(i int) Point { return r.towns[i] }

// Town is the town at is in: the nearest one within storeTownRadius.
func (r *StoreRegistry) Town(at Point) (int, bool) {
	best, bestDist := 0, math.Inf(1)
	for i, t := range r.towns {
		if d := Dist2D(at, t); d <= StoreTownRadius && d < bestDist {
			best, bestDist = i, d
		}
	}
	return best, !math.IsInf(bestDist, 1)
}

// roomLocked reports the town a store at at would stand in, and whether it
// may: in a town with fewer than perTown stores, none within spacing. With
// perTown 2 or more one place of each town is a workshop's
// (docs/crafter-market.md, Q10): a store that is not a workshop's takes
// it only while a workshop holds another place of the town, so merchant
// loot stores cannot starve the workshops. r.mu must be held.
func (r *StoreRegistry) roomLocked(at Point, workshop bool) (int, bool) {
	town, ok := r.Town(at)
	if !ok {
		return 0, false
	}
	n, workshops := 0, 0
	for _, s := range r.stores {
		if s.town == town {
			n++
			if s.workshop {
				workshops++
			}
		}
		if Dist2D(at, s.at) < float64(r.spacing) {
			return 0, false
		}
	}
	if !workshop && r.perTown >= 2 && workshops == 0 {
		n++
	}
	return town, n < r.perTown
}

// HasRoom reports whether a store, a workshop's or not, may open at at.
func (r *StoreRegistry) HasRoom(at Point, workshop bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.roomLocked(at, workshop)
	return ok
}

// Claim takes the place of a store, a workshop's or not, at at and reports
// its claim id; none when it may not open there.
func (r *StoreRegistry) Claim(at Point, workshop bool) (int, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	town, ok := r.roomLocked(at, workshop)
	if !ok {
		return 0, false
	}
	r.nextID++
	r.stores[r.nextID] = storePlace{town: town, at: at, workshop: workshop}
	return r.nextID, true
}

// Release gives back the place claim took, and drops its listing.
func (r *StoreRegistry) Release(id int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.stores, id)
	r.unlistLocked(id)
}

// Dist2D is the horizontal distance between a and b.
func Dist2D(a, b Point) float64 {
	return math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y))
}

// Towns are the towns of the map for a store registry: the gatekeepers'
// spawns, those within storeTownRadius of an earlier one merged into it.
func (m *TravelMap) Towns() []Point {
	var towns []Point
	for _, g := range m.gatekeepers {
		merged := false
		for _, t := range towns {
			if Dist2D(g.at, t) <= StoreTownRadius {
				merged = true
				break
			}
		}
		if !merged {
			towns = append(towns, g.at)
		}
	}
	return towns
}

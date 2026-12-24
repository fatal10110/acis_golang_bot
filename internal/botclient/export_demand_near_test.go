package botclient

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The near-level demand's seam (spec_demand_near_test.go): a second scroll for the workshop
// to want, of a B grade product, spoiled by a monster the spots hold at the level a spec
// gives it, which no spec can build on its own (game data and the board's rows are
// unexported).

// The second want: the B grade soulshot's recipe scroll, and the monster that spoils it.
const (
	DemandScrollB       = dhScrollB
	DemandBMob          = dhBMob
	dhScrollB     int32 = 1805
	dhRecipeB     int32 = 21
	dhShotB       int32 = 1464
	dhBMob        int32 = 20495
)

// DemandNearTravel is DemandTravel with a second scroll, the recipe of a B soulshot at the
// same reference price as the first, spoiled by DemandBMob at the same chance.
func DemandNearTravel() *TravelMap {
	m := DemandTravel()
	m.recipes[dhRecipeB] = datapack.Recipe{
		ID: dhRecipeB, ScrollID: dhScrollB, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: dhShotB, Count: 156},
	}
	m.craftItems = indexCraftItems(m.recipes)
	m.grades[dhShotB] = 3
	m.prices[dhScrollB], m.prices[dhShotB] = 15_000, 1000
	m.drops = indexDrops(map[int32]datapack.NPC{
		dhTurek: dropsOf(datapack.DropKindSpoil, 100, dhScroll, 2.48, 1, 1),
		dhBMob:  dropsOf(datapack.DropKindSpoil, 100, dhScrollB, 2.48, 1, 1),
	})
	m.killValues[dhBMob] = 1
	return m
}

// DemandNearSpots are the band spot at x 1000 of toads of level band, the Turek spot at x
// 2000 (level 24) that spoils the first scroll, and, for a bLevel over 0, the spot at x 3000
// of DemandBMob of that level that spoils the second.
func DemandNearSpots(band, bLevel int) []datapack.Spot {
	out := []datapack.Spot{dhSpot("band", 1000, dhBandMob, band), dhSpot("turek", 2000, dhTurek, 24)}
	if bLevel > 0 {
		out = append(out, dhSpot("bmob", 3000, dhBMob, bLevel))
	}
	return out
}

// DemandNearBoard is a board over m whose workshop wants both scrolls, the first at ten times
// the demand price (a hunt of it at a tenth of its drops still outranks the second's, as the
// spots rank them today), its ledger built at now.
func DemandNearBoard(m *TravelMap, now time.Time) *StoreRegistry {
	r := DemandBoard(m)
	r.SetWants(dhWorkshop, []WantPiece{{item: dhScroll, units: 1, price: 10 * dhPrice}, {item: dhScrollB, units: 1, price: dhPrice}})
	BoardLedger(r, now)
	return r
}

package store

import (
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/crafting"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"testing"
)

// The sessions' fixture, the workshop's of the present brain (wsSword and the rest): a sword made
// of two ore (its recipe in the book, 40 MP), a helm made of three gems (30 MP), a shield whose
// recipe is level 5, and a stone no merchant prices.
const (
	swordT, helmT, shieldT       = int32(9101), int32(9102), int32(9103)
	oreT, gemT, stoneT           = int32(9111), int32(9112), int32(9113)
	swordRcp, helmRcp, shieldRcp = int32(9121), int32(9122), int32(9123)
	scrollT                      = int32(9131)
	skillCreateItem              = int32(172)
	crystalD, crystalC           = botclient.CrystalD, botclient.CrystalC
)

func workshopData(edit func(dp *datapack.Datapack)) *datapack.Datapack {
	dp := &datapack.Datapack{Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{}}
	dp.Recipes = map[int32]datapack.Recipe{
		swordRcp: {
			ID: swordRcp, ScrollID: scrollT, Level: 1, SuccessRate: 100, Dwarven: true, MPCost: 40,
			Materials: []datapack.Ingredient{{ItemID: oreT, Count: 2}}, Product: datapack.Ingredient{ItemID: swordT, Count: 1},
		},
		helmRcp: {
			ID: helmRcp, Level: 1, SuccessRate: 100, Dwarven: true, MPCost: 30,
			Materials: []datapack.Ingredient{{ItemID: gemT, Count: 3}}, Product: datapack.Ingredient{ItemID: helmT, Count: 1},
		},
		shieldRcp: {
			ID: shieldRcp, Level: 5, SuccessRate: 100, Dwarven: true, MPCost: 50,
			Materials: []datapack.Ingredient{{ItemID: oreT, Count: 9}}, Product: datapack.Ingredient{ItemID: shieldT, Count: 1},
		},
	}
	dp.Items = map[int32]datapack.Item{
		swordT:  {ID: swordT, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 50000},
		helmT:   {ID: helmT, Type: "Armor", BodyPart: "head", Price: 3000},
		shieldT: {ID: shieldT, Type: "Armor", BodyPart: "lhand", Price: 9000},
	}
	dp.Prices = map[int32]int32{swordT: 50000, helmT: 3000, shieldT: 9000, oreT: 300, gemT: 400, crystalD: 1000, crystalC: 3000}
	dp.Stackable = map[int32]bool{oreT: true, gemT: true, stoneT: true, crystalD: true, crystalC: true}
	if edit != nil {
		edit(dp)
	}
	return dp
}

var (
	ore1 = botclient.Item{ObjectID: 9501, TemplateID: oreT, Count: 1}
	gem1 = botclient.Item{ObjectID: 9502, TemplateID: gemT, Count: 1}
)

// srig is the store rig of a workshop: the Create Item skill, the sword and helm recipes in its
// dwarven book, the workshop's policy, and the sessions over stubs of what they read of the
// packages below the store.
type srig struct {
	*rig
	ss    *Sessions
	reads SessionReads

	gear    map[int32]int64
	keep    crafting.WorkshopKeep
	private botclient.WarehouseStatus
	board   *botclient.MarketView
	planned [2]int64
	hasPlan bool
	// own, short, buyGear and gearWork are the answers of the trade request, Crystal D's shortage
	// and crafting's two gear tests.
	own, short, gearWork bool
	buyGear              map[int32]bool
	refused              map[int32]bool
	scroll               map[int32][]int32
	released             map[int32]bool
	// stamped are the times the products were stamped at, marked the objects marked bought.
	stamped []time.Time
	marked  []int32
	// until is the end of the town spell the deadline is cut to, zero for none.
	until time.Time
}

// newSessionRig is a workshop in a store town carrying items, with the sessions wired to the
// store's hooks as the entry does. The books and keeps are the fixture's: both recipes learned.
func newSessionRig(t testing.TB, edit func(dp *datapack.Datapack), items ...botclient.Item) *srig {
	t.Helper()
	r := newRig(t, 0, items...)
	dp := workshopData(edit)
	r.cfg.Travel = botclient.NewTravelMap(dp, botclient.SupplyConfig{})
	r.cfg.Stores = botclient.NewStoreRegistry([]Point{{}}, nil, 5, 150)
	p := &r.cfg.Persona
	p.Features |= 1 << botclient.FeatureWorkshop
	p.Workshop = botclient.WorkshopPolicy{
		HuntMin: time.Hour, HuntMax: time.Hour, TownMin: time.Hour, TownMax: time.Hour, Reach: 8000,
		Title: "Workshop", FeePercent: 2, FeeMin: 100, MPIdle: 5 * time.Minute,
		BuyMarkupMin: 70, BuyMarkupMax: 70, ProductMarkupMin: 100, ProductMarkupMax: 100, Budget: 5000000,
	}
	p.Store.SessionMin, p.Store.SessionMax, p.Store.Retry = 10*time.Minute, 10*time.Minute, 5*time.Minute
	p.Gear.KeepAdena = 500
	r.w.Self.MP, r.w.Self.MaxMP = 300, 300
	r.w.Recipes = botclient.RecipeBook{Dwarven: []int32{swordRcp, helmRcp}, DwarvenKnown: true, CommonKnown: true}
	r.w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 1}
	s := &srig{rig: r, gear: map[int32]int64{swordT: 1, helmT: 1, shieldT: 1}, board: &botclient.MarketView{}}
	s.keep = crafting.WorkshopKeep{Materials: map[int32]bool{}, Products: map[int32]bool{swordT: true, helmT: true}, Crystals: map[int32]int64{}}
	s.reads = SessionReads{
		Gear:          func() map[int32]int64 { return s.gear },
		Keep:          func() crafting.WorkshopKeep { return s.keep },
		Scroll:        func(t int32) ([]int32, bool) { ids, ok := s.scroll[t]; return ids, ok },
		ScrollRefused: func(t int32) bool { return s.refused[t] },
		StampProducts: func(now time.Time) { s.stamped = append(s.stamped, now) },
		MarkBought:    func(id int32) { s.marked = append(s.marked, id) },
		TownDeadline: func(d time.Time) time.Time {
			if !s.until.IsZero() && (d.IsZero() || s.until.Before(d)) {
				return s.until
			}
			return d
		},
		Released:        func(it botclient.Item) bool { return s.released[it.ObjectID] },
		CrystalDShort:   func() bool { return s.short },
		BuyGear:         func(t, _ int32) bool { return s.buyGear[t] },
		GearWork:        func(int64) bool { return s.gearWork },
		Board:           func(time.Time) *botclient.MarketView { return s.board },
		PlannedCrystals: func() ([2]int64, bool) { return s.planned, s.hasPlan },
		Private:         func() botclient.WarehouseStatus { return s.private },
		Floor:           func() int64 { return int64(r.cfg.Persona.Gear.KeepAdena) },
		OwnTradeRequest: func(time.Time) bool { return s.own },
	}
	s.ss = NewSessions(r.s, s.reads)
	s.hook()
	return s
}

// hook sets the store's hooks to the sessions' as the entry's wire does.
func (s *srig) hook() {
	h, ss := s.rig.s.Hooks(), s.ss
	h.Start, h.Packets, h.Idle, h.Deadline = ss.Start, ss.Packets, ss.Idle, ss.Deadline
	h.Listed, h.Counted, h.Ended, h.Publish = ss.Listed, ss.Counted, ss.Ended, ss.Publish
}

// pick picks kind k at now as the workshop's town spell does, the next decision being the opening.
func (s *srig) pick(k Kind) {
	s.rig.s.Pick(k)
}

// openFrames takes the session picked to the manage request, then hands the manage list over and
// takes the title and the list frames (two for each, the title the first); it returns the frames of
// the opening in order.
func (s *srig) frames(now time.Time) []Action {
	var out []Action
	for range 3 {
		a, ok := s.decide(now)
		if !ok || a.Kind() == 0 {
			break
		}
		out = append(out, a)
	}
	return out
}

// snapshot takes the board's copy at t0 as the market's would, into the rig's board.
func (s *srig) snapshot() {
	v, _ := s.cfg.Stores.Snapshot(0, t0)
	s.board = &v
}

// claim posts a recipe hand-over of another bot that crafter claimed, and takes the board.
func (s *srig) claim(crafter, recipe int32) {
	id := s.cfg.Stores.PostHandover(77, recipe, 0, []int32{crafter}, 0, t0)
	s.cfg.Stores.ClaimHandover(id, crafter, 0, t0)
	s.snapshot()
}

// demand posts a customer's demand of item, whose recipe is recipe, and takes the board.
func (s *srig) demand(item, recipe int32) {
	var p botclient.DemandPiece
	p.SetItem(item)
	p.SetRecipe(recipe)
	p.SetUnits(1)
	s.cfg.Stores.SetDemand(78, []botclient.DemandPiece{p})
	s.snapshot()
}

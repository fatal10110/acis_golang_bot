package workshop

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// craftingRig is a rig whose workshop carries ore and runs its own cycle in the craft step.
func craftingRig(t *testing.T, spotted bool) *rig {
	t.Helper()
	r := newRig(t, stack(200, wsOre, 4))
	if spotted {
		r.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
		r.ws.towns = []Point{{X: 4300}}
		r.land()
	}
	r.ws.Rotate(t0)
	r.ws.step, r.ws.deadline = stepCraft, t0.Add(stepTimeout)
	if _, ok := r.ws.craftStep(at(time.Second)); !ok || !r.cr.Own() {
		t.Fatal("the craft step did not start the own cycle")
	}
	return r
}

// TestSpellChangeEndsTheCraft: each spell that begins, a town spell or the hunting spell after
// it, ends what the last left: the cycle goes back to idle, the request queued is dropped, the walk
// back is forgotten, and the new town spell's anchor is where the bot stands.
func TestSpellChangeEndsTheCraft(t *testing.T) {
	t.Run("the next town spell", func(t *testing.T) {
		r := craftingRig(t, false)
		r.ws.backBy = at(time.Minute)
		r.wh.Put(warehouse.SourceWorkshop, Request{Look: true})
		r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 777}}, t0)
		end := r.ws.until
		if !r.ws.Rotate(end) {
			t.Fatal("no next town spell")
		}
		if r.cr.Own() || !r.ws.backBy.IsZero() || r.wh.Queued(warehouse.SourceWorkshop) || r.ws.anchor.X != 777 || r.ws.step != stepLook {
			t.Fatalf("own %v backBy %v queued %v anchor %v step %d, want a town spell begun from the look at X 777 with nothing left",
				r.cr.Own(), r.ws.backBy, r.wh.Queued(warehouse.SourceWorkshop), r.ws.anchor, r.ws.step)
		}
	})
	t.Run("the hunting spell", func(t *testing.T) {
		r := craftingRig(t, true)
		if r.ws.Rotate(r.ws.until) || r.ws.town || r.cr.Own() || r.wh.Queued(warehouse.SourceWorkshop) {
			t.Fatalf("town %v own %v, want the hunting spell and the cycle idle", r.ws.town, r.cr.Own())
		}
	})
}

// TestTownSpellLeavesTheSpot: a town spell frees the spot the bot hunted at.
func TestTownSpellLeavesTheSpot(t *testing.T) {
	r := newRig(t)
	left := 0
	sp := spots.New(spots.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
	sp.Hooks().StayEnd = func(time.Time) { left++ }
	r.ws.d.Spots = sp
	r.ws.Rotate(t0)
	if left != 1 {
		t.Fatalf("the spot was left %d times, want once by the town spell", left)
	}
}

// TestHuntOverGuards: the hunting spell's end is the supply trip's cause only for a hunting spell
// that began, under way with a spot registry.
func TestHuntOverGuards(t *testing.T) {
	r := newRig(t)
	r.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
	end := t0.Add(time.Hour)
	tests := []struct {
		name  string
		town  bool
		until time.Time
		spots bool
		want  bool
	}{
		{name: "a hunting spell over", until: end, spots: true, want: true},
		{name: "a hunting spell under way", until: end.Add(time.Minute), spots: true},
		{name: "a town spell over", town: true, until: end, spots: true},
		{name: "no spell begun", spots: true},
		{name: "no spots", until: end},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r.ws.town, r.ws.until = tt.town, tt.until
			r.cfg.Spots = nil
			if tt.spots {
				r.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
			}
			if got := r.ws.HuntOver(end); got != tt.want {
				t.Fatalf("HuntOver = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestEndCraftOnlyEndsTheCraftStep: a step that is not the craft step is not moved on by the end
// of a craft.
func TestEndCraftOnlyEndsTheCraftStep(t *testing.T) {
	r := newRig(t)
	r.ws.Rotate(t0)
	r.ws.End()
	if r.ws.step != stepLook {
		t.Fatalf("step %d after an end at the look, want it left", r.ws.step)
	}
	r.ws.step = stepCraft
	r.ws.End()
	if r.ws.step != stepSessions {
		t.Fatalf("step %d after an end at the craft step, want the sessions", r.ws.step)
	}
}

// The stock tests' extra gear: three more swords of two ore each, of lower worth than the sword and
// above the helm, and a Soulshot D recipe (which no merchant sells) of one ore.
const (
	axe, bow, staff       int32 = 9104, 9105, 9106
	axeRcp, bowRcp, stfRc int32 = 9124, 9125, 9126
	shotRcp               int32 = 9127
	soulshotD             int32 = 1463
)

func stockFixture(dp *datapack.Datapack) { stockFixtureShot(100000)(dp) }

// stockFixtureShot is the fixture with the shot recipe's product worth price: a high one puts the
// shot first among the targets, a low one last.
func stockFixtureShot(price int32) func(dp *datapack.Datapack) {
	return func(dp *datapack.Datapack) { stockFixtureOf(dp, price) }
}

func stockFixtureOf(dp *datapack.Datapack, shotPrice int32) {
	recipes := maps.Clone(dp.Recipes)
	for i, id := range []int32{axe, bow, staff} {
		rcp := []int32{axeRcp, bowRcp, stfRc}[i]
		recipes[rcp] = datapack.Recipe{
			ID: rcp, ScrollID: rcp + 10, Level: 1, SuccessRate: 100, Dwarven: true,
			Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: id, Count: 1},
		}
		price := int32(4500 - 500*int32(i))
		dp.Items[id] = datapack.Item{ID: id, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: price}
		dp.Prices[id] = price
	}
	recipes[shotRcp] = datapack.Recipe{
		ID: shotRcp, ScrollID: shotRcp + 10, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 1}}, Product: datapack.Ingredient{ItemID: soulshotD, Count: 100},
	}
	dp.Recipes = recipes
	dp.Prices[soulshotD] = shotPrice
	dp.EtcItems = map[int32]datapack.EtcItem{soulshotD: {ID: soulshotD, Name: "Soulshot D", Kind: datapack.EtcSoulshot, Sellable: true}}
}

func (r *rig) stocked(book []int32, ore, gems int32) {
	r.w.Recipes.Dwarven = book
	r.wh.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{
		{ObjectID: 700, TemplateID: wsOre, Count: ore}, {ObjectID: 701, TemplateID: wsGem, Count: gems},
	}}
}

// TestStockRequestPicks: the crafts the stock request withdraws for. At most three learned crafts
// of the targets, best first, and the shots beside them (the shot recipe adds its ore to the three
// crafts' and is not counted); a target the book lacks takes nothing; a craft the stock does not
// cover is left whole, and two crafts never count the same stock.
func TestStockRequestPicks(t *testing.T) {
	book := []int32{wsSwordRcp, wsHelmRcp, axeRcp, bowRcp, stfRc}
	tests := []struct {
		name  string
		shot  int32
		book  []int32
		carry []Item
		ore   int32
		gems  int32
		want  []Row
	}{
		{name: "three crafts, the fourth left", book: book, ore: 20, gems: 20, want: []Row{{TemplateID: wsOre, Count: 6}, {TemplateID: wsGem, Count: 1}}},
		{name: "a shot first, then three crafts", book: append(slices.Clone(book), shotRcp), ore: 20, gems: 20, want: []Row{{TemplateID: wsOre, Count: 7}, {TemplateID: wsGem, Count: 1}}},
		{name: "a shot after the three", shot: 1, book: append(slices.Clone(book), shotRcp), ore: 20, gems: 20, want: []Row{{TemplateID: wsOre, Count: 7}, {TemplateID: wsGem, Count: 1}}},
		{name: "carried covers the first, the stock the next", book: []int32{wsSwordRcp, axeRcp}, carry: []Item{stack(200, wsOre, 2)}, ore: 1},
		{name: "a target not learned", book: []int32{wsHelmRcp}, ore: 20, gems: 0, want: nil},
		{name: "a craft the stock does not cover", book: []int32{wsSwordRcp, axeRcp}, ore: 3, want: []Row{{TemplateID: wsOre, Count: 2}}},
		{name: "what is carried counts first", book: []int32{wsSwordRcp}, carry: []Item{stack(200, wsOre, 1)}, ore: 5, want: []Row{{TemplateID: wsOre, Count: 1}}},
		{name: "enough carried", book: []int32{wsSwordRcp}, carry: []Item{stack(200, wsOre, 2)}, ore: 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			shot := tt.shot
			if shot == 0 {
				shot = 100000
			}
			r := newRigWith(t, stockFixtureShot(shot), tt.carry...)
			r.stocked(tt.book, tt.ore, tt.gems)
			got := r.ws.stockRequest(t0)
			if !slices.Equal(got.Withdraw, tt.want) {
				t.Fatalf("withdraw %v, want %v (deposit %v)", got.Withdraw, tt.want, got.Deposit)
			}
		})
	}
}

// TestStockRequestAdena: a craft that lacks only adena is still picked (the purse buys no material).
func TestStockRequestAdena(t *testing.T) {
	r := newRigWith(t, func(dp *datapack.Datapack) {
		stockFixture(dp)
		rcp := dp.Recipes[wsSwordRcp]
		rcp.Materials = append(slices.Clone(rcp.Materials), datapack.Ingredient{ItemID: adenaID, Count: 500})
		dp.Recipes[wsSwordRcp] = rcp
	})
	r.stocked([]int32{wsSwordRcp}, 5, 0)
	if got := r.ws.stockRequest(t0); !slices.Equal(got.Withdraw, []Row{{TemplateID: wsOre, Count: 2}}) {
		t.Fatalf("withdraw %v, want the ore of the craft that lacks adena", got.Withdraw)
	}
}

// TestStockRequestCarriedBase: a base material carried is not withdrawn a second unit to list.
func TestStockRequestCarriedBase(t *testing.T) {
	r := newRigWith(t, stockFixture, stack(200, wsOre, 2))
	r.stocked([]int32{wsSwordRcp}, 5, 0)
	if got := r.ws.stockRequest(t0); len(got.Withdraw) != 0 || len(got.Deposit) != 0 {
		t.Fatalf("stock = %+v, want nothing: the chain's ore is carried", got)
	}
}

// TestStockRequestDeposit: what the spell does not take and nothing keeps goes back to the private
// warehouse: a craft item that is no material of a learned chain is deposited; a product that is
// also a material (the blade's sword) is kept.
func TestStockRequestDeposit(t *testing.T) {
	const blade, bladeRcp int32 = 9107, 9127 + 1
	r := newRigWith(t, func(dp *datapack.Datapack) {
		stockFixture(dp)
		dp.Recipes[bladeRcp] = datapack.Recipe{
			ID: bladeRcp, ScrollID: bladeRcp + 10, Level: 1, SuccessRate: 100, Dwarven: true,
			Materials: []datapack.Ingredient{{ItemID: wsSword, Count: 1}}, Product: datapack.Ingredient{ItemID: blade, Count: 1},
		}
		dp.Items[blade] = datapack.Item{ID: blade, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 9000}
		dp.Prices[blade] = 9000
	}, stack(200, wsSword, 2), stack(201, wsShield, 1))
	r.stocked([]int32{wsSwordRcp, bladeRcp}, 0, 0)
	got := r.ws.stockRequest(t0)
	if len(got.Deposit) != 0 || len(got.Withdraw) != 0 {
		t.Fatalf("stock = %+v, want nothing deposited: the sword is the blade's material and the shield no learned chain's", got)
	}
}

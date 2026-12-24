package brain

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/clan"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
	"github.com/fatal10110/acis_golang_bot/internal/brain/market"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/project"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trade"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/valuables"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The project's cast: a grocer selling the ingredient, a warehouse keeper, and the recipe of a
// valuable product from two ingredients.
const (
	projGrocer  = int32(30004)
	projKeeper  = int32(30100)
	projProd    = int32(3)
	projMat     = int32(7001)
	projRecipe  = int32(11)
	projScroll  = int32(1101)
	projKeepObj = int32(0x20000001)
)

// projectWireRig is a brain of every place the project reads, with the project on and open on a recipe
// the bot carries the scroll of, a grocer that sells the ingredient and, with keeper, a warehouse keeper
// in sight; without, the stock needs no look, and a workshop of the board lists the recipe.
func projectWireRig(t *testing.T, keeper bool) *rig {
	t.Helper()
	places := []string{
		"orders", "status", "inspect", "spots", "trip", "shots", "shop", "supplytrip", "warehouse", "gear",
		"party", "trade", "market", "clan", "valuables", "project",
	}
	var cfg botclient.BrainConfig
	for _, f := range []botclient.Feature{
		botclient.FeaturePanelOrders, botclient.FeatureSpots, botclient.FeatureGatekeeperTrip, botclient.FeatureShots, botclient.FeatureShop,
		botclient.FeatureSupplyTrip, botclient.FeatureWarehouse, botclient.FeatureGear, botclient.FeatureParty, botclient.FeatureTrade,
		botclient.FeatureMarket, botclient.FeatureClanMember, botclient.FeatureValuables, botclient.FeatureRecipeProject,
	} {
		cfg.Persona.Features |= 1 << f
	}
	cfg.Persona.Project = botclient.DefaultProjectPolicy()
	cfg.Persona.Warehouse.Reach = 8000
	spawns := []datapack.Spawn{{NPCID: projGrocer, Positions: []datapack.Position{{X: 5000}}}}
	if keeper {
		spawns = append(spawns, datapack.Spawn{NPCID: projKeeper, Positions: []datapack.Position{{X: 100}}})
	}
	dp := &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: spawns}}},
		NPCs:      map[int32]datapack.NPC{projGrocer: {Type: "Merchant"}, projKeeper: {Type: "WarehouseKeeper"}},
		BuyLists:  []datapack.BuyList{{ID: 14, NPCID: projGrocer, Products: []datapack.Product{{ItemID: projMat, Price: 100}}}},
		Items: map[int32]datapack.Item{
			projProd:   {ID: projProd, Price: 500000, Weight: 1},
			projMat:    {ID: projMat, Price: 100, Weight: 1},
			projScroll: {ID: projScroll, Price: 9000, Weight: 1},
		},
		Grades: map[int32]int{projProd: 1},
		Prices: map[int32]int32{projProd: 500000, projMat: 100, projScroll: 9000},
		Recipes: map[int32]datapack.Recipe{
			projRecipe: {ID: projRecipe, ScrollID: projScroll, Level: 1, MPCost: 10, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: projMat, Count: 2}}, Product: datapack.Ingredient{ItemID: projProd, Count: 1}},
		},
		Stackable: map[int32]bool{projMat: true},
	}
	cfg.Travel = botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	cfg.SetProjects(botclient.NewProjectBook(&botclient.Project{Recipe: projRecipe, Product: projProd, Started: t0}))
	var table []featureEntry
	for _, e := range features() {
		if slices.Contains(places, e.place) {
			table = append(table, e)
		}
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self, Name: "Bot"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: self, Name: "Bot", Level: 15, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Apply(botclient.TeleportToLocation{ObjectID: self, Fast: true}, t0)
	w.Apply(botclient.ItemList{Items: []botclient.Item{
		{ObjectID: 1, TemplateID: 57, Count: 5000},
		{ObjectID: 15, TemplateID: projScroll, Count: 1, SubCategory: 5},
	}}, t0)
	if keeper {
		w.Apply(botclient.NPCInfo{ObjectID: projKeepObj, NPCID: projKeeper, Pos: botclient.Point{X: 100}}, t0)
	} else {
		publishWorkshop(t, &cfg, 0x7001, 100, 99, projRecipe)
	}
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, layered(table))
	return r
}

// publishWorkshop puts a workshop of the crafter owner on the board of cfg, at x, listing recipes.
func publishWorkshop(t *testing.T, cfg *botclient.BrainConfig, owner, x, createItem int32, recipes ...int32) {
	t.Helper()
	cfg.Market = botclient.NewStoreRegistry([]botclient.Point{{}, {X: 20000}}, nil, 5, 150)
	claim, ok := cfg.Market.Claim(botclient.Point{X: x}, true)
	var l botclient.MarketListing
	l.SetKind(botclient.StoreKindManufacture)
	l.SetOwner(owner)
	l.SetName("crafter")
	l.SetCreateItem(createItem)
	l.SetMaxMP(500)
	var rows []botclient.MarketCraftRow
	for _, id := range recipes {
		var row botclient.MarketCraftRow
		row.SetRecipe(id)
		row.SetFee(10)
		rows = append(rows, row)
	}
	l.SetCraft(rows)
	if !ok || !cfg.Market.Publish(claim, l, t0) {
		t.Fatal("the board refused a workshop listing")
	}
}

// TestProjectEntryWires holds what the entry does, not only what it sets (#1446): the project holds the
// value every place below it holds, its tick plans the project and its wants reach the kernel's list,
// a town arrival and the warehouse's way back reach the project, and the clan's hook answers the recipe.
func TestProjectEntryWires(t *testing.T) {
	r := projectWireRig(t, false)
	b := r.b
	pj := peek[*project.Project](b, "project")
	if pj == nil {
		t.Fatal("the brain holds no project")
	}
	d := pj.Deps()
	wired := []struct {
		name      string
		got, want any
	}{
		{"warehouse", d.Warehouse, peek[*warehouse.Warehouse](b, "warehouse")},
		{"gear", d.Gear, peek[*gear.Gear](b, "gear")},
		{"market", d.Market, peek[*market.Market](b, "market")},
		{"trade", d.Trade, peek[*trade.Trade](b, "trade")},
		{"clan", d.Clan, peek[*clan.Clan](b, "clan")},
		{"trip", d.Trip, peek[*trip.Trip](b, "trip")},
		{"shop", d.Shop, peek[*shop.Shop](b, "shop")},
		{"supplytrip", d.SupplyTrip, peek[*supplytrip.SupplyTrip](b, "supplytrip")},
		{"spots", d.Spots, peek[*spots.Spots](b, "spots")},
		{"valuables", d.Valuables, peek[*valuables.Valuables](b, "valuables")},
		{"party", d.Party, peek[*party.Party](b, "party")},
		{"shots", d.Shots, peek[*shots.Shots](b, "shots")},
	}
	for _, w := range wired {
		if reflect.ValueOf(w.want).IsNil() || w.got != w.want {
			t.Errorf("the project's %s is %v, want the one the brain holds (%v)", w.name, w.got, w.want)
		}
	}
	if d.World == nil || d.Persona != &b.cfg.Persona || d.Cfg != &b.cfg || d.Book != b.cfg.Projects() || d.Log == nil {
		t.Errorf("the project's world, persona, config, book or log is not the brain's: %+v", d)
	}

	tick, ok := b.rules.calls["projectTick"]
	if !ok {
		t.Fatal("the project's tick is not supplied")
	}
	tick(at(time.Second))
	var want *needs.Want
	for _, w := range b.needsList().Wants() {
		if w.Feature == "project" && w.Tier == needs.TierProject && w.Item == projMat {
			want = &w
		}
	}
	if want == nil || want.Count != 2 {
		t.Fatalf("the needs hold %+v, want two of the ingredient in the project tier from the project", b.needsList().Wants())
	}
	if !b.needsList().Keeps(projScroll) || !b.needsList().Keeps(projMat) || b.needsList().Keeps(57) {
		t.Error("the needs do not keep the project's scroll and ingredient, and only them")
	}
	if got := peek[*clan.Clan](b, "clan").Hooks().ProjectOpen(); got != projRecipe {
		t.Errorf("the clan's ProjectOpen answers %d, want the recipe %d, not the product", got, projRecipe)
	}
	if got := peek[*market.Market](b, "market").Hooks().ProjectOn; got == nil || !got() {
		t.Error("the market does not know the project's option is on")
	}
}

// TestProjectEntryUnlinked is that the warehouse's way back reaches the project: after a keeper that
// links no private warehouse its request goes to the next keeper at once.
func TestProjectEntryUnlinked(t *testing.T) {
	b := projectWireRig(t, true).b
	wh := peek[*warehouse.Warehouse](b, "warehouse")
	b.emit(facts.ProjectUnlinked{}, at(time.Hour))
	if !wh.Running() || wh.From() != warehouse.SourceProject {
		t.Fatalf("running %v from %v after the warehouse's way back, want the project's request", wh.Running(), wh.From())
	}
}

// TestProjectEntryArrival is that a town arrival makes the project's visit due: the warehouse's queue
// starts its request.
func TestProjectEntryArrival(t *testing.T) {
	b := projectWireRig(t, true).b
	wh := peek[*warehouse.Warehouse](b, "warehouse")
	hook := wh.Hooks().QueueProject
	hook(at(time.Hour))
	if wh.Running() {
		t.Fatal("the project's request started before a town arrival made it due")
	}
	b.emit(facts.TownArrived{}, at(time.Hour))
	hook(at(time.Hour))
	if !wh.Running() || wh.From() != warehouse.SourceProject {
		t.Fatalf("running %v from %v after a town arrival, want the project's request", wh.Running(), wh.From())
	}
}

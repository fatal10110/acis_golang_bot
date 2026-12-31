package workshop

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/crafting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

// at is t0 plus d.
func at(d time.Duration) time.Time { return t0.Add(d) }

// The workshop fixture's templates (the present brain's wsSword and the rest): a sword made of two
// ore (its recipe in the book), a helm made of three gems (its recipe in the book), a shield whose
// recipe is level 5 (out of reach of Create Item 1, its scroll not registrable), and a stone no
// recipe uses.
const (
	selfID                                      int32 = 0x10000001
	keeperNPC                                   int32 = 30080
	wsSword, wsHelm, wsShield                   int32 = 9101, 9102, 9103
	wsOre, wsGem, wsStone                       int32 = 9111, 9112, 9113
	wsSwordRcp, wsHelmRcp, wsShieldRcp          int32 = 9121, 9122, 9123
	wsSwordScroll, wsHelmScroll, wsShieldScroll int32 = 9131, 9132, 9133
	skillCreateItem                             int32 = 172
)

func fixtureRecipes() map[int32]datapack.Recipe {
	return map[int32]datapack.Recipe{
		wsSwordRcp: {
			ID: wsSwordRcp, ScrollID: wsSwordScroll, Level: 1, SuccessRate: 100, Dwarven: true,
			Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: wsSword, Count: 1},
		},
		wsHelmRcp: {
			ID: wsHelmRcp, ScrollID: wsHelmScroll, Level: 1, SuccessRate: 100, Dwarven: true,
			Materials: []datapack.Ingredient{{ItemID: wsGem, Count: 3}}, Product: datapack.Ingredient{ItemID: wsHelm, Count: 1},
		},
		wsShieldRcp: {
			ID: wsShieldRcp, ScrollID: wsShieldScroll, Level: 5, SuccessRate: 100, Dwarven: true,
			Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 9}}, Product: datapack.Ingredient{ItemID: wsShield, Count: 1},
		},
	}
}

// fixtureData is the workshop fixture's datapack: the recipes over the gear they make and the
// reference prices of their products and materials, and a warehouse keeper spawned in town.
func fixtureData(dp *datapack.Datapack) {
	dp.Recipes = fixtureRecipes()
	dp.Items = map[int32]datapack.Item{
		wsSword:  {ID: wsSword, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Price: 5000},
		wsHelm:   {ID: wsHelm, Type: "Armor", BodyPart: "head", Price: 3000},
		wsShield: {ID: wsShield, Type: "Armor", BodyPart: "lhand", Price: 9000},
	}
	dp.Prices = map[int32]int32{wsSword: 5000, wsHelm: 3000, wsShield: 9000, wsOre: 10, wsGem: 20, wsStone: 5}
	dp.NPCs = map[int32]datapack.NPC{keeperNPC: {Type: "WarehouseKeeper"}}
	dp.Spawnlist = &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: []datapack.Spawn{
		{NPCID: keeperNPC, Positions: []datapack.Position{{X: 4300}}},
	}}}}
}

// fakeErrand is the warehouse errand as the tests script it.
type fakeErrand struct {
	stash []Row
	// kept are the templates the errand does not spare.
	kept          map[int32]bool
	private       botclient.WarehouseStatus
	queue         map[warehouse.Source]Request
	running       bool
	from          warehouse.Source
	noPriv, shunt map[int32]bool
}

func (f *fakeErrand) Put(s warehouse.Source, req Request) {
	if f.queue == nil {
		f.queue = make(map[warehouse.Source]Request)
	}
	if emptyRequest(req) {
		delete(f.queue, s)
		return
	}
	f.queue[s] = req
}
func (f *fakeErrand) Private() botclient.WarehouseStatus { return f.private }
func (f *fakeErrand) StashRows() []Row                   { return f.stash }
func (f *fakeErrand) Spare(it Item) bool                 { return !it.Equipped && !f.kept[it.TemplateID] }
func (f *fakeErrand) Running() bool                      { return f.running }
func (f *fakeErrand) From() warehouse.Source             { return f.from }
func (f *fakeErrand) Queued(s warehouse.Source) bool     { _, ok := f.queue[s]; return ok }
func (f *fakeErrand) NoPrivate(npc int32) bool           { return f.noPriv[npc] }
func (f *fakeErrand) Shunned(npc int32, _ time.Time) bool {
	return f.shunt[npc]
}

// rig is a workshop at town with Create Item 1 and the sword and helm recipes in its book,
// carrying items, over a scripted warehouse errand.
type rig struct {
	t   testing.TB
	w   *botclient.World
	cfg *botclient.BrainConfig
	ws  *Workshop
	wh  *fakeErrand
	cr  *crafting.Crafting
	now time.Time
}

func spells(hunt, town time.Duration) botclient.WorkshopPolicy {
	return botclient.WorkshopPolicy{HuntMin: hunt, HuntMax: hunt, TownMin: town, TownMax: town, Reach: 8000}
}

// newRig is a workshop carrying items, its keeper at X 4300, its spells an hour.
func newRig(t testing.TB, items ...botclient.Item) *rig { return newRigWith(t, nil, items...) }

func newRigWith(t testing.TB, edit func(dp *datapack.Datapack), items ...botclient.Item) *rig {
	t.Helper()
	p := botclient.WorkshopPersona()
	p.IdleChance, p.AutoShots = 0, false
	p.Workshop = spells(time.Hour, time.Hour)
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", Level: 30, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 100, 100, 100, 100
	w.Recipes = botclient.RecipeBook{Dwarven: []int32{wsSwordRcp, wsHelmRcp}, DwarvenKnown: true, CommonKnown: true, MaxMP: 100}
	w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 1}
	w.Apply(botclient.ItemList{Items: items}, t0)
	dp := &datapack.Datapack{Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{}}
	fixtureData(dp)
	if edit != nil {
		edit(dp)
	}
	cfg := &botclient.BrainConfig{Persona: p, Travel: botclient.NewTravelMap(dp, botclient.SupplyConfig{})}
	cfg.AttachLink()
	r := &rig{t: t, w: w, cfg: cfg, wh: &fakeErrand{}, now: t0}
	r.cr = crafting.New(crafting.Deps{World: w, Persona: &cfg.Persona, Cfg: cfg})
	r.ws = New(Deps{
		World: w, Persona: &cfg.Persona, Cfg: cfg, Warehouse: r.wh, Crafting: r.cr,
		Now: func() time.Time { return r.now },
	})
	r.ws.Wire()
	h := r.cr.Hooks()
	h.WorkshopLearn, h.OwnReplan, h.OwnTrip, h.OwnEnd = r.ws.Learn, r.ws.Replan, r.ws.Trip, r.ws.End
	h.Workshop = r.ws.Reads()
	return r
}

func stack(obj, id, n int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: id, Count: n}
}

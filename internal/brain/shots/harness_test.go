package shots

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID = int32(0x10000001)
	// The shot templates: the no-grade soulshot and its beginner's, a D-grade
	// soulshot, the spiritshots (no-grade, its beginner's, blessed).
	soulshot      = int32(1835)
	soulBeginner  = int32(5789)
	soulshotD     = int32(1463)
	spiritshot    = int32(2509)
	spiritBegin   = int32(5790)
	blessedSpirit = int32(3947)
	// The weapons: a no-grade sword, a D-grade one, a no-grade wand (spiritshots
	// only) and a stick that charges nothing.
	sword  = int32(2369)
	swordD = int32(2370)
	wand   = int32(2371)
	stick  = int32(2372)

	merchant = int32(30001)

	fighterClass = int32(0)
	mysticClass  = int32(10)
)

func datapackOf() *datapack.Datapack {
	etc := func(kind datapack.EtcKind, grade int, sellable bool) datapack.EtcItem {
		return datapack.EtcItem{Kind: kind, Grade: grade, Weight: 2, Sellable: sellable}
	}
	return &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{
			Spawns: []datapack.Spawn{{NPCID: merchant, Positions: []datapack.Position{{X: 1000}}}},
		}}},
		NPCs: map[int32]datapack.NPC{merchant: {Type: "Merchant"}},
		BuyLists: []datapack.BuyList{{ID: 1, NPCID: merchant, Products: []datapack.Product{
			{ItemID: soulshot, Price: 2, Count: -1}, {ItemID: blessedSpirit, Price: 20, Count: -1},
		}}},
		// A recipe book: the clan crafters' source needs the travel map to have one.
		Recipes: map[int32]datapack.Recipe{1: {ID: 1, ScrollID: 1900, Level: 3, Dwarven: true}},
		Items: map[int32]datapack.Item{
			sword:  {Type: "Weapon", Soulshots: 1, Spiritshots: 1},
			swordD: {Type: "Weapon", Grade: 1, Soulshots: 1, Spiritshots: 1},
			wand:   {Type: "Weapon", Spiritshots: 1},
			stick:  {Type: "Weapon"},
		},
		EtcItems: map[int32]datapack.EtcItem{
			soulshot:      etc(datapack.EtcSoulshot, 0, true),
			soulBeginner:  etc(datapack.EtcSoulshot, 0, false),
			soulshotD:     etc(datapack.EtcSoulshot, 1, true),
			spiritshot:    etc(datapack.EtcSpiritshot, 0, true),
			spiritBegin:   etc(datapack.EtcSpiritshot, 0, false),
			blessedSpirit: etc(datapack.EtcBlessedSpiritshot, 0, true),
		},
	}
}

// shotSupply is the supply policy of the tests: an hour of fighting, no margin.
var shotSupply = botclient.SupplyPolicy{TripMinutes: 60, Refill: 25}

// rig is shots over a world of a bot of class, with the datapack's travel map.
type rig struct {
	t *testing.T
	w *botclient.World
	p *botclient.Persona
	m *usemeter.Meter
	s *Shots
}

// newRig is a rig of class with the persona's AutoShots on, the supply policy
// shotSupply and travel map tm (datapackOf's when nil, none for noTravel).
func newRig(t *testing.T, class int32, mod func(*botclient.Persona), noTravel ...bool) *rig {
	t.Helper()
	p := botclient.DefaultPersona()
	p.AutoShots, p.Supply = true, shotSupply
	p.Shop.Soulshots, p.Shop.Spiritshots = botclient.ShotStock{}, botclient.ShotStock{}
	if mod != nil {
		mod(&p)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, t0)
	w.Self.ClassID = class
	cfg := &botclient.BrainConfig{Persona: p}
	if len(noTravel) == 0 {
		cfg.Travel = botclient.NewTravelMap(datapackOf(), botclient.DefaultSupplyConfig())
	}
	m := usemeter.New(usemeter.Deps{World: w, Persona: &p, Travel: cfg.Travel})
	s := New(Deps{World: w, Persona: &p, Cfg: cfg, Meter: m})
	m.Hooks().Shots = s.Meter
	return &rig{t: t, w: w, p: &p, m: m, s: s}
}

// bag gives the bot the items, as its inventory.
func (r *rig) bag(items ...botclient.Item) {
	r.t.Helper()
	r.w.Apply(botclient.ItemList{Items: items}, t0)
}

// wielding is the weapon template in the bot's hand.
func wielding(tpl int32) botclient.Item {
	return botclient.Item{ObjectID: 100 + tpl, TemplateID: tpl, Count: 1, Equipped: true, BodySlot: 0x0080}
}

// carrying is a stack of n of template tpl.
func carrying(tpl, n int32) botclient.Item {
	return botclient.Item{ObjectID: 5000 + tpl, TemplateID: tpl, Count: n, SubCategory: 5}
}

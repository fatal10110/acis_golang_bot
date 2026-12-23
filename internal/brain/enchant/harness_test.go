package enchant

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang/shared/model/zone"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

// The enchant tests' cast: the scrolls (items.xml, crystal grade D unless named), the
// pieces the bot wears (Artisan's Sword, Salamander Mail and Leather Boots, all D grade)
// and their objects and body part masks.
const (
	selfID = int32(0x10000001)

	scrollWeaponD        = int32(955)
	scrollArmorD         = int32(956)
	scrollWeaponBlessedD = int32(6575)
	scrollArmorBlessedD  = int32(6576)
	scrollWeaponC        = int32(951)

	sword = int32(126)
	mail  = int32(396)
	boots = int32(40)

	swordObj  = int32(0x30000201)
	mailObj   = int32(0x30000202)
	bootsObj  = int32(0x30000203)
	scrollObj = int32(0x30000210)
	scrollTwo = int32(0x30000211)

	// The masks of a right hand, a full-body armor and boots.
	rightHandSlot = int32(0x0080)
	fullArmorSlot = int32(0x8000)
	feetSlot      = int32(0x1000)

	gatekeeper = int32(30006)
)

// piece is a piece the bot wears: its object, template, body part and enchant level.
type piece struct {
	obj, tmpl, part int32
	level           uint16
}

var (
	weapon = piece{swordObj, sword, rightHandSlot, 0}
	body   = piece{mailObj, mail, fullArmorSlot, 0}
	feet   = piece{bootsObj, boots, feetSlot, 0}
)

func (p piece) at(level uint16) piece { p.level = level; return p }

// item is p worn.
func (p piece) item() botclient.Item {
	return botclient.Item{ObjectID: p.obj, TemplateID: p.tmpl, Count: 1, Equipped: true, BodySlot: p.part, Enchant: p.level}
}

// scrolls is n scrolls of template tmpl as object obj.
func scrolls(obj, tmpl, n int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: tmpl, Count: n, SubCategory: 5}
}

// travelMap is game data with the three D-grade pieces and one gatekeeper at x 100, so a
// bot at the origin is in town (within StoreTownRadius of it), plus zones.
func travelMap(zones ...datapack.Zone) *botclient.TravelMap {
	return botclient.NewTravelMap(&datapack.Datapack{
		NPCs: map[int32]datapack.NPC{gatekeeper: {ID: gatekeeper, Type: "Gatekeeper"}},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "towns", Spawns: []datapack.Spawn{
			{NPCID: gatekeeper, Positions: []datapack.Position{{X: 100}}},
		}}}},
		Teleports: travel.TeleportTable{int(gatekeeper): {{Kind: travel.KindStandard, PriceID: 57, PriceCount: 10, Location: location.Location{X: 5000}}}},
		Items: map[int32]datapack.Item{
			sword: {ID: sword, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Grade: 1, Price: 644000, Stats: datapack.Stats{PAtk: 51, MAtk: 32, PAtkSpd: 379}, Enchants: []string{"pAtk", "mAtk"}},
			mail:  {ID: mail, Type: "Armor", BodyPart: "fullarmor", Kind: "LIGHT", Grade: 1, Price: 429000, Stats: datapack.Stats{PDef: 136}, Enchants: []string{"pDef"}},
			boots: {ID: boots, Type: "Armor", BodyPart: "feet", Grade: 1, Price: 20900, Stats: datapack.Stats{PDef: 19}, Enchants: []string{"pDef"}},
			// A C-grade piece and a hero weapon, which the server does not enchant.
			7:    {ID: 7, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Grade: 2, Price: 1, Stats: datapack.Stats{PAtk: 60}},
			6611: {ID: 6611, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Grade: 1, Price: 1, Stats: datapack.Stats{PAtk: 60}},
		},
		Zones: datapack.Zones{Towns: zones},
	}, botclient.DefaultSupplyConfig())
}

// rig is an Enchant on a bot standing at the origin in town, with the gear and combat
// features off: the weapon first, then armor in slot order, as a score of 0 sorts them.
type rig struct {
	t     testing.TB
	world *botclient.World
	e     *Enchant
	cfg   *botclient.BrainConfig
	store bool
}

// newRig is a level 20 bot wearing the pieces of worn, carrying items.
func newRig(t testing.TB, risk bool, worn []piece, items ...botclient.Item) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", Level: 20, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.HP, w.Self.MaxHP = 100, 100
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	for _, p := range worn {
		items = append(items, p.item())
	}
	w.Apply(botclient.ItemList{Items: items}, t0)
	var persona botclient.Persona
	persona.Enchant = botclient.EnchantPolicy{Risk: risk, RetryAfter: 5 * time.Minute}
	cfg := &botclient.BrainConfig{Travel: travelMap()}
	r := &rig{t: t, world: w, cfg: cfg}
	r.e = New(Deps{World: w, Persona: &persona, Cfg: cfg, Hooks: Hooks{StoreActive: func() bool { return r.store }}})
	return r
}

// rule is one decision at now, the frame it wrote told to the errand as the kernel's send
// does.
func (r *rig) rule(now time.Time) (Action, bool) {
	r.t.Helper()
	a, ok := r.e.Rule(now)
	if ok && a.Kind() != botclient.ActHold {
		r.e.Sent(a, now)
	}
	return a, ok
}

// set puts p in the inventory at its level, as an InventoryUpdate shows it.
func (r *rig) set(p piece) {
	r.world.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: p.item()}}}, t0)
}

// cuboid is a town zone over x0..x1 and y0..y1.
func cuboid(t *testing.T, x0, x1, y0, y1 int) datapack.Zone {
	t.Helper()
	f, err := zone.NewCuboid(x0, x1, y0, y1, -1000, 1000)
	if err != nil {
		t.Fatal(err)
	}
	z, err := datapack.NewZone(f)
	if err != nil {
		t.Fatal(err)
	}
	return z
}

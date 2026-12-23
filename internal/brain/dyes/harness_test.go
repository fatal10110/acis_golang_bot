package dyes

import (
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

type Point = botclient.Point

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

// The tests' Symbol Maker (Marsden), once in sight, and the dyes of the symbols they draw
// (hennas.xml).
const (
	selfID   = int32(0x10000001)
	makerObj = int32(0x20000060)
	makerNPC = int32(31046)
	merchant = int32(30001)
	dyeStr   = int32(4445) // symbol 1, STR+1 CON-3
	dyeDex   = int32(4450) // symbol 6, DEX+1 CON-3
	dyeStr2  = int32(4481) // symbol 37
	dyeDex2  = int32(4486) // symbol 42
	dyePrice = int32(5610)
	dyeNone  = int32(4452) // symbol 8's dye, which no merchant sells
)

var (
	firstProfs  = []int{1, 4, 7, 11, 15, 19, 22, 26, 29, 32, 35, 39, 42, 45, 47, 50, 54, 56}
	secondProfs = []int{2, 3, 5, 6, 8, 9, 12, 13, 14, 16, 17, 20, 21, 23, 24, 27, 28, 30, 33, 34, 36, 37, 40, 41, 43, 46, 48, 51, 52, 55, 57}
)

// hennas are hennas.xml's rows the tests draw, class lists trimmed to the first and second
// professions.
func hennas() map[int32]datapack.Henna {
	return map[int32]datapack.Henna{
		1:  {SymbolID: 1, DyeID: dyeStr, DrawPrice: 37000, Classes: firstProfs},
		6:  {SymbolID: 6, DyeID: dyeDex, DrawPrice: 37000, Classes: firstProfs},
		8:  {SymbolID: 8, DyeID: dyeNone, DrawPrice: 37000, Classes: []int{1, 4, 7, 11, 19, 22, 26, 32, 35, 39, 45, 47, 54, 56}},
		10: {SymbolID: 10, DyeID: 4454, DrawPrice: 37000, Classes: []int{11, 15, 26, 29, 39, 42, 50}},
		37: {SymbolID: 37, DyeID: dyeStr2, DrawPrice: 87000, Classes: secondProfs},
		42: {SymbolID: 42, DyeID: dyeDex2, DrawPrice: 87000, Classes: secondProfs},
	}
}

// tables are the kit's dye tables of the classes the tests play.
var tables = map[int32][]int32{
	1: {1, 6}, 8: {42, 37, 42}, 11: {8, 8}, 15: {10, 10}, 4: {1, 6},
}

// fakeClock is a botclient.Clock that never fires: a visit sets no timer.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("dyes: a visit sets no timer") }

// rig is a Dyes on a bot standing at the world's origin with no navigation: every straight
// line is open. The maker is spawned at (5000, 0), a merchant sells dye symbol 1's dye.
type rig struct {
	t     testing.TB
	world *botclient.World
	d     *Dyes
	cfg   *botclient.BrainConfig
	log   *errand.Recorder
}

// newRig is a bot of class and level 30 with slots free symbol slots and worn, carrying
// items.
func newRig(t testing.TB, class, slots int32, worn []botclient.WornSymbol, items ...botclient.Item) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", Level: 30, RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 10, MaxHP: 20}, t0)
	w.Self.HP, w.Self.MaxHP, w.Self.MP, w.Self.MaxMP = 100, 100, 100, 100
	w.Self.ClassID = class
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, t0)
	w.Apply(botclient.ItemList{Items: items}, t0)
	w.Apply(botclient.HennaInfo{MaxSlots: slots, Worn: worn}, t0)
	var persona botclient.Persona
	persona.Dyes = botclient.DyePolicy{Makers: []int32{makerNPC}, Reach: 8000, RetryAfter: 10 * time.Minute}
	travel := botclient.NewTravelMap(&datapack.Datapack{
		Restarts: &restart.Table{},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: []datapack.Spawn{
			{NPCID: makerNPC, Positions: []datapack.Position{{X: 5000}}},
			{NPCID: merchant, Positions: []datapack.Position{{X: 1000}}},
		}}}},
		NPCs:     map[int32]datapack.NPC{merchant: {Type: "Merchant"}},
		BuyLists: []datapack.BuyList{{ID: 1, NPCID: merchant, Products: []datapack.Product{{ItemID: dyeStr, Price: dyePrice}, {ItemID: dyeDex, Price: dyePrice}}}},
		Hennas:   hennas(),
	}, botclient.SupplyConfig{})
	cfg := &botclient.BrainConfig{Travel: travel}
	wk := walk.New(w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{})
	rec := errand.NewRecorder(w, nil, nil)
	var kit botclient.ClassKit
	kit.Dyes = tables[class]
	d := New(Deps{
		World: w, Persona: &persona, Cfg: cfg,
		Build:    func() facts.Build { return facts.Build{Build: botclient.Build{Kit: kit}} },
		Visitor:  errand.NewVisitor(errand.Config{World: w, Walker: wk, Cfg: cfg, AppearedAt: func() time.Time { return t0 }}),
		Recorder: rec,
	})
	return &rig{t: t, world: w, d: d, cfg: cfg, log: rec}
}

// adena is a stack of n adena.
func adena(n int32) botclient.Item {
	return botclient.Item{ObjectID: 100, TemplateID: 57, Count: n}
}

// dye is n of dye template id as object obj.
func dye(obj, id, n int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: id, Count: n, SubCategory: 5}
}

// makerInSight puts the maker in sight 200 units away, selected.
func (r *rig) makerInSight() {
	r.world.Apply(botclient.NPCInfo{ObjectID: makerObj, NPCID: makerNPC, Pos: Point{X: 200}}, t0)
	r.world.Target = makerObj
}

// rule is one decision at now, the frame it wrote told to the errand as the kernel's send
// does.
func (r *rig) rule(now time.Time) (Action, bool) {
	r.t.Helper()
	a, ok := r.d.Rule(now)
	if ok && a.Kind() != botclient.ActHold {
		r.d.Sent(a, now)
	}
	return a, ok
}

// page is the Symbol Maker's page (data/html/symbolmaker/SymbolMaker.htm) with obj for
// %objectId%, as the world holds it for the dialog's links.
func (r *rig) page(obj int32, draw bool) {
	id := strconv.Itoa(int(obj))
	html := `<html><body>Symbol Maker:<br><center>`
	if draw {
		html += `<a action="bypass -h npc_` + id + `_Draw">Draw a Symbol.</a><br>`
	}
	html += `<a action="bypass -h npc_` + id + `_RemoveList">Delete a Symbol.</a></center></body></html>`
	ev := botclient.NpcHtmlMessage{ObjectID: obj, HTML: html}
	r.world.Apply(ev, t0)
	r.d.Page(ev)
}

// window is the draw window offering symbols ids, each of hennas.xml.
func (r *rig) window(ids ...int32) botclient.HennaEquipList {
	l := botclient.HennaEquipList{Adena: 1, MaxSlots: 3}
	for _, id := range ids {
		h := hennas()[id]
		l.Symbols = append(l.Symbols, botclient.HennaRow{SymbolID: id, DyeID: h.DyeID, Dyes: drawDyes, Price: int32(h.DrawPrice)})
	}
	return l
}

// symbolIDs are the ids of hs.
func symbolIDs(hs []datapack.Henna) []int32 {
	var out []int32
	for _, h := range hs {
		out = append(out, int32(h.SymbolID))
	}
	return out
}

// kit sets the symbols of the build's dye table.
func (r *rig) kit(symbols ...int32) {
	var kit botclient.ClassKit
	kit.Dyes = symbols
	r.d.d.Build = func() facts.Build { return facts.Build{Build: botclient.Build{Kit: kit}} }
}

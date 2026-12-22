package usemeter

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/outcome"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID        = int32(0x10000001)
	merchantNPC   = int32(30001)
	lesserPotion  = int32(1060)
	soulshotNG    = int32(1835)
	spiritshotNG  = int32(2509)
	soulOre       = int32(1785)
	fighterClass  = int32(0)
	mysticClass   = int32(10)
	potionStackID = int32(3)
	shotStackID   = int32(2)
)

// meterSupply is the supply policy of the tests: an hour of fighting, no margin.
var meterSupply = botclient.SupplyPolicy{TripMinutes: 60, BuyLoad: 45, Refill: 25, PotionsPerHour: 10, Escapes: 2}

// travelMap is a world with one grocer, spawned, that sells the potion and the
// Scrolls of Escape, and the weights of the supplies.
func travelMap() *botclient.TravelMap {
	dp := &datapack.Datapack{
		Restarts: nil,
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{
			Spawns: []datapack.Spawn{{NPCID: merchantNPC, Positions: []datapack.Position{{X: 1000}}}},
		}}},
		NPCs: map[int32]datapack.NPC{merchantNPC: {Type: "Merchant"}},
		BuyLists: []datapack.BuyList{{ID: 1, NPCID: merchantNPC, Products: []datapack.Product{
			{ItemID: lesserPotion, Price: 30, Count: -1}, {ItemID: 736, Price: 100, Count: -1},
		}}},
		Items: map[int32]datapack.Item{},
		EtcItems: map[int32]datapack.EtcItem{
			lesserPotion: {Weight: 5}, 736: {Weight: 120}, soulshotNG: {Weight: 4}, spiritshotNG: {Weight: 4}, soulOre: {Weight: 10},
		},
	}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
}

// rig is a meter over a fighter in combat carrying the potion stack.
type rig struct {
	t *testing.T
	w *botclient.World
	p *botclient.Persona
	m *Meter
}

func newRig(t *testing.T, class int32, mod func(*botclient.Persona)) *rig {
	t.Helper()
	p := botclient.DefaultPersona()
	p.Potions, p.Supply = []int32{lesserPotion}, meterSupply
	p.Shop.Soulshots, p.Shop.Spiritshots = botclient.ShotStock{}, botclient.ShotStock{}
	if mod != nil {
		mod(&p)
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, t0)
	w.Self.ClassID, w.Self.InCombat = class, true
	w.Apply(botclient.ItemList{Items: []botclient.Item{
		{ObjectID: potionStackID, TemplateID: lesserPotion, Count: 100, SubCategory: 5},
		{ObjectID: shotStackID, TemplateID: soulshotNG, Count: 1000},
	}}, t0)
	m := New(Deps{World: w, Persona: &p, Travel: travelMap(), Outcome: outcome.New(outcome.Deps{})})
	return &rig{t: t, w: w, p: &p, m: m}
}

// sword is a no-grade sword at attack speed 500, which attacks 60 times a
// minute, charged by the no-grade soulshot.
func sword(mod func(*Weapon)) Weapon {
	w := Weapon{Soulshots: 1, Spiritshots: 1, AtkSpd: 500, Shots: []int32{soulshotNG}, Buy: soulshotNG}
	if mod != nil {
		mod(&w)
	}
	return w
}

func (r *rig) wield(w Weapon) { r.m.hooks.Shots = func() []Weapon { return []Weapon{w} } }

// target is the trip target of template id, by Targets.
func target(supplies []Supply, id int32) (int32, bool) {
	for _, s := range supplies {
		if s.Item == id {
			return s.Count, true
		}
	}
	return 0, false
}

// TestFirstEstimate checks the trip targets before any fight: a fighter's
// soulshots at its weapon's attacks a minute, a mystic's spiritshots at
// castsPerMinute, the potions at PotionsPerHour and the Scrolls of Escape, with
// the margin on top.
func TestFirstEstimate(t *testing.T) {
	tests := []struct {
		name   string
		class  int32
		weapon Weapon
		margin int
		item   int32
		want   int32
	}{
		{"fighter at 60 attacks a minute", fighterClass, sword(nil), 0, soulshotNG, 3600},
		{"potions", fighterClass, sword(nil), 0, lesserPotion, 10},
		{"escapes", fighterClass, sword(nil), 0, 736, 2},
		{"no attack speed is the base speed", fighterClass, sword(func(w *Weapon) { w.AtkSpd = 0 }), 0, soulshotNG, int32(math.Ceil(60 * 60000.0 / (500000 / 333)))},
		{"margin", fighterClass, sword(nil), 20, soulshotNG, 4320},
		{"mystic casts", mysticClass, sword(func(w *Weapon) { w.Shots, w.Buy = []int32{spiritshotNG}, spiritshotNG }), 0, spiritshotNG, 900},
		// A dual repeats at three quarters of the attack time: 750 ms at 1000 ms.
		{"dual repeats at three quarters", fighterClass, sword(func(w *Weapon) { w.Swing = botclient.SwingDual }), 0, soulshotNG, 4800},
		{"dual at the base speed", fighterClass, sword(func(w *Weapon) { w.AtkSpd, w.Swing = 0, botclient.SwingDual }), 0, soulshotNG, int32(math.Ceil(60 * 60000.0 / 1125))},
		// A bow shoots the attack time (500000/293 = 1706 ms) and waits its
		// reuse scaled by attack speed (1500 * 345 / 293 = 1766 ms): 3472 ms.
		{"bow waits its reuse", fighterClass, sword(func(w *Weapon) {
			w.AtkSpd, w.Swing, w.Reuse = 293, botclient.SwingBow, 1500*time.Millisecond
		}), 0, soulshotNG, int32(math.Ceil(60 * 60000.0 / 3472))},
		{"bow with no reuse shoots at the attack time", fighterClass, sword(func(w *Weapon) { w.Swing = botclient.SwingBow }), 0, soulshotNG, 3600},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.class, func(p *botclient.Persona) { p.Supply.Margin = tt.margin })
			r.wield(tt.weapon)
			got, ok := target(r.m.Supplies(), tt.item)
			if !ok || got != tt.want {
				t.Errorf("trip target of %d = %d (%v), want %d", tt.item, got, ok, tt.want)
			}
		})
	}
}

// TestRateFollowsTheFight spends shots in combat and the rate moves with them;
// time and spending out of combat move nothing.
func TestRateFollowsTheFight(t *testing.T) {
	r := newRig(t, fighterClass, nil)
	r.wield(sword(nil))
	m := r.m
	spend := func(d time.Duration, left int32) {
		m.Accrue(at(d))
		it := r.w.Inventory.Items[shotStackID]
		it.Count = left
		m.Spent(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: it}}})
		r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: it}}}, at(d))
		m.Fight()
	}
	m.Accrue(t0)
	m.Fight()
	first, _ := target(m.Supplies(), soulshotNG)
	left := int32(1000)
	for d := 10 * time.Second; d <= 30*time.Minute; d += 10 * time.Second {
		left -= 5
		spend(d, left)
	}
	mid, _ := target(m.Supplies(), soulshotNG)
	if mid >= first || mid <= 1800 {
		t.Fatalf("after 30 min at 30 a minute the target is %d, want under %d and over 1800", mid, first)
	}
	if got := m.Fought(); math.Abs(got-30) > 1e-9 {
		t.Errorf("Fought %v, want 30", got)
	}
	// Out of combat: time passes and shots go, and the target stands.
	r.w.Self.InCombat = false
	m.Fight()
	spend(31*time.Minute, left-50)
	m.Accrue(at(300 * time.Minute))
	if got, _ := target(m.Supplies(), soulshotNG); got != mid {
		t.Errorf("out of combat the target moved from %d to %d", mid, got)
	}
	if got := m.Fought(); math.Abs(got-30) > 1e-9 {
		t.Errorf("Fought %v out of combat, want 30", got)
	}
}

// TestRateDecay holds the average to its half life: after one half life of
// fighting what the prior weighs halves.
func TestRateDecay(t *testing.T) {
	r := newRig(t, fighterClass, nil)
	m := r.m
	m.Accrue(t0)
	m.Fight()
	if got := m.Rate(nil, 12); got != 12 {
		t.Fatalf("Rate before any fight = %v, want the estimate 12", got)
	}
	m.Accrue(at(30 * time.Minute))
	// 30 minutes seen, the prior of 5 halved to 2.5, nothing spent.
	want := 12 * 2.5 / (30 + 2.5)
	if got := m.Rate(nil, 12); math.Abs(got-want) > 1e-9 {
		t.Errorf("Rate after a half life = %v, want %v", got, want)
	}
	if m.Minutes() != 30 {
		t.Errorf("Minutes %v, want 30", m.Minutes())
	}
}

// TestWeightClamp clamps the supplies by the weight BuyLoad leaves room for,
// in priority order, and counts what is carried as room.
func TestWeightClamp(t *testing.T) {
	// MaxLoad 10000, BuyLoad 45 %: 4500 of room, 100 potions of 5 carried
	// already count for their 500; the shots (4 each) come first.
	r := newRig(t, fighterClass, func(p *botclient.Persona) { p.Supply.Margin = 0 })
	r.wield(sword(nil))
	r.w.Self.MaxLoad, r.w.Self.Load = 10000, 1500
	room, capped := r.m.WeightCap(nil)
	if !capped || room != 4500-1500 {
		t.Fatalf("WeightCap = %d %v, want 3000 true", room, capped)
	}
	targets := r.m.Targets()
	if n, _ := target(targets, soulshotNG); n != 3600 {
		t.Fatalf("shots target %d, want 3600", n)
	}
	// Carried supplies free their weight again: 1000 shots of 4 and 100
	// potions of 5.
	room, _ = r.m.WeightCap(targets)
	if want := int64(3000 + 1000*4 + 100*5); room != want {
		t.Errorf("WeightCap over the targets = %d, want %d", room, want)
	}
	sup := r.m.Supplies()
	// The 7500 of room holds 1875 shots of 4, and nothing is left for the rest.
	if n, _ := target(sup, soulshotNG); n != 1875 {
		t.Errorf("clamped shots %d, want 1875 (room is 7500)", n)
	}
	if n, _ := target(sup, lesserPotion); n != 0 {
		t.Errorf("clamped potions %d, want 0 behind the shots", n)
	}
	r.w.Self.Load = 9000
	sup = r.m.Supplies()
	// Room 4500-9000+4000+500 = 0 after the carried: nothing fits.
	if n, _ := target(sup, soulshotNG); n != 0 {
		t.Errorf("clamped shots %d, want 0 with the bag full", n)
	}
	if short, ok := r.m.Short(); !ok || short <= 0 {
		t.Errorf("Short = %d %v, want some weight short", short, ok)
	}
	if got := r.m.TripTarget(lesserPotion); got != 0 {
		t.Errorf("TripTarget of the potion with the bag full = %d, want 0", got)
	}
	r.w.Self.MaxLoad = 0
	if _, capped := r.m.WeightCap(nil); capped {
		t.Error("WeightCap capped with the weight limit unknown")
	}
}

// TestWantsAndRefills sizes the shop errand's rows: the potion and the scrolls
// once fewer than Refill percent are carried, up to the target, and any short
// of it while the preparation gate holds.
func TestWantsAndRefills(t *testing.T) {
	r := newRig(t, fighterClass, nil)
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemModified, Item: botclient.Item{ObjectID: potionStackID, TemplateID: lesserPotion, Count: 9, SubCategory: 5}},
	}}, t0)
	rows := r.m.Wants()
	// 9 of 10 potions carried is over Refill percent: only the scrolls.
	want := []Row{{Item: 736, Count: 2}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("Wants = %v, want %v", rows, want)
	}
	if r.m.Refills(8, 10) || !r.m.Refills(2, 10) {
		t.Error("Refills at 25 percent is wrong")
	}
	r.m.hooks.PrepArmed = func() bool { return true }
	if !r.m.Refills(9, 10) || r.m.Refills(10, 10) {
		t.Error("Refills with the gate armed is wrong")
	}
	if rows := r.m.Wants(); len(rows) != 2 || rows[0] != (Row{Item: lesserPotion, Count: 1}) {
		t.Errorf("Wants with the gate armed = %v, want the potion's row too", rows)
	}
	// A Restock row buys the item instead.
	r.p.Shop.Restock = []botclient.Restock{{Item: 736, Min: 1, Max: 5}}
	if _, ok := r.m.RefillRow(Supply{Item: 736, Count: 5}); ok {
		t.Error("a restocked item has a refill row")
	}
}

// TestExtraSupplies puts the Extra supplies last, clamped as the rest, and out
// of Wants.
func TestExtraSupplies(t *testing.T) {
	r := newRig(t, fighterClass, func(p *botclient.Persona) {
		p.Supply.Extra = func(*botclient.World) map[int32]int32 { return map[int32]int32{soulOre: 7} }
	})
	var last Supply
	for _, s := range r.m.Targets() {
		last = s
	}
	if last.Item != soulOre || last.Count != 7 || !last.Extra {
		t.Errorf("last supply %+v, want the extra Soul Ore 7", last)
	}
	for _, row := range r.m.Wants() {
		if row.Item == soulOre {
			t.Error("Wants holds an extra supply")
		}
	}
}

// TestNilReceivers calls each exported method of Meter on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads are
// the off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var m *Meter
	v := reflect.ValueOf(m)
	for i := range v.NumMethod() {
		fn, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, fn.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(fn.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Meter panicked: %v", name, p)
				}
			}()
			fn.Call(args)
		}()
	}
	if m.Hooks() != nil || m.Fought() != 0 || m.Minutes() != 0 || m.Rate(nil, 3) != 3 {
		t.Error("a nil Meter has hooks, fought or a rate other than the estimate")
	}
	if len(m.Supplies()) != 0 || len(m.Targets()) != 0 || len(m.Wants()) != 0 || m.TripTarget(1) != 0 || m.Refills(0, 5) {
		t.Error("a nil Meter has supplies")
	}
}

package botclient

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The gear goal's town tests (#880): a Destroyer farming by Oren wears a
// no-grade Zweihander, and only Giran sells the D-grade Titan Sword.
const (
	titanSword int32 = 7881
	zweihander int32 = 5284
	// orenSmith sells the Two-Handed Sword by Oren, giranSmith the Titan
	// Sword by Giran, giranArmorer a chest piece there.
	orenSmith    int32 = 30002
	giranSmith   int32 = 30003
	giranArmorer int32 = 30004
	giranGK      int32 = 30080
	// giranFare is the Oren gatekeeper's price to Giran (destination
	// index 3).
	giranFare = 9400
)

// orenTown is the trip tests' town (the town gatekeeper's, on the farmer's
// side of the split navigation), giranTown across the wall.
var (
	orenTown  = town
	giranTown = Point{X: 16000, Y: 8000}
)

// anyTownTemplates are the gear templates of the gear town tests
// (aCis_datapack/data/xml/items).
var anyTownTemplates = map[int32]datapack.Item{
	zweihander:     {ID: zweihander, Type: "Weapon", BodyPart: "lrhand", Kind: "BIGSWORD", Price: 244000, Stats: datapack.Stats{PAtk: 38, MAtk: 21, PAtkSpd: 325}},
	titanSword:     {ID: titanSword, Type: "Weapon", BodyPart: "lrhand", Kind: "BIGSWORD", Grade: 1, Price: 1400000, Stats: datapack.Stats{PAtk: 96, MAtk: 51, PAtkSpd: 325}, Enchants: []string{"pAtk", "mAtk"}},
	twoHanded:      gearTemplates[twoHanded],
	leatherShirt22: gearTemplates[leatherShirt22],
}

// newAnyTownBrain is newTripBrain's farmer as a Destroyer with D-grade
// Expertise, wearing a Zweihander and carrying adena and items, buying
// gear, with no supplies to restock and a Shop.Reach of 3000: no merchant
// is in reach of its spot. The Oren gatekeeper takes it to Giran for
// giranFare, the Giran one back; Oren's smith sells the Two-Handed Sword,
// Giran's the Titan Sword, beyond Shop.Reach of the bot standing at the
// Giran landing but within it of the Giran gatekeeper, and Giran's
// armorer, nearer, a leather shirt.
func newAnyTownBrain(t *testing.T, adena int32, items ...Item) *Brain {
	t.Helper()
	worn := Item{ObjectID: 300, TemplateID: zweihander, Count: 1, Equipped: true, BodySlot: partLRHand}
	b := newTripBrain(t, append(items, worn, adenaStack(adena))...)
	b.world.Self.ClassID = classDestroyer
	b.world.Apply(SkillList{Skills: []KnownSkill{{ID: expertiseSkill, Level: 1, Passive: true}}}, t0)
	b.persona.Gear.Buy, b.persona.Gear.Equip = true, true
	b.persona.Shop.Restock = nil
	b.persona.Shop.Soulshots, b.persona.Shop.Spiritshots = ShotStock{}, ShotStock{}
	b.persona.Potions = nil
	b.persona.Shop.Reach = 3000
	shops, cheapest := indexShops([]datapack.BuyList{
		{ID: 1, NPCID: orenSmith, Products: []datapack.Product{{ItemID: twoHanded, Price: 967000}}},
		{ID: 2, NPCID: giranSmith, Products: []datapack.Product{{ItemID: titanSword, Price: 1400000}}},
		{ID: 3, NPCID: giranArmorer, Products: []datapack.Product{{ItemID: leatherShirt22, Price: 2430}}},
	})
	gear, shopGear := indexGear(anyTownTemplates, cheapest)
	m := b.cfg.Travel
	m.shops, m.cheapest, m.gear, m.shopGear = shops, cheapest, gear, shopGear
	m.spawns = map[int32][]Point{
		orenSmith:    {{X: 4000, Y: 2500}},
		giranSmith:   {{X: 16000, Y: 10500}},
		giranArmorer: {{X: 16000, Y: 7000}},
	}
	m.gatekeepers = []Gatekeeper{
		{npcID: townGK, at: orenTown, dests: []Destination{{index: 3, at: giranTown, price: giranFare}}},
		{npcID: giranGK, at: giranTown, dests: []Destination{{index: 1, at: orenTown, price: giranFare}}},
	}
	return b
}

// TestGearTown checks the town a supply trip fetches the gear goal from
// and whether the adena pays it there: the plan ranks the Titan Sword only
// Giran sells first, the trip goes there with the gatekeeper's fare paid
// on top of the price; a nearest town that sells the goal stays the choice
// with no fare; the cheapest fare among the towns that sell it; none the
// gatekeepers reach within Travel.MaxPrice, or a bot with karma, is not
// paid; a goal no town sells is priced as before, at the nearest.
func TestGearTown(t *testing.T) {
	const rich = 300_000_000
	tests := []struct {
		name     string
		adena    int32
		setup    func(b *Brain)
		wantTown Point
		wantPaid bool
	}{
		{name: "Oren Destroyer: the Titan Sword in Giran", adena: rich, wantTown: giranTown, wantPaid: true},
		{
			name: "the nearest town sells the goal: stays", adena: rich, wantPaid: true,
			setup: func(b *Brain) {
				b.cfg.Travel.spawns[giranSmith] = append(b.cfg.Travel.spawns[giranSmith], Point{X: 4000, Y: -2500})
			},
		},
		{
			name: "the cheapest fare of two towns that sell it", adena: rich, wantTown: Point{X: 8000, Y: 8000}, wantPaid: true,
			setup: func(b *Brain) {
				m := b.cfg.Travel
				m.gatekeepers = append(m.gatekeepers, Gatekeeper{npcID: 30081, at: Point{X: 8000, Y: 8000}})
				m.gatekeepers[0].dests = append(m.gatekeepers[0].dests, Destination{index: 4, at: Point{X: 8000, Y: 8000}, price: giranFare - 1})
				m.spawns[giranSmith] = append(m.spawns[giranSmith], Point{X: 8000, Y: 9000})
			},
		},
		{name: "the fare counted: one short", adena: 1400000 + giranFare - 1, setup: keepNoFloor, wantTown: giranTown},
		{name: "the fare counted: paid", adena: 1400000 + giranFare, setup: keepNoFloor, wantTown: giranTown, wantPaid: true},
		{name: "no fare: the price pays at the nearest", adena: 1400000, wantPaid: true, setup: func(b *Brain) {
			keepNoFloor(b)
			b.cfg.Travel.spawns[giranSmith] = append(b.cfg.Travel.spawns[giranSmith], Point{X: 4000, Y: -2500})
		}},
		{name: "fare above Travel.MaxPrice", adena: rich, setup: func(b *Brain) { b.persona.Travel.MaxPrice = giranFare - 1 }},
		{name: "no gatekeeper goes there", adena: rich, setup: func(b *Brain) { b.cfg.Travel.gatekeepers[0].dests = nil }},
		{name: "karma: no gatekeeper", adena: rich, setup: func(b *Brain) { b.world.Self.Karma = 100 }},
		{
			name: "no town sells it: the nearest, as before", adena: rich, wantPaid: true,
			setup: func(b *Brain) { b.cfg.Travel.spawns[giranSmith] = []Point{{X: 40000, Y: 40000}} },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newAnyTownBrain(t, tt.adena)
			if tt.setup != nil {
				tt.setup(b)
			}
			if goal := b.shopGoal(); !reflect.DeepEqual(goal, []int32{titanSword}) {
				t.Fatalf("shopGoal = %v, want the Titan Sword", goal)
			}
			town, paid := b.gearTown()
			if town != tt.wantTown || paid != tt.wantPaid {
				t.Fatalf("gearTown = %v %v, want %v %v", town, paid, tt.wantTown, tt.wantPaid)
			}
			if got := b.gearPaid(); got != tt.wantPaid {
				t.Fatalf("gearPaid = %v, want %v", got, tt.wantPaid)
			}
		})
	}
}

// keepNoFloor leaves the gear tier no floor: the adena pays the goal and
// the fare only.
func keepNoFloor(b *Brain) {
	b.persona.Shop.KeepAdena, b.persona.Gear.KeepAdena = 0, 0
}

// TestGearTownTrip checks the supply trip of a farmer with no Scroll of
// Escape whose gear goal Giran sells: it walks to the Oren gatekeeper on a
// trip that lands in Giran. One whose nearest town sells the goal walks
// there, no gatekeeper taken.
func TestGearTownTrip(t *testing.T) {
	tests := []struct {
		name     string
		setup    func(b *Brain)
		wantTown Point
		wantGate bool
	}{
		{name: "Oren Destroyer: to Giran", wantTown: giranTown, wantGate: true},
		{
			name: "the nearest town sells it: stays", wantTown: orenTown,
			setup: func(b *Brain) {
				b.cfg.Travel.spawns[giranSmith] = append(b.cfg.Travel.spawns[giranSmith], Point{X: 4000, Y: -2500})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newAnyTownBrain(t, 300_000_000)
			if tt.setup != nil {
				tt.setup(b)
			}
			rule, a := b.decide(at(time.Minute))
			v := &b.supplyTrip
			if rule != "supply" || a.kind != ActMove || v.cause != causeGear || v.town != tt.wantTown || v.gate != tt.wantGate {
				t.Fatalf("decide = rule %q action %d, trip cause %d to %v gate %v: want a gear trip's move to %v, gate %v",
					rule, a.kind, v.cause, v.town, v.gate, tt.wantTown, tt.wantGate)
			}
			if tt.wantGate && (!b.trip.v.active() || b.trip.dest.index != 3 || b.trip.dest.price != giranFare) {
				t.Fatalf("travel trip %v to destination %d at %d: want the Oren gatekeeper's to Giran", b.trip.v.active(), b.trip.dest.index, b.trip.dest.price)
			}
		})
	}
}

// TestGearTownEscape checks a trip for the Giran goal with a Scroll of
// Escape: the recall's landing in Oren does not end it, and it goes on by
// the Oren gatekeeper to Giran, where the landing ends it as an arrival.
func TestGearTownEscape(t *testing.T) {
	b := newAnyTownBrain(t, 300_000_000, soeStack(1))
	now := at(time.Minute)
	if rule, a := decideSend(t, b, now); rule != "supply" || a.kind != ActUseItem || a.item != scrollOfEscape {
		t.Fatalf("decide = rule %q action %d item %d, want the scroll read", rule, a.kind, a.item)
	}
	if b.supplyTrip.goal != giranTown {
		t.Fatalf("trip goal = %v, want Giran", b.supplyTrip.goal)
	}
	b.world.Objects = map[int32]*Object{}
	// The first decision searched for a merchant in reach and found none, which
	// a landing ends the wait of (#1451): the Oren smith is within reach of the
	// landing, and a visit there would come before the hop. The shop is kept
	// out of this test, which is the trip's.
	b.shop.nextAt = now.Add(time.Hour)
	land := now.Add(21 * time.Second)
	if err := b.handle([]Event{TeleportToLocation{ObjectID: selfID, Pos: Point{X: 5500}}}, land); err != nil {
		t.Fatal(err)
	}
	if !b.supplyTrip.active() || !b.supplyTrip.walk || b.prep.armed {
		t.Fatalf("after the Oren landing: trip active %v walk %v, preparation armed %v: want it going on, not arrived",
			b.supplyTrip.active(), b.supplyTrip.walk, b.prep.armed)
	}
	rule, a := b.decide(land.Add(time.Second))
	if rule != "supply" || a.kind != ActMove || !b.supplyTrip.gate || b.trip.dest.index != 3 {
		t.Fatalf("decide = rule %q action %d, gate %v destination %d: want a move to the gatekeeper to Giran", rule, a.kind, b.supplyTrip.gate, b.trip.dest.index)
	}
	b.trip.step = tripGone
	if err := b.handle([]Event{TeleportToLocation{ObjectID: selfID, Pos: giranTown}}, land.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if b.supplyTrip.active() || !b.prep.armed {
		t.Fatalf("after the Giran landing: trip active %v, preparation armed %v: want it arrived", b.supplyTrip.active(), b.prep.armed)
	}
}

// TestGearTownShop checks the shop visit in the goal's town: the bot at
// the Giran landing visits the smith selling the goal, spawned beyond
// Shop.Reach of it but within it of the town's gatekeeper, before the
// nearer armorer selling another gear piece.
func TestGearTownShop(t *testing.T) {
	b := newAnyTownBrain(t, 300_000_000)
	b.world.Self.move = StopAt(Point{X: 16000, Y: 5500})
	if !b.startShop(at(time.Minute)) {
		t.Fatal("startShop = false, want a visit")
	}
	if b.shop.v.npcID != giranSmith {
		t.Fatalf("visit to %d, want the Titan Sword's smith %d", b.shop.v.npcID, giranSmith)
	}
}

package botclient

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The multisell trip's town tests (#913, #925): the bot farms by Oren
// (newShadowBrain's and newLuxuryBrain's origin, Oren's gatekeeper at
// orenTown), whose gatekeeper takes it to Giran for giranFare and to Aden
// for adenFare; the list's NPCs stand in Giran, beyond Shop.Reach of the
// bot.
const (
	adenGK   int32 = 30082
	adenFare int32 = 15000
	// shadowNPC2 opens the shadow list for levels 46 to 51.
	shadowNPC2 int32 = 30085
	// shadowPaid is the rental's price past newShadowBrain's gear floor.
	shadowPaid int32 = shadowPrice + 10000
)

var (
	adenTown   = Point{X: -16000, Y: 8000}
	giranNPCAt = Point{X: 16000, Y: 9000}
	adenNPCAt  = Point{X: -16000, Y: 9000}
	orenNPCAt  = Point{X: 4000, Y: 1000}
	inReachNPC = Point{X: 2000}
)

// withTowns gives b's travel map the Oren, Giran and Aden gatekeepers, a
// Shop.Reach of 3000, and gear buys on.
func withTowns(b *Brain) {
	b.persona.Gear.Buy = true
	b.persona.Shop.Reach = 3000
	b.cfg.Travel.gatekeepers = []Gatekeeper{
		{npcID: townGK, at: orenTown, dests: []Destination{{index: 3, at: giranTown, price: giranFare}, {index: 4, at: adenTown, price: adenFare}}},
		{npcID: giranGK, at: giranTown, dests: []Destination{{index: 1, at: orenTown, price: giranFare}}},
		{npcID: adenGK, at: adenTown, dests: []Destination{{index: 1, at: orenTown, price: adenFare}}},
	}
	b.towns, b.fares = nil, nil
}

// newRentalTownBrain is newShadowBrain's bot by Oren (withTowns), merchant
// 30084 renting in Giran, its merchant's armor left out of the gear plan:
// no gear goal comes first.
func newRentalTownBrain(t *testing.T, items ...Item) *Brain {
	t.Helper()
	b := newShadowBrain(t, items...)
	withTowns(b)
	m := b.cfg.Travel
	m.spawns[shadowNPC] = []Point{giranNPCAt}
	m.shopGear = slices.DeleteFunc(m.shopGear, func(id int32) bool {
		return id == leatherShirt22 || id == woodenGaiters || id == leatherHelmet
	})
	return b
}

// TestRentalTown checks the supply trip of a rental due (#913): to the
// town renting at the bot's level its gatekeepers take it to for the
// least adena, the fare paid on top of the rental from the adena past the
// gear floor; none while a live shadow weapon is held, a renewal included,
// with a merchant in reach, its merchant shunned, karma, or a fare past
// Travel.MaxPrice; home with no gatekeeper when the nearest town rents.
func TestRentalTown(t *testing.T) {
	const rich = 200000
	tests := []struct {
		name     string
		items    []Item
		setup    func(b *Brain)
		wantTown Point
		wantPaid bool
	}{
		{name: "Giran rents", items: []Item{adenaStack(rich), shWornArtisan}, wantTown: giranTown, wantPaid: true},
		{
			name: "the cheaper fare of two renting towns", items: []Item{adenaStack(rich), shWornArtisan}, wantTown: adenTown, wantPaid: true,
			setup: func(b *Brain) {
				b.cfg.Travel.gatekeepers[0].dests[1].price = giranFare - 1
				b.cfg.Travel.spawns[shadowNPC] = append(b.cfg.Travel.spawns[shadowNPC], adenNPCAt)
			},
		},
		{
			name: "only the band's merchant", items: []Item{adenaStack(rich), shWornArtisan}, wantTown: giranTown, wantPaid: true,
			setup: func(b *Brain) {
				b.cfg.Travel.gatekeepers[0].dests[1].price = giranFare - 1
				l := b.cfg.Travel.multisells[shadowSword][0].list
				l.reach = append(l.reach, MultisellReach{npc: shadowNPC2, minLevel: 46, maxLevel: 51})
				b.cfg.Travel.spawns[shadowNPC2] = []Point{adenNPCAt}
			},
		},
		{
			name: "the nearest town rents: home", items: []Item{adenaStack(rich), shWornArtisan}, wantPaid: true,
			setup: func(b *Brain) { b.cfg.Travel.spawns[shadowNPC] = append(b.cfg.Travel.spawns[shadowNPC], orenNPCAt) },
		},
		{
			name: "a merchant in reach: the errand rents", items: []Item{adenaStack(rich), shWornArtisan},
			setup: func(b *Brain) { b.cfg.Travel.spawns[shadowNPC] = append(b.cfg.Travel.spawns[shadowNPC], inReachNPC) },
		},
		{name: "a live shadow weapon worn", items: []Item{adenaStack(rich), shKeptArtisan, wornShadow(200)}},
		{name: "renewal due: decided at a visit", items: []Item{adenaStack(rich), shKeptArtisan, wornShadow(100)}},
		{name: "one carried unworn", items: []Item{adenaStack(rich), shWornArtisan, spareShadow()}},
		{name: "the fare counted: one short", items: []Item{adenaStack(shadowPaid + giranFare - 1), shWornArtisan}},
		{name: "the fare counted: paid", items: []Item{adenaStack(shadowPaid + giranFare), shWornArtisan}, wantTown: giranTown, wantPaid: true},
		{
			name: "the merchant shunned", items: []Item{adenaStack(rich), shWornArtisan},
			setup: func(b *Brain) { b.shadow.shunned.set(shadowNPC, t0.Add(visitShunFor)) },
		},
		{
			name: "fare above Travel.MaxPrice", items: []Item{adenaStack(rich), shWornArtisan},
			setup: func(b *Brain) { b.persona.Travel.MaxPrice = giranFare - 1 },
		},
		{name: "karma", items: []Item{adenaStack(rich), shWornArtisan}, setup: func(b *Brain) { b.world.Self.Karma = 100 }},
		{name: "told to follow", items: []Item{adenaStack(rich), shWornArtisan}, setup: func(b *Brain) { b.orders.follow = 1 }},
		{
			name: "multisell out of the feature set", items: []Item{adenaStack(rich), shWornArtisan},
			setup: func(b *Brain) { b.persona.Features = DefaultPersona().Features &^ featureSet(FeatureMultisell) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newRentalTownBrain(t, tt.items...)
			if tt.setup != nil {
				tt.setup(b)
			}
			if _, paid := b.goalTown(); paid {
				t.Fatal("a gear goal paid")
			}
			town, paid := b.gearTown()
			if town != tt.wantTown || paid != tt.wantPaid {
				t.Fatalf("gearTown = %v %v, want %v %v", town, paid, tt.wantTown, tt.wantPaid)
			}
			if got := b.supplyCause() == causeGear; got != tt.wantPaid {
				t.Fatalf("supplyCause gear = %v, want %v", got, tt.wantPaid)
			}
		})
	}
}

// TestRentalTownRest checks a visit that rented nothing rests the trip
// too: no trip to Giran again until shadowRest is over, read on the
// brain's clock.
func TestRentalTownRest(t *testing.T) {
	b := newRentalTownBrain(t, adenaStack(200000), shWornArtisan)
	b.shadow.v.npcID = shadowNPC
	b.shadow.shun(t0)
	clock := b.clock.(*fakeClock)
	for _, step := range []struct {
		after    time.Duration
		wantTown Point
		wantPaid bool
	}{
		{after: 0},
		{after: shadowRest - time.Second},
		{after: time.Second, wantTown: giranTown, wantPaid: true},
	} {
		clock.Advance(step.after)
		if town, paid := b.gearTown(); town != step.wantTown || paid != step.wantPaid {
			t.Fatalf("at %v: gearTown = %v %v, want %v %v", clock.Now().Sub(t0), town, paid, step.wantTown, step.wantPaid)
		}
	}
}

// TestExchangeTown checks the supply trip of a ready luxury exchange
// (#925): a bot by Oren goes to Giran's luxury shop, the row taking no
// adena, the fare paid from the adena past the gear floor; none with the
// NPC in reach, while the exchange rests, with its NPC shunned, with no
// exchange ready, or with karma.
func TestExchangeTown(t *testing.T) {
	tests := []struct {
		name     string
		adena    int32
		crystals bool
		setup    func(b *Brain)
		wantTown Point
		wantPaid bool
	}{
		{name: "by Oren: Giran", adena: giranFare, crystals: true, wantTown: giranTown, wantPaid: true},
		{name: "the fare one short", adena: giranFare - 1, crystals: true},
		{
			name: "the NPC in reach: no travel", adena: giranFare, crystals: true,
			setup: func(b *Brain) {
				b.cfg.Travel.spawns[luxuryMerchant] = append(b.cfg.Travel.spawns[luxuryMerchant], inReachNPC)
			},
		},
		{
			name: "the nearest town has one: home", adena: 0, crystals: true, wantPaid: true,
			setup: func(b *Brain) {
				b.cfg.Travel.spawns[luxuryMerchant] = append(b.cfg.Travel.spawns[luxuryMerchant], orenNPCAt)
			},
		},
		{name: "resting", adena: giranFare, crystals: true, setup: func(b *Brain) { b.exchange.end(t0, exchangeRest) }},
		{
			name: "the NPC shunned", adena: giranFare, crystals: true,
			setup: func(b *Brain) { b.exchange.shunned.set(luxuryMerchant, t0.Add(visitShunFor)) },
		},
		{name: "no exchange ready", adena: giranFare},
		{name: "karma", adena: giranFare, crystals: true, setup: func(b *Brain) { b.world.Self.Karma = 100 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := []Item{adenaStack(tt.adena)}
			if tt.crystals {
				items = append(items, crystalCStack(luxuryC), dualCrystalStack(luxuryD))
			}
			b := newLuxuryBrain(t, items...)
			withTowns(b)
			keepNoFloor(b)
			b.cfg.Travel.spawns[luxuryMerchant] = []Point{giranNPCAt}
			if tt.setup != nil {
				tt.setup(b)
			}
			if _, paid := b.goalTown(); paid {
				t.Fatal("a gear goal paid")
			}
			town, paid := b.gearTown()
			if town != tt.wantTown || paid != tt.wantPaid {
				t.Fatalf("gearTown = %v %v, want %v %v", town, paid, tt.wantTown, tt.wantPaid)
			}
		})
	}
}

// cHood is a C helmet no merchant sells: the luxury list of
// TestMultisellTownOrder makes it.
const cHood int32 = 9001

// TestMultisellTownOrder checks the order of a supply trip's causes
// (gearTown, docs/multisell.md section 4): a gear goal paid comes first,
// then a shadow rental due, then a ready exchange. The bot by Oren rents
// in Giran; the gear goal's merchant and the luxury NPC stand in Aden.
func TestMultisellTownOrder(t *testing.T) {
	tests := []struct {
		name     string
		setup    func(t *testing.T, b *Brain)
		wantTown Point
	}{
		{
			name: "a paid gear goal before the rental", wantTown: adenTown,
			setup: func(t *testing.T, b *Brain) {
				b.cfg.Travel.spawns[gearMerchant] = []Point{adenNPCAt}
				b.cfg.Travel.shopGear = shadowBrainShopGear(t)
				if town, paid := b.goalTown(); town != adenTown || !paid {
					t.Fatalf("goalTown = %v %v, want Aden paid", town, paid)
				}
			},
		},
		{
			name: "the rental before a ready exchange", wantTown: giranTown,
			setup: func(t *testing.T, b *Brain) {
				withHoodExchange(b)
				b.cfg.Travel.spawns[luxuryMerchant] = []Point{adenNPCAt}
				if town, ok := b.exchangeTown(t0); town != adenTown || !ok {
					t.Fatalf("exchangeTown = %v %v, want Aden paid", town, ok)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newRentalTownBrain(t, adenaStack(200000), shWornArtisan, crystalCStack(luxuryC), dualCrystalStack(luxuryD))
			tt.setup(t, b)
			if town, ok := b.rentalTown(t0); town != giranTown || !ok {
				t.Fatalf("rentalTown = %v %v, want Giran paid", town, ok)
			}
			if town, paid := b.gearTown(); town != tt.wantTown || !paid {
				t.Fatalf("gearTown = %v %v, want %v paid", town, paid, tt.wantTown)
			}
		})
	}
}

// shadowBrainShopGear is newShadowBrain's shopGear, its merchant's armor
// in the gear plan.
func shadowBrainShopGear(t *testing.T) []int32 {
	t.Helper()
	return newShadowBrain(t).cfg.Travel.shopGear
}

// withHoodExchange gives b's travel map a luxury list making cHood from
// Crystal C and D, opened by merchant 30097.
func withHoodExchange(b *Brain) {
	m := b.cfg.Travel
	m.prices = crystalRefs
	all := make(map[int32]datapack.Item, len(gearTemplates)+len(shadowTemplates)+1)
	for _, src := range []map[int32]datapack.Item{gearTemplates, shadowTemplates} {
		for id, it := range src {
			all[id] = it
		}
	}
	all[cHood] = datapack.Item{ID: cHood, Type: "Armor", BodyPart: "head", Grade: 2, Price: 300000, Stats: datapack.Stats{PDef: 50}}
	m.gear, _ = indexGear(all, m.cheapest)
	row := datapack.MultisellRow{
		Ingredients: []datapack.MultisellItem{{ItemID: crystalC, Count: luxuryC}, {ItemID: crystalD, Count: luxuryD}},
		Products:    []datapack.MultisellItem{{ItemID: cHood, Count: 1}},
	}
	list := &multisellList{
		name: luxuryLists[0], id: luxuryListID, rows: []datapack.MultisellRow{row},
		reach: []MultisellReach{{npc: luxuryMerchant, bypasses: []string{"multisell " + luxuryLists[0]}}},
	}
	m.multisells[cHood] = []MultisellSource{{list: list}}
	m.luxuryGear = indexExchangeGear(m.multisells, m.gear, luxuryLists...)
}

package botclient

import (
	"slices"
	"testing"
	"time"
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
	b.cfg.Travel.gatekeepers = []gatekeeper{
		{npcID: townGK, at: orenTown, dests: []destination{{index: 3, at: giranTown, price: giranFare}, {index: 4, at: adenTown, price: adenFare}}},
		{npcID: giranGK, at: giranTown, dests: []destination{{index: 1, at: orenTown, price: giranFare}}},
		{npcID: adenGK, at: adenTown, dests: []destination{{index: 1, at: orenTown, price: adenFare}}},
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
				l.reach = append(l.reach, multisellReach{npc: shadowNPC2, minLevel: 46, maxLevel: 51})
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
// NPC in reach, while the exchange rests, with no exchange ready, or with
// karma.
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

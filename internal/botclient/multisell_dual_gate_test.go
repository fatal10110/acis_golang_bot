package botclient

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestDualMerchantGoal checks the gear goal as merchants sell it
// (merchantGoal) for a planned dual: with the Crystal D carried it is the
// missing swords, the gear town paid and the shop visit to the sword
// merchant; with Crystal D still to buy from a store it is nothing, no
// supply trip for it.
func TestDualMerchantGoal(t *testing.T) {
	tests := []struct {
		name   string
		items  []Item
		listed bool
		want   []int32
	}{
		{name: "crystals carried", items: []Item{adenaStack(2000000), dualCrystalStack(dualCrystals)}, want: []int32{artisansSword, artisansSword}},
		{name: "crystals carried, one sword too", items: []Item{adenaStack(2000000), dualCrystalStack(dualCrystals), dualArtisan1}, want: []int32{artisansSword}},
		{name: "crystals to buy", items: []Item{adenaStack(2000000)}, listed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newDualBrain(t, tt.items...)
			if tt.listed {
				b.listings.prices = map[int32]int64{crystalD: 99}
			}
			if goal := b.shopGoal(); !slices.Equal(goal, []int32{dualSword}) || !b.viaExchange(dualSword) {
				t.Fatalf("shopGoal = %v (via 1001 %v), want the dual", goal, b.viaExchange(dualSword))
			}
			if got := b.merchantGoal(b.shopGoal()); !slices.Equal(got, tt.want) {
				t.Fatalf("merchantGoal = %v, want %v", got, tt.want)
			}
			if _, paid := b.gearTown(); paid != (tt.want != nil) {
				t.Fatalf("gearTown paid = %v, want %v", paid, tt.want != nil)
			}
			if tt.want == nil {
				return
			}
			if !b.startShop(at(time.Second)) || b.shop.v.npcID != gearMerchant {
				t.Fatalf("shop visit to %d, want the sword merchant %d", b.shop.v.npcID, gearMerchant)
			}
		})
	}
}

// TestDualAdenaGate checks the adena a received list 1001 row shows: a
// taxed row is chosen only when the adena past the gear tier's floor pays
// it, else the blacksmith is shunned and nothing goes out; an untaxed row
// takes no adena, so it is chosen even with the adena below the floor.
func TestDualAdenaGate(t *testing.T) {
	tests := []struct {
		name   string
		keep   int32 // GearPolicy.KeepAdena; the bot carries 100000
		shown  int32 // the row's adena, 0 for none
		choose bool
	}{
		{name: "untaxed, adena past the floor", choose: true},
		{name: "untaxed, adena below the floor", keep: 1000000, choose: true},
		{name: "taxed, paid past the floor", keep: 50000, shown: 50000, choose: true},
		{name: "taxed, above the adena past the floor", keep: 50000, shown: 60000},
		{name: "taxed, adena below the floor", keep: 1000000, shown: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newDualBrain(t, dualReadyItems()...)
			b.persona.Shop.KeepAdena, b.persona.Gear.KeepAdena = 0, tt.keep
			if _, ok := b.exchangeReady(); !ok {
				t.Fatal("no exchange ready with every ingredient carried")
			}
			dualVisit(t, b)
			dualStep(t, b, at(time.Second), actBypass, nil)
			b.handleOne(t, dualLinkPage, at(2*time.Second))
			dualStep(t, b, at(2*time.Second), actBypass, nil)
			shown := dualShown(dualCrystals)
			if tt.shown > 0 {
				e := &shown.Entries[1]
				e.Ingredients = append(e.Ingredients, msIn(adenaID, tt.shown))
			}
			b.handleOne(t, shown, at(3*time.Second))
			end := at(3 * time.Second)
			if tt.choose {
				dualStep(t, b, end, actMultiSellChoose, botwire.EncodeMultiSellChoose(dualListID, 2, 1))
				return
			}
			if a, ok := b.ruleExchange(end); ok || b.exchange.v.active() {
				t.Fatalf("ruleExchange = %d %v, visit %+v, want it over with nothing chosen", a.kind, ok, b.exchange.v)
			}
			if !b.exchange.shunned.held(dualSmith, end) || !b.exchange.restUntil.Equal(end.Add(exchangeRest)) {
				t.Fatalf("blacksmith shunned %v, rest until %v, want both", b.exchange.shunned.held(dualSmith, end), b.exchange.restUntil)
			}
			if b.exchange.refused[b.cfg.Travel.multisellSources(dualSword)[0]] {
				t.Fatal("the row refused for good over its adena")
			}
		})
	}
}

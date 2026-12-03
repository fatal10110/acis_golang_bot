package botclient

import (
	"slices"
	"testing"
	"time"
)

// The sale scrolls' town tests (#920): the gear town tests' Oren farmer
// (newAnyTownBrain) carries the Artisan's Sword's scroll for sale, and the
// market board's towns are Oren and Giran, the Oren gatekeeper taking it
// to Giran for giranFare, under the scroll's salePrice.
const saleTownWs int32 = 0x7a01 // the Giran workshop's owner

// newSaleTownBrain is the Oren farmer carrying the sale scroll and adena,
// buying no gear and keeping no adena floor, on a board of Oren and Giran
// with a workshop listing l in each town of at (owner saleTownWs, then
// the next ids), and the HP potions it carried at its spot gone: a supply
// trip is due (causePotions).
func newSaleTownBrain(t *testing.T, adena int32, l marketListing, at ...Point) (*Brain, *StoreRegistry) {
	t.Helper()
	b := withSale(newAnyTownBrain(t, adena, lootStack(saleScrollObj, artisanScroll, 1)))
	b.persona.Gear.Buy = false
	keepNoFloor(b)
	b.persona.Potions = []int32{lesserHealingPotion}
	b.supplyTrip.potions = true
	r := NewStoreRegistry([]Point{orenTown, giranTown}, nil, 5, 150)
	b.cfg.Market = r
	for i, p := range at {
		claim, ok := r.claim(p, true)
		l.kind, l.owner = storeManufacture, saleTownWs+int32(i)
		if !ok || !r.publish(claim, l, t0) {
			t.Fatalf("workshop listing at %v not published", p)
		}
	}
	return b, r
}

// TestSaleTown checks the town a supply trip takes a sale scroll to
// (saleTown): Giran when only a Giran workshop may buy it and its price
// pays the fare there; the trip's own town otherwise, as for an Oren
// workshop that may buy it, a Giran one that lists its recipe or is two
// craft levels short, a fare at or over the price, under the adena or past
// Travel.MaxPrice, a bot with karma, or the sale option off.
func TestSaleTown(t *testing.T) {
	tests := []struct {
		name    string
		adena   int32
		listing marketListing
		at      []Point
		setup   func(b *Brain)
		want    Point
	}{
		{name: "a Giran workshop buys it", want: giranTown},
		{name: "an Oren workshop buys it too", at: []Point{giranTown, orenTown}},
		{name: "no workshop on the board", at: []Point{}},
		{
			name:    "the Giran workshop lists its recipe",
			listing: marketListing{createItem: 3, craft: []marketCraftRow{{recipe: artisanRecipe, product: artisansSword, fee: 1000}}},
		},
		{name: "the Giran workshop two levels short", listing: marketListing{createItem: 2}},
		{name: "a fare at or over the price", setup: func(b *Brain) { b.cfg.Travel.prices[artisanScroll] = giranFare }},
		{name: "adena under the fare", adena: giranFare - 1},
		{name: "no fare within MaxPrice", setup: func(b *Brain) { b.persona.Travel.MaxPrice = giranFare - 1 }},
		{name: "karma", setup: func(b *Brain) { b.world.Self.Karma = 100 }},
		{name: "the sale off", setup: func(b *Brain) { b.persona.Project.SellScrolls = false }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			adena, l, at := tt.adena, tt.listing, tt.at
			if adena == 0 {
				adena = 100_000
			}
			if l.createItem == 0 && l.craft == nil {
				l = saleListing
			}
			if at == nil {
				at = []Point{giranTown}
			}
			b, _ := newSaleTownBrain(t, adena, l, at...)
			if tt.setup != nil {
				tt.setup(b)
			}
			if got := b.saleTown(at0()); got != tt.want {
				t.Fatalf("saleTown = %v, want %v", got, tt.want)
			}
		})
	}
}

// at0 is the sale town tests' time, past the listings' publication.
func at0() time.Time { return at(time.Minute) }

// TestSaleTownTrip checks the supply trip of the Oren farmer whose HP
// potions are gone: with only a Giran workshop buying its sale scroll it
// walks to the Oren gatekeeper on a trip that lands in Giran; with an Oren
// workshop buying it, it walks home to Oren. The gear goal's trip keeps
// the gear goal's town: with the Titan Sword the nearest town sells, it
// walks home to Oren though only Giran buys the scroll.
func TestSaleTownTrip(t *testing.T) {
	tests := []struct {
		name      string
		adena     int32
		at        []Point
		setup     func(b *Brain)
		wantCause tripCause
		wantTown  Point
		wantGate  bool
	}{
		{name: "only Giran buys it: to Giran", at: []Point{giranTown}, wantCause: causePotions, wantTown: giranTown, wantGate: true},
		{name: "Oren buys it: home", at: []Point{giranTown, orenTown}, wantCause: causePotions, wantTown: orenTown},
		{
			name: "a gear trip to the nearest town: home", adena: 300_000_000, at: []Point{giranTown},
			wantCause: causeGear, wantTown: orenTown,
			setup: func(b *Brain) {
				b.persona.Gear.Buy = true
				b.persona.Potions, b.supplyTrip.potions = nil, false
				b.cfg.Travel.spawns[giranSmith] = append(b.cfg.Travel.spawns[giranSmith], Point{X: 4000, Y: -2500})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			adena := tt.adena
			if adena == 0 {
				adena = 100_000
			}
			b, _ := newSaleTownBrain(t, adena, saleListing, tt.at...)
			if tt.setup != nil {
				tt.setup(b)
			}
			if got := b.saleTown(at0()); tt.wantCause == causeGear && got != giranTown {
				t.Fatalf("saleTown = %v, want Giran's", got)
			}
			rule, a := b.decide(at0())
			v := &b.supplyTrip
			if rule != "supply" || a.kind != actMove || v.cause != tt.wantCause || v.town != tt.wantTown || v.gate != tt.wantGate {
				t.Fatalf("decide = rule %q action %d, trip cause %d to %v gate %v: want a cause %d trip's move to %v, gate %v",
					rule, a.kind, v.cause, v.town, v.gate, tt.wantCause, tt.wantTown, tt.wantGate)
			}
			if tt.wantGate && (!b.trip.v.active() || b.trip.dest.index != 3 || b.trip.dest.price != giranFare) {
				t.Fatalf("travel trip %v to destination %d at %d: want the Oren gatekeeper's to Giran", b.trip.v.active(), b.trip.dest.index, b.trip.dest.price)
			}
		})
	}
}

// TestSaleTownPost checks the arrival in Giran: the sale is posted there,
// naming the Giran workshop that may buy the scroll, and holds the bot;
// with no Giran workshop that may buy it (gone, or listing the recipe)
// nothing is posted and nothing holds the bot in Giran.
func TestSaleTownPost(t *testing.T) {
	listed := marketListing{createItem: 3, craft: []marketCraftRow{{recipe: artisanRecipe, product: artisansSword, fee: 1000}}}
	tests := []struct {
		name    string
		listing marketListing
		at      []Point
		want    bool
	}{
		{name: "a Giran workshop buys it", listing: saleListing, at: []Point{giranTown}, want: true},
		{name: "the Giran workshop gone", listing: saleListing},
		{name: "the Giran workshop lists its recipe", listing: listed, at: []Point{giranTown}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, r := newSaleTownBrain(t, 100_000, tt.listing, tt.at...)
			b.world.Self.move = stopAt(giranTown)
			b.townArrival()
			now := at0()
			_, held := b.ruleHandover(now)
			if held != tt.want || (b.hand.id != 0) != tt.want {
				t.Fatalf("held %v hand-over %+v, want posted and held %v", held, b.hand, tt.want)
			}
			if !tt.want {
				return
			}
			e, ok := b.boardHandover(b.hand.id, now)
			giran, _ := r.town(giranTown)
			if !ok || b.hand.sale != artisanScroll || e.town != giran || !slices.Equal(e.crafters, []int32{saleTownWs}) || e.price != salePrice {
				t.Fatalf("hand-over %+v board %+v, want the scroll's sale in Giran naming its workshop", b.hand, e)
			}
		})
	}
}

package botclient_test

// The specs of a workshop past its load and of a refused purchase (#1725,
// #1727, docs/new-brain/workshop.md "Unload" and docs/new-brain/shop.md
// "Refused requests"), on the new brain: the present brain neither unloads the
// bag nor holds a refused item.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

func init() {
	registerSpecs(TestSpecWorkshopUnloads, TestSpecWorkshopSellsToUnload, TestSpecShopRefusedBuy)
}

// The unload's cast: a thing the bot keeps and does not use, and three swords,
// the product of a learned recipe.
const (
	loadIdle        int32 = 9900
	loadIdleObj     int32 = 220
	loadSwordObj    int32 = 210
	loadIdleWeight  int32 = 4000
	loadSwordWeight int32 = 5000
	loadMax         int32 = 100000
)

// loadConfig is workshopConfig with a keeper in town, the weights of the unload's
// cast, the idle item on the keep list and no gear to wear: the fixture's swords
// have no stats, so a gear errand that wears gear would wear any of them next.
func loadConfig(at *botclient.Point) botclient.BrainConfig {
	cfg := workshopConfig(at)
	cfg.Persona.Shop.Keep = []int32{loadIdle}
	cfg.Persona.Gear = botclient.GearPolicy{}
	botclient.SetWeights(cfg.Travel, map[int32]int32{loadIdle: loadIdleWeight, botclient.WorkshopSword: loadSwordWeight})
	return cfg
}

// loadSelf is the workshop's UserInfo at load of loadMax.
func loadSelf(load int32) botclient.Event {
	self := me(botclient.DwarvenFighterID, 20, 0)
	self.Load, self.MaxLoad = load, loadMax
	return self
}

// loadBag is three swords and the idle item.
func loadBag() []botclient.Item {
	bag := []botclient.Item{stack(loadIdleObj, loadIdle, 1)}
	for i := range int32(3) {
		bag = append(bag, stack(loadSwordObj+i, botclient.WorkshopSword, 1))
	}
	return bag
}

// Features: workshop, warehouse.
//
// A workshop whose bag is at two fifths of its weight limit or more deposits in
// its town spell until it is under that: first what it keeps and does not use,
// then the products, so a bag past the half-speed band leaves the spell under it,
// and so does one just under the band, which no purchase fits.
func TestSpecWorkshopUnloads(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the present brain unloads nothing")
	}
	idle := botwire.WarehouseRow{Object: loadIdleObj, Count: 1}
	sword := func(i int32) botwire.WarehouseRow { return botwire.WarehouseRow{Object: loadSwordObj + i, Count: 1} }
	for _, tt := range []struct {
		name  string
		load  int32
		wears bool
		want  []botwire.WarehouseRow
	}{
		{name: "past the band", load: 52000, want: []botwire.WarehouseRow{idle, sword(0), sword(1)}},
		{name: "just under the band", load: 49900, want: []botwire.WarehouseRow{idle, sword(0), sword(1)}},
		{name: "swords the gear errand wears next stay", load: 52000, wears: true, want: []botwire.WarehouseRow{idle}},
		{name: "under two fifths", load: 39000},
	} {
		t.Run(tt.name, func(t *testing.T) {
			at := botclient.Point{X: 7000}
			cfg := loadConfig(&at)
			if tt.wears {
				cfg.Persona.Gear = workshopConfig(&at).Persona.Gear
			}
			s := workshopLooks(t, cfg, at, loadBag(), nil, loadSelf(tt.load))
			if tt.want == nil {
				for _, f := range s.played(3 * time.Minute) {
					if f.Rule == "warehouse" {
						t.Fatalf("the warehouse rule wrote %x with room in the bag", f.Frame)
					}
				}
				return
			}
			s.keeperVisit(3*time.Minute, "DepositP")
			s.feed(botclient.WarehouseDepositList{Type: 1, Items: depositItems(loadBag())})
			depositWant(t, s.withdrawFrame(time.Minute), tt.want...)
		})
	}
}

// Features: workshop, shop.
//
// A workshop whose town spell's bag wants unloading sells what junk it has,
// though it is less than its sale takes on its own.
func TestSpecWorkshopSellsToUnload(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the present brain unloads nothing")
	}
	for _, tt := range []struct {
		name  string
		load  int32
		visit bool
	}{
		{"past two fifths", 45000, true},
		{"under it", 10000, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := workshopConfig(nil)
			botclient.AddShops(cfg.Travel, nil, datapack.BuyList{ID: grocerList, NPCID: grocerNPC, Products: []datapack.Product{{ItemID: 9998, Price: 1}}})
			s := workshopEnter(t, cfg, workshopBook(), append([]botclient.Item{adena(10000)}, junk(1)...), loadSelf(tt.load),
				botclient.NPCInfo{ObjectID: grocerID, NPCID: grocerNPC, Pos: botclient.Point{X: 100}})
			n := 0
			for _, f := range s.played(10 * time.Second) {
				if f.Rule == "shop" {
					n++
				}
			}
			if (n > 0) != tt.visit {
				t.Fatalf("%d frames of the shop, want a visit %v", n, tt.visit)
			}
		})
	}
}

// Features: shop.
//
// A purchase the server refuses, with a system message for its quantity, weight,
// slots or adena or in silence, is asked again at the next visit, not at once;
// refused again, only twice as long after.
func TestSpecShopRefusedBuy(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the present brain reads no refusal and holds no item")
	}
	click := botwire.ClientAction{ObjectID: grocerID}
	buyPage := botwire.ClientRequestBypassToServer{Command: buyLink(grocerID, grocerList)}
	potionBuy := buy(grocerList, botwire.BuyRow{Item: botclient.LesserPotion, Count: 20})
	for _, tt := range []struct {
		name string
		msg  int32
	}{
		{"slots full", 129}, {"not enough adena", 279}, {"over the weight limit", 422}, {"over the quantity", 1036}, {"unanswered", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := atMerchantPage(t, shopConfig(t), carrying(adena(5000), potions(0), spirits(100)))
			refused := func() {
				t.Helper()
				s.wantShop(5*time.Second, buyPage)
				s.feed(potionWindow)
				s.wantShop(5*time.Second, potionBuy)
				if tt.msg != 0 {
					s.feed(botclient.SystemMessage{ID: tt.msg})
				}
			}
			// The answered refusal ends the visit at once, the silent one after the
			// reply timeout.
			var wait time.Duration
			if tt.msg == 0 {
				wait = botclient.ShopReplyTimeout
			}
			for _, hold := range []time.Duration{botclient.ShopRetry, 2 * botclient.ShopRetry} {
				refused()
				if n := s.visits(wait + hold - 2*time.Second); n != 0 {
					t.Fatalf("%d frames of the shop in the %s after the refusal, want none", n, hold)
				}
				// No later: an answered refusal is not waited out.
				s.wantShop(6*time.Second, click)

				s.feed(merchantPage(grocerID, grocerList))
			}
		})
	}
}

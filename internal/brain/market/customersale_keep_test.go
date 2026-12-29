package market

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The gear of the sale keeps (#1677): three swords and a shadow one, a chest the bot wears
// and a set it buys towards, and the D soulshot with the recipe that crafts it.
const (
	keepWeak     = int32(93001) // SWORD, P. Atk 10
	keepStrong   = int32(93002) // SWORD, P. Atk 60
	keepShadow   = int32(93003) // SWORD, P. Atk 80, a shadow weapon
	keepShotty   = int32(93004) // SWORD grade D, one soulshot a swing
	keepArmor    = int32(93005) // LIGHT chest, P. Def 100
	keepSetChest = int32(93006) // LIGHT chest, P. Def 10, of a set
	keepSetLegs  = int32(93007) // LIGHT legs, P. Def 10, of the set
	keepShot     = int32(1463)  // Soulshot D, which no merchant sells
	keepRecipe   = int32(500)
)

// keepDP is datapackOf with the gear above.
func keepDP() *datapack.Datapack {
	dp := datapackOf()
	sword := func(id int32, grade int, pAtk float64) datapack.Item {
		return datapack.Item{ID: id, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD", Grade: grade, Price: 1000, Weight: 1, Stats: datapack.Stats{PAtk: pAtk}}
	}
	armor := func(id int32, part string, pDef float64) datapack.Item {
		return datapack.Item{ID: id, Type: "Armor", BodyPart: part, Kind: "LIGHT", Price: 1000, Weight: 1, Stats: datapack.Stats{PDef: pDef}}
	}
	shadow := sword(keepShadow, 0, 80)
	shadow.Duration = 120
	shotty := sword(keepShotty, 1, 50)
	shotty.Soulshots = 1
	dp.Items[keepWeak], dp.Items[keepStrong], dp.Items[keepShadow], dp.Items[keepShotty] = sword(keepWeak, 0, 10), sword(keepStrong, 0, 60), shadow, shotty
	dp.Items[keepArmor], dp.Items[keepSetChest], dp.Items[keepSetLegs] = armor(keepArmor, "chest", 100), armor(keepSetChest, "chest", 10), armor(keepSetLegs, "legs", 10)
	dp.ArmorSets = map[int32]datapack.ArmorSet{keepSetChest: {Name: "Kept Set", Chest: keepSetChest, Legs: keepSetLegs, SkillID: 1}}
	dp.BuyLists[0].Products = append(dp.BuyLists[0].Products, datapack.Product{ItemID: keepSetChest, Price: 1000}, datapack.Product{ItemID: keepSetLegs, Price: 1000})
	dp.Recipes[keepRecipe] = datapack.Recipe{ID: keepRecipe, Level: 1, SuccessRate: 100, Dwarven: true, Materials: []datapack.Ingredient{{ItemID: thread, Count: 1}}, Product: datapack.Ingredient{ItemID: keepShot, Count: 156}}
	dp.Prices[keepShot] = 7
	return dp
}

// TestSaleItemsGearKeeps posts no customer sale of a piece gear keeps (#1677): the weapon a
// shadow weapon replaced, an upgrade not yet put on and a piece of the set bought towards. A
// spare beside them still sells; a template with one kept copy does not, the hand-over giving
// any copy of it.
func TestSaleItemsGearKeeps(t *testing.T) {
	for _, tc := range []struct {
		name  string
		items []botclient.Item
		want  []int32
	}{
		{name: "kept for the shadow weapon's expiry, the spare sells", items: []botclient.Item{keepWorn(301, keepShadow), keepCarried(302, keepStrong), keepCarried(303, keepWeak)}, want: []int32{keepWeak}},
		{name: "two copies, one kept", items: []botclient.Item{keepWorn(301, keepShadow), keepCarried(302, keepStrong), keepCarried(303, keepStrong)}},
		{name: "not yet put on", items: []botclient.Item{keepWorn(301, keepWeak), keepCarried(302, keepStrong)}},
		{name: "replaced", items: []botclient.Item{keepWorn(301, keepStrong), keepCarried(302, keepWeak)}, want: []int32{keepWeak}},
		{name: "of the set bought towards", items: []botclient.Item{keepWorn(301, keepArmor), keepCarried(302, keepSetChest)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRigDP(t, keepDP(), nil, append(tc.items, adena(100000))...)
			r.useGear()
			r.p.Gear.SetBonus = 10
			if got := r.m.saleItems(); !slices.Equal(got, tc.want) {
				t.Errorf("saleItems = %v, want %v", got, tc.want)
			}
		})
	}
}

// keepWorn is template id of keepDP worn as object obj, keepCarried one carried.
func keepWorn(obj, id int32) botclient.Item {
	it := keepCarried(obj, id)
	it.Equipped = true
	return it
}

func keepCarried(obj, id int32) botclient.Item {
	gi := botclient.NewTravelMap(keepDP(), botclient.DefaultSupplyConfig())
	g, ok := gi.Gear()[id]
	if !ok {
		g = gi.ShadowWeapons()[id]
	}
	return botclient.Item{ObjectID: obj, TemplateID: id, Count: 1, BodySlot: g.Part()}
}

// TestDemandStockedShots has a customer that carries a unit of its shots, one craft's batch,
// say so on its demand piece, so no customer sale names it (#1677); under a unit it is named
// again. The hunt totals read the piece alike either way.
func TestDemandStockedShots(t *testing.T) {
	type totals struct {
		price int64
		open  bool
	}
	seen := make(map[totals]bool)
	for _, tc := range []struct {
		name    string
		carried int32
		stocked bool
	}{
		{name: "none"},
		{name: "one short of a batch", carried: 155},
		{name: "a batch", carried: 156, stocked: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items := []botclient.Item{keepWorn(301, keepShotty), adena(100000)}
			if tc.carried > 0 {
				items = append(items, botclient.Item{ObjectID: 302, TemplateID: keepShot, Count: tc.carried})
			}
			r := newRigDP(t, keepDP(), nil, items...)
			r.useGear()
			r.m.d.Shots = shots.New(shots.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Meter: r.meter})
			pieces := r.m.demandPieces()
			i := slices.IndexFunc(pieces, func(p botclient.DemandPiece) bool { return p.Item() == keepShot })
			if i < 0 {
				t.Fatalf("demand %v, want the shot", pieces)
			}
			p := pieces[i]
			if p.Units() != 156 || p.Pays() <= 0 || p.Stocked() != tc.stocked {
				t.Fatalf("shot piece: units %d, pays %d, stocked %v; want 156 units paid, stocked %v", p.Units(), p.Pays(), p.Stocked(), tc.stocked)
			}

			reg := twoTowns()
			reg.SetDemand(selfID, []botclient.DemandPiece{p})
			other := newRigDP(t, keepDP(), nil)
			other.w.Self.ObjectID, other.cfg.Market = holder, reg
			if _, named := other.m.itemOffers(keepShot, 0, t0)[selfID]; named == tc.stocked {
				t.Errorf("a sale of the shot names the customer: %v, stocked %v", named, tc.stocked)
			}
			for _, h := range other.m.huntTotals(t0) {
				seen[totals{price: h.price, open: h.open}] = true
			}
		})
	}
	if len(seen) != 1 {
		t.Errorf("hunt totals differ with the stock: %v", seen)
	}
}

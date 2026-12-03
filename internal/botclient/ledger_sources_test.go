package botclient

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The ledger source fixtures' NPC and recipe (DH8).
const (
	srcNPC         int32 = 20951
	srcArrowRecipe int32 = 9701
	srcArrowScroll int32 = 9702
	srcBot         int32 = 151
)

// sourcePiece is the piece of n units of id a customer carrying adena
// publishes at tier t: its reference price, bounded so the units take at
// most the adena past the tier's floor.
func sourcePiece(b *Brain, id int32, n int32, adena int64, t tier) wantPiece {
	left := max(adena-b.floor(t), 0)
	return wantPiece{item: id, units: n, price: min(int64(b.cfg.Travel.prices[id]), left/int64(n))}
}

// sourceMarket gives b object id srcBot and a market board over its travel
// map, built after the map's sources are set (the ledger index is).
func sourceMarket(b *Brain) *StoreRegistry {
	b.world.Self.ObjectID = srcBot
	r := NewStoreRegistry(nil, b.cfg.Travel, 5, 150)
	b.cfg.Market = r
	return r
}

// arrowSource sets how the travel map's bone arrows come: sold by a
// spawned NPC, crafted, dropped, or none of them.
func arrowSource(m *TravelMap, sold, crafted, dropped bool) {
	m.prices = map[int32]int32{boneArrow: 3, woodenArrow: 2}
	m.spawnedSold = map[int32]bool{boneArrow: sold, woodenArrow: true}
	if crafted {
		m.recipes = map[int32]datapack.Recipe{srcArrowRecipe: {
			ID: srcArrowRecipe, ScrollID: srcArrowScroll, Level: 1, SuccessRate: 100, Dwarven: true,
			Product: datapack.Ingredient{ItemID: boneArrow, Count: 500},
		}}
	}
	if dropped {
		m.drops = map[int32][]itemDrop{srcNPC: {{item: boneArrow, each: 0.3}}}
	}
}

// TestLedgerSourceArrows (DH8): a D-grade bow's arrows the shop errand
// would buy are published, with their units, only when a craft or a drop
// makes them; an arrow a spawned NPC sells is never published, so never
// hunted, whatever else makes it.
func TestLedgerSourceArrows(t *testing.T) {
	const adena = 100000
	tests := []struct {
		name                   string
		items                  []Item
		sold, crafted, dropped bool
		units                  int32 // 0: nothing published
		source                 LedgerSource
	}{
		{name: "NPC-sold arrow, also crafted and dropped", items: []Item{wornStrongBow}, sold: true, crafted: true, dropped: true},
		{name: "crafted arrow", items: []Item{wornStrongBow}, crafted: true, units: 1000, source: SourceCrafted},
		{name: "dropped arrow, a few carried", items: []Item{wornStrongBow, boneArrowsOf(150)}, dropped: true, units: 850, source: SourceDropped},
		{name: "dropped arrow, enough carried", items: []Item{wornStrongBow, boneArrowsOf(200)}, dropped: true},
		{name: "no source", items: []Item{wornStrongBow}},
		{name: "no bow", items: []Item{wornSword}, crafted: true, dropped: true},
		{name: "no-grade bow, its arrow NPC-sold", items: []Item{wornShortBow}, crafted: true, dropped: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newArcherBrain(t, 1, append(tt.items, adenaStack(adena))...)
			arrowSource(b.cfg.Travel, tt.sold, tt.crafted, tt.dropped)
			r := sourceMarket(b)
			var want []wantPiece
			if tt.units > 0 {
				want = []wantPiece{sourcePiece(b, boneArrow, tt.units, adena, tierSupplies)}
			}
			if got := b.sourcePieces(); !reflect.DeepEqual(got, want) {
				t.Fatalf("sourcePieces = %+v, want %+v", got, want)
			}
			b.publishDemand(t0)
			if got := r.board.sources[srcBot]; !reflect.DeepEqual(got, want) {
				t.Fatalf("board sources %+v, want %+v", got, want)
			}
			r.rebuildLedger(t0)
			it, ok := r.Ledger().Item(boneArrow)
			if ok != (tt.units > 0) {
				t.Fatalf("ledger bone arrows %+v, %v; want listed %v", it, ok, tt.units > 0)
			}
			if ok && (it.Units != int64(tt.units) || it.Outstanding != int64(tt.units) || it.Source != tt.source) {
				t.Fatalf("ledger bone arrows %+v, want %d %v", it, tt.units, tt.source)
			}
			if _, ok := r.Ledger().Item(woodenArrow); ok {
				t.Fatal("ledger lists the NPC-sold wooden arrows")
			}
		})
	}
}

// TestLedgerSourceEnchant (DH8): the plain enchant scrolls the worn graded
// pieces lack to their safe level (+3, +4 for full-body armor, Risk or
// not), less the scrolls of their kind and grade carried, are published
// only for a scroll a drop makes; a scroll a spawned NPC sells, or one
// nothing makes, is not.
func TestLedgerSourceEnchant(t *testing.T) {
	const adena = 1000000
	weapon := func(e uint16) Item { return enchanted(enchWeaponObj, artisansSword, partRHand, e) }
	body := func(e uint16) Item { return enchanted(enchBodyObj, salamanderMail, partFullArmor, e) }
	boots := func(e uint16) Item { return enchanted(enchBootsObj, leatherBoots, partFeet, e) }
	tests := []struct {
		name        string
		items       []Item
		risk        bool
		armorSource string // "sold" (the default), "dropped" or "none"
		want        map[int32]int32
	}{
		{name: "weapon +0, no scroll", items: []Item{weapon(0)}, want: map[int32]int32{scrollWD: 3}},
		{name: "weapon +1, a plain one carried", items: []Item{weapon(1), scrollStack(enchScrollObj, scrollWD, 1)}, want: map[int32]int32{scrollWD: 1}},
		{name: "weapon +2, a blessed one carried", items: []Item{weapon(2), scrollStack(enchBlessObj, blessedScrollWD, 1)}},
		{name: "weapon +0, a C scroll carried", items: []Item{weapon(0), scrollStack(enchScrollObj, scrollWC, 5)}, want: map[int32]int32{scrollWD: 3}},
		{name: "weapon at +3", items: []Item{weapon(3)}},
		{name: "weapon at +3 with Risk: the safe level bounds it", items: []Item{weapon(3)}, risk: true},
		{name: "weapon +2 with Risk", items: []Item{weapon(2)}, risk: true, want: map[int32]int32{scrollWD: 1}},
		{name: "armor, its scroll NPC-sold", items: []Item{body(0), boots(1)}},
		{name: "armor, its scroll dropped", items: []Item{body(0), boots(1)}, armorSource: "dropped", want: map[int32]int32{scrollAD: 4 + 2}},
		{name: "armor, its scroll made by nothing", items: []Item{body(0), boots(1)}, armorSource: "none"},
		{name: "full armor at +4", items: []Item{body(4)}, armorSource: "dropped"},
		{name: "a carried weapon", items: []Item{carried(enchWeaponObj, artisansSword, partRHand)}},
		{name: "a no-grade weapon", items: []Item{wornAt(enchWeaponObj, longSword, partRHand)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newEnchantBrain(t, append(tt.items, adenaStack(adena))...)
			b.persona.Enchant.Risk = tt.risk
			m := b.cfg.Travel
			m.prices = map[int32]int32{scrollWD: 50000, scrollAD: 6000}
			m.spawnedSold = map[int32]bool{scrollAD: tt.armorSource == ""}
			m.drops = map[int32][]itemDrop{srcNPC: {{item: scrollWD, each: 0.001}}}
			if tt.armorSource != "none" {
				m.drops[srcNPC] = append(m.drops[srcNPC], itemDrop{item: scrollAD, each: 0.001})
			}
			r := sourceMarket(b)
			var want []wantPiece
			for _, id := range []int32{scrollWD, scrollAD} {
				if n := tt.want[id]; n > 0 {
					want = append(want, sourcePiece(b, id, n, adena, tierGear))
				}
			}
			if got := b.sourcePieces(); !reflect.DeepEqual(got, want) {
				t.Fatalf("sourcePieces = %+v, want %+v", got, want)
			}
			b.publishDemand(t0)
			r.rebuildLedger(t0)
			for _, id := range []int32{scrollWD, scrollAD} {
				it, ok := r.Ledger().Item(id)
				if n := tt.want[id]; ok != (n > 0) || ok && (it.Units != int64(n) || it.Source != SourceDropped) {
					t.Errorf("ledger scroll %d %+v, %v; want %d dropped", id, it, ok, n)
				}
			}
		})
	}
}

// TestLedgerSourceCrystals (DH8): the Crystal C and D a planned luxury
// exchange lacks (exchangeOffer.short) are published: no spawned NPC sells
// them, the workshops crystallize both (SourceCrystallized, Crystal C from
// a list 1001 dual, #982), so the ledger counts them, never hunted.
func TestLedgerSourceCrystals(t *testing.T) {
	tests := []struct {
		name  string
		items []Item
		c, d  int32
	}{
		{name: "adena pays", items: []Item{adenaStack(2000000)}, c: luxuryC, d: luxuryD},
		{name: "some Crystal C carried", items: []Item{adenaStack(2000000), crystalCStack(2)}, c: luxuryC - 2, d: luxuryD},
		{name: "every crystal carried", items: []Item{adenaStack(2000000), crystalCStack(luxuryC), dualCrystalStack(luxuryD)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newLuxuryBrain(t, tt.items...)
			b.listings.prices = map[int32]int64{crystalC: 1000, crystalD: 300}
			r := sourceMarket(b)
			var want []wantPiece
			if tt.d > 0 {
				want = append(want, sourcePiece(b, crystalD, tt.d, 2000000, tierGear))
			}
			if tt.c > 0 {
				want = append(want, sourcePiece(b, crystalC, tt.c, 2000000, tierGear))
			}
			if got := b.sourcePieces(); !reflect.DeepEqual(got, want) {
				t.Fatalf("sourcePieces = %+v, want %+v", got, want)
			}
			r.setSources(srcBot, want)
			r.rebuildLedger(t0)
			for _, p := range want {
				it, ok := r.Ledger().Item(p.item)
				if !ok || it.Units != int64(p.units) || it.Source != SourceCrystallized || it.Recipe != 0 || len(it.Monsters) != 0 {
					t.Errorf("ledger crystal %d %+v, %v; want %d crystallized", p.item, it, ok, p.units)
				}
			}
		})
	}
}

// TestLedgerSourcePacing (DH8): a customer computes its source pieces once
// per demandGap of its clock and sends them only when they changed; they
// go with the bot (StoreRegistry.leave) and move no board version.
func TestLedgerSourcePacing(t *testing.T) {
	const adena = 100000
	b := newArcherBrain(t, 1, wornStrongBow, adenaStack(adena))
	arrowSource(b.cfg.Travel, false, true, false)
	r := sourceMarket(b)
	version := r.board.version
	full := []wantPiece{sourcePiece(b, boneArrow, 1000, adena, tierSupplies)}
	b.publishDemand(t0)
	if got := r.board.sources[srcBot]; !reflect.DeepEqual(got, full) {
		t.Fatalf("board sources at t0 %+v, want %+v", got, full)
	}
	arrows := boneArrowsOf(150)
	b.world.Inventory.Items[arrows.ObjectID] = arrows
	b.publishDemand(t0.Add(demandGap - time.Second))
	if got := r.board.sources[srcBot]; !reflect.DeepEqual(got, full) {
		t.Fatalf("board sources within the gap %+v, want the t0 ones", got)
	}
	some := []wantPiece{sourcePiece(b, boneArrow, 850, adena, tierSupplies)}
	b.publishDemand(t0.Add(demandGap))
	if got := r.board.sources[srcBot]; !reflect.DeepEqual(got, some) {
		t.Fatalf("board sources after the gap %+v, want %+v", got, some)
	}
	delete(r.board.sources, srcBot)
	b.publishDemand(t0.Add(2 * demandGap))
	if got, ok := r.board.sources[srcBot]; ok {
		t.Fatalf("unchanged pieces sent again: %+v", got)
	}
	r.setSources(srcBot, some)
	if r.board.version != version {
		t.Fatalf("board version %d, want %d: only the ledger reads the sources", r.board.version, version)
	}
	r.leave(srcBot)
	if got, ok := r.board.sources[srcBot]; ok {
		t.Fatalf("sources %+v kept after the bot left", got)
	}
}

// TestLedgerSourceWorkshopBatch (DH8): a workshop with a Crystal C batch
// due (crystalExchange, #982) publishes no source piece, though the ledger
// counts the batch's Crystal D: sourcePieces skips a batch, and
// publishDemand leaves the board's sources to customers.
func TestLedgerSourceWorkshopBatch(t *testing.T) {
	b := crystalCBrain(t, 2)
	r := sourceMarket(b)
	o, ok := b.plannedExchange()
	if !ok || !o.batch || o.crystals[0] == 0 {
		t.Fatalf("planned exchange %+v, %v; want a Crystal C batch taking Crystal D", o, ok)
	}
	if !r.index.sourced(crystalD) {
		t.Fatal("ledger index does not source Crystal D")
	}
	if got := b.sourcePieces(); got != nil {
		t.Fatalf("sourcePieces = %+v, want none for the batch", got)
	}
	b.publishDemand(t0)
	if got, ok := r.board.sources[b.world.Self.ObjectID]; ok {
		t.Fatalf("workshop published sources %+v", got)
	}
}

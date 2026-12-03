package botclient

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestLedgerHuntWorth checks a ledger item's hunt worth (D59, DH4): the
// highest price a buyer posted, a workshop's want, a project's price, a
// customer's demand piece's most and a next-grade piece's pays (not its
// most); none for what a craft chain adds (the product's recipe scroll and
// its lacking drop) and none for a bought item, whatever its posted price.
func TestLedgerHuntWorth(t *testing.T) {
	in := ledgerInput{
		marketView: marketView{
			demand: []marketDemand{
				{customer: 1, demandPiece: demandPiece{item: ldProduct, most: 1000, pays: 1000, recipe: ldRecipe, units: 1}},
				{customer: 2, demandPiece: demandPiece{item: soulOre, most: 50, pays: 50, units: 1}},
			},
			wants: []marketWant{{owner: 70, wantPiece: wantPiece{item: ldScroll1804, units: 1, price: 7000}}},
		},
		projects: []marketWant{{owner: 8, wantPiece: wantPiece{item: ldMatA, units: 3, price: 35}}},
		grade:    []marketGrade{{customer: 3, gradePiece: gradePiece{item: ldSetLegs, most: 20000, pays: 8000}}},
	}
	l := buildLedger(&in, newLedgerIndex(ledgerTravel()), t0)
	for _, tt := range []struct {
		item int32
		hunt int64
	}{
		{ldScroll1804, 7000},
		{ldMatA, 35},
		{ldProduct, 1000},
		{ldSetLegs, 8000},
		{ldScroll, 0},
		{ldMatB, 0},
		{soulOre, 0},
	} {
		it, ok := l.Item(tt.item)
		if !ok || it.Hunt != tt.hunt {
			t.Errorf("item %d: hunt %d (on the ledger %v), want %d", tt.item, it.Hunt, ok, tt.hunt)
		}
		if got := l.huntWorth(tt.item); got != tt.hunt {
			t.Errorf("item %d: huntWorth %d, want %d", tt.item, got, tt.hunt)
		}
	}
	if it, _ := l.Item(ldSetLegs); it.Worth != 20000 {
		t.Errorf("set legs worth %d, want its most 20000: Worth ranks, Hunt hunts", it.Worth)
	}
	var none *Ledger
	if none.huntWorth(ldScroll1804) != 0 || none.Orders(nil, 20, true, nil) != nil {
		t.Error("a nil ledger has hunt worth or orders")
	}
}

// ordersSpot is a spot named name of count monsters npc of level beside
// one other monster: its template's share of the spawns is count/(count+1).
func ordersSpot(name string, npc int32, level, count int) datapack.Spot {
	s := datapack.Spot{Maker: name}
	s.Monsters = []datapack.Mob{{NPCID: npc, Level: level, Count: count}, {NPCID: 29999, Level: level, Count: 1}}
	return s
}

// TestLedgerOrders checks the hunt orders (DH4): a kill's worth is the
// count a kill times the drop share at the attacker level times the hunt
// worth, capped by the units outstanding, so it falls as units fill (a
// listing supplies them) and the order leaves with none outstanding; spoil
// worth counts only for a spoiler; a level 37 attacker on level 24
// monsters gets a tenth; each order lists its spots with the template's
// share and the spot's event, and an item of no hunt worth makes none.
func TestLedgerOrders(t *testing.T) {
	m := ledgerTravel()
	m.drops[ldDropNPC] = []itemDrop{{item: ldMatB, each: 2}}
	ix := newLedgerIndex(m)
	spots := []datapack.Spot{
		ordersSpot("drops", ldDropNPC, 20, 3),
		ordersSpot("orcs", ldOrcNPC, 20, 1),
		ordersSpot("bugs", ldBugNPC, 20, 1),
		ordersSpot("low bugs", ldBugNPC, 24, 1),
	}
	spots[2].Event = "ssq_event"
	board := func(units int32, listed int32) ledgerInput {
		in := ledgerInput{
			marketView: marketView{wants: []marketWant{{owner: 70, wantPiece: wantPiece{item: ldMatB, units: units, price: 90}}}},
			grade:      []marketGrade{{customer: 3, gradePiece: gradePiece{item: ldSetLegs, most: 20000, pays: 8000}}},
		}
		if listed > 0 {
			in.listings = []marketListing{{owner: 50, sell: []marketSellRow{{item: ldMatB, count: listed, price: 80}}}}
		}
		return in
	}
	worth := func(os []HuntOrder, npc int32) (HuntOrder, bool) {
		i := slices.IndexFunc(os, func(o HuntOrder) bool { return o.NPC == npc })
		if i < 0 {
			return HuntOrder{}, false
		}
		return os[i], true
	}
	t.Run("units fill", func(t *testing.T) {
		for _, tt := range []struct {
			units, listed int32
			drop          float64
		}{
			{5, 0, 2 * 90},
			{5, 4, 1 * 90},
			{5, 5, 0},
		} {
			in := board(tt.units, tt.listed)
			o, ok := worth(buildLedger(&in, ix, t0).Orders(spots, 20, false, nil), ldDropNPC)
			if tt.drop == 0 {
				if ok {
					t.Errorf("%d of %d listed: order %+v, want none", tt.listed, tt.units, o)
				}
				continue
			}
			if !ok || math.Abs(o.Drop-tt.drop) > 1e-9 {
				t.Errorf("%d of %d listed: drop worth %v (order %v), want %v", tt.listed, tt.units, o.Drop, ok, tt.drop)
			}
			if want := []OrderSpot{{Spot: 0, Share: 0.75}}; !slices.Equal(o.Spots, want) || o.Level != 20 {
				t.Errorf("order spots %+v level %d, want %+v at 20", o.Spots, o.Level, want)
			}
		}
	})
	in := board(5, 0)
	l := buildLedger(&in, ix, t0)
	t.Run("spoil only with a spoiler", func(t *testing.T) {
		got := l.Orders(spots, 20, false, nil)
		if _, ok := worth(got, ldBugNPC); ok {
			t.Errorf("orders %+v without a spoiler hold the bugs, whose legs only spoil", got)
		}
		orc, _ := worth(got, ldOrcNPC)
		if math.Abs(orc.Drop-0.001*8000) > 1e-9 || math.Abs(orc.Spoiled-orc.Drop) > 1e-9 {
			t.Errorf("orc order %+v, want 8 a kill, spoiled or not", orc)
		}
		got = l.Orders(spots, 20, true, nil)
		bug, ok := worth(got, ldBugNPC)
		if !ok || bug.Drop != 0 || math.Abs(bug.Spoiled-0.01*8000) > 1e-9 {
			t.Fatalf("bug order %+v (%v), want 80 a spoiled kill", bug, ok)
		}
		want := []OrderSpot{{Spot: 2, Share: 0.5, Event: "ssq_event"}, {Spot: 3, Share: 0.5}}
		if !slices.Equal(bug.Spots, want) {
			t.Errorf("bug spots %+v, want %+v: the ledger marks the Seven Signs spot and admits it", bug.Spots, want)
		}
		if i := slices.IndexFunc(got, func(o HuntOrder) bool { return o.NPC == ldDropNPC }); i != 0 {
			t.Errorf("orders %+v, want the 180 a kill drop order first", got)
		}
	})
	t.Run("a level 37 attacker", func(t *testing.T) {
		lows := []datapack.Spot{ordersSpot("low orcs", ldOrcNPC, 24, 1)}
		orc, ok := worth(l.Orders(lows, 37, false, nil), ldOrcNPC)
		if !ok || math.Abs(orc.Drop-0.1*0.001*8000) > 1e-9 {
			t.Errorf("orc order %+v (%v) at 37, want a tenth of 8", orc, ok)
		}
	})
	t.Run("open admits", func(t *testing.T) {
		got := l.Orders(spots, 20, true, func(s *datapack.Spot) bool { return s.Event == "" })
		bug, _ := worth(got, ldBugNPC)
		if want := []OrderSpot{{Spot: 3, Share: 0.5}}; !slices.Equal(bug.Spots, want) {
			t.Errorf("bug spots %+v, want %+v", bug.Spots, want)
		}
	})
}

// TestOrdersSevenSigns checks a brain admitting the orders' spots by
// spotOpen (DH4): with the 1804 want, a Necropolis monster spoiling the
// scroll four times as often is the top order on the ledger, its spot
// marked by its Seven Signs event; a non-member, which cannot farm Seven
// Signs, gets no marked spot, and its top order is the Turek War Hound
// spot.
func TestOrdersSevenSigns(t *testing.T) {
	const necro int32 = 21150
	hounds := dhSpot("hounds", 2000, dhTurek, 24)
	crypt := dhSpot("crypt", 3000, necro, 24)
	crypt.Event = "ssq_event"
	b := newDemandBrain(t, 27, hounds, crypt)
	m := b.cfg.Travel
	m.drops[necro] = indexDrops(map[int32]datapack.NPC{necro: dropsOf(datapack.DropKindSpoil, 100, dhScroll, 10, 1, 1)})[necro]
	r := NewStoreRegistry(nil, m, 5, 150)
	b.cfg.Market = r
	r.setWants(dhWorkshop, []wantPiece{{item: dhScroll, units: 1, price: dhPrice}})
	now := at(time.Second)
	r.rebuildLedger(now)
	l, spots := r.Ledger(), b.cfg.Spots.spots

	all := l.Orders(spots, 27, true, nil)
	if len(all) != 2 || all[0].NPC != necro || len(all[0].Spots) != 1 || all[0].Spots[0].Event != "ssq_event" {
		t.Fatalf("ledger orders %+v, want the Necropolis monster first on its marked spot", all)
	}
	got := l.Orders(spots, 27, true, func(s *datapack.Spot) bool { return b.spotOpen(s, now) })
	for _, o := range got {
		for _, s := range o.Spots {
			if s.Event != "" {
				t.Fatalf("a non-member's order %+v holds marked spot %+v", o, s)
			}
		}
	}
	if len(got) == 0 || got[0].NPC != dhTurek || got[0].Spots[0].Spot != 0 {
		t.Fatalf("a non-member's orders %+v, want the Turek War Hound spot first", got)
	}
	if want := 0.0248 * float64(dhPrice); math.Abs(got[0].Spoiled-want) > 1e-6 {
		t.Errorf("Turek order %v a spoiled kill, want %v", got[0].Spoiled, want)
	}
}

// TestDemandHuntLedger checks huntWants reads the want's hunt worth on the
// ledger (DH4), behind DH1's gate: none before the ledger's first build,
// the posted price once built, a new price only from the next build, and
// nothing once a workshop's stock supplies the want's unit.
func TestDemandHuntLedger(t *testing.T) {
	b := newDemandBrain(t, 27)
	r := NewStoreRegistry(nil, b.cfg.Travel, 5, 150)
	b.cfg.Market = r
	r.setWants(dhWorkshop, []wantPiece{{item: dhScroll, units: 1, price: dhPrice}})
	if w := b.huntWants()[dhScroll]; w != 0 {
		t.Fatalf("scroll worth %v before the ledger's first build, want 0", w)
	}
	r.rebuildLedger(t0)
	if w := b.huntWants()[dhScroll]; w != float64(dhPrice) {
		t.Fatalf("scroll worth %v, want the posted %d", w, dhPrice)
	}
	r.setWants(dhWorkshop, []wantPiece{{item: dhScroll, units: 1, price: 2 * dhPrice}})
	if w := b.huntWants()[dhScroll]; w != float64(dhPrice) {
		t.Fatalf("scroll worth %v before the next build, want the ledger's %d", w, dhPrice)
	}
	r.rebuildLedger(at(demandGap))
	if w := b.huntWants()[dhScroll]; w != float64(2*dhPrice) {
		t.Fatalf("scroll worth %v after the next build, want %d", w, 2*dhPrice)
	}
	r.setStock(dhWorkshop+1, []stockCount{{item: dhScroll, count: 1}})
	r.rebuildLedger(at(2 * demandGap))
	if w := b.huntWants()[dhScroll]; w != 0 {
		t.Fatalf("scroll worth %v with the want's unit in a workshop's stock, want 0", w)
	}
}

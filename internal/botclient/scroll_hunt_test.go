package botclient

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The C-grade scroll hunt's fixture (#901): the Battle Axe's recipe, scroll
// and product at the real ids, dropped at 0.03 % a kill by cMob, a monster
// of the Scavenger's band.
const (
	cScroll  int32 = 2301
	cRecipe  int32 = 194
	cProduct int32 = 160
	cMob           = toadNPC + 7
)

// newScrollBrain is newDemandBrain (the D soulshot's scroll wanted at dhPrice)
// with the C-grade axe's scroll wanted at 200,000 by the workshop too, the
// registry built over that travel map (it tracks the axe's scroll, not the
// soulshot's), a log into buf, and a spot of cMob at 3,000 against a band
// spot worth adena a kill at 1,000.
func newScrollBrain(t *testing.T, adena float64, buf *bytes.Buffer) *Brain {
	t.Helper()
	b := newDemandBrain(t, 27, dhSpot("adena", 1000, dhBandMob, 25), dhSpot("axe", 3000, cMob, 25))
	m := b.cfg.Travel
	m.recipes[cRecipe] = datapack.Recipe{
		ID: cRecipe, ScrollID: cScroll, Level: 4, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: cProduct, Count: 1},
	}
	m.craftItems = indexCraftItems(m.recipes)
	m.grades[cProduct] = 2
	m.prices[cScroll], m.prices[cProduct] = 45_800, 2_290_000
	m.itemNames = map[int32]string{cScroll: "Recipe: Battle Axe"}
	m.drops = indexDrops(map[int32]datapack.NPC{
		dhTurek: dropsOf(datapack.DropKindSpoil, 100, dhScroll, 2.48, 1, 1),
		cMob:    dropsOf(datapack.DropKindDrop, 100, cScroll, 0.03, 1, 1),
	})
	m.killValues = map[int32]float64{dhBandMob: adena, cMob: 1}
	r := NewStoreRegistry(nil, m, 5, 150)
	r.SetWants(dhWorkshop, []WantPiece{{item: dhScroll, units: 1, price: dhPrice}, {item: cScroll, units: 1, price: 200_000}})
	r.rebuildLedger(t0)
	b.cfg.Market = r
	b.cfg.log = slog.New(slog.NewTextHandler(buf, nil))
	return b
}

// huntCounts is the registry's tally of item, the zero one for none.
func huntCounts(r *StoreRegistry, item int32) ScrollHuntCount {
	for _, c := range r.ScrollHunts() {
		if c.Item == item {
			return c
		}
	}
	return ScrollHuntCount{}
}

// TestScrollHuntClaim checks the C scroll's hunt of a bot with a sale route
// (#901): the want's 200,000 at a drop of 0.03 % is 60 adena a kill, so it
// moves the spot choice only where the band's own spot is worth less (here a
// kill of 10 against one of 100), a claim taken there is tallied once and
// logged, and the D scroll's claims, which the registry does not track, are
// not tallied.
func TestScrollHuntClaim(t *testing.T) {
	tests := []struct {
		name  string
		adena float64
		spot  int
		hunts uint64
	}{
		{name: "the band's spot pays less", adena: 10, spot: 1, hunts: 1},
		{name: "the band's spot pays more", adena: 100, spot: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			b := newScrollBrain(t, tt.adena, &buf)
			if got := b.huntWants()[cScroll]; got != 200_000 {
				t.Fatalf("scroll worth %v, want the want's 200,000", got)
			}
			b.pickSpot(at(time.Second))
			if v := &b.spot; !v.held || v.idx != tt.spot {
				t.Fatalf("spot %d held %v, want %d", v.idx, v.held, tt.spot)
			}
			if got := huntCounts(b.cfg.Market, cScroll).Hunts; got != tt.hunts {
				t.Fatalf("hunts %d, want %d", got, tt.hunts)
			}
			line := buf.String()
			if logged := strings.Contains(line, `msg="hunt: scroll"`); logged != (tt.hunts > 0) {
				t.Fatalf("hunt: scroll logged %v, want %v:\n%s", logged, tt.hunts > 0, line)
			}
			if tt.hunts > 0 {
				for _, want := range []string{"item=2301", `name="Recipe: Battle Axe"`, "worth=200000", "party=false", "found=false", "hunts=1"} {
					if !strings.Contains(line, want) {
						t.Errorf("log lacks %s:\n%s", want, line)
					}
				}
			}
			if c := huntCounts(b.cfg.Market, dhScroll); c.Item != 0 {
				t.Fatalf("the D scroll's tally %+v, want none", c)
			}
		})
	}
}

// TestScrollHuntFind checks a find of the C scroll (#901): the held count
// rising marks the claim found, tallies it and logs it whatever the pacing.
func TestScrollHuntFind(t *testing.T) {
	var buf bytes.Buffer
	b := newScrollBrain(t, 10, &buf)
	r := b.cfg.Market
	b.pickSpot(at(time.Second))
	b.demandTick(at(2 * time.Second))
	b.world.Apply(ItemList{Items: []Item{{ObjectID: 900, TemplateID: cScroll, Count: 1}}}, at(3*time.Second))
	b.demandTick(at(10 * time.Second))
	if c := huntCounts(r, cScroll); c.Hunts != 1 || c.Found != 1 || c.Parties != 0 {
		t.Fatalf("tally %+v, want one hunt and one find", c)
	}
	if !strings.Contains(buf.String(), "found=true") {
		t.Fatalf("no find line:\n%s", buf.String())
	}
	rep := r.MarketReport(at(11 * time.Second))
	if len(rep.ScrollHunts) != 1 || rep.ScrollHunts[0].Found != 1 || rep.ScrollHunts[0].Name != "Recipe: Battle Axe" {
		t.Fatalf("report %+v, want the axe scroll's find", rep.ScrollHunts)
	}
}

// TestScrollHuntLogPaced checks the hunt line's pacing: the swarm logs a
// started hunt of one scroll once a scrollLogGap, the tally counts every one.
func TestScrollHuntLogPaced(t *testing.T) {
	var buf bytes.Buffer
	b := newScrollBrain(t, 10, &buf)
	r := b.cfg.Market
	for i, at := range []time.Duration{0, scrollLogGap - time.Second, scrollLogGap, scrollLogGap + time.Minute} {
		b.noteScroll(cScroll, scrollHunted, 200_000, t0.Add(at))
		if got := strings.Count(buf.String(), `msg="hunt: scroll"`); got != []int{1, 1, 2, 2}[i] {
			t.Fatalf("after hunt %d: %d lines, want %d", i, got, []int{1, 1, 2, 2}[i])
		}
	}
	if got := huntCounts(r, cScroll).Hunts; got != 4 {
		t.Fatalf("hunts %d, want 4", got)
	}
	b.noteScroll(cScroll, scrollParty, 200_000, t0.Add(scrollLogGap+2*time.Minute))
	if got := strings.Count(buf.String(), "party=true"); got != 1 {
		t.Fatalf("party lines %d, want 1 (a party formed always logs)", got)
	}
}

// TestWorkshopScrollFind checks a workshop's own find (#901): its carried
// count of a tracked scroll rising counts once, unless a hand-over it claimed
// brought it.
func TestWorkshopScrollFind(t *testing.T) {
	for _, handover := range []bool{false, true} {
		var buf bytes.Buffer
		b := newScrollBrain(t, 10, &buf)
		b.persona.Workshop = wsPolicy(time.Hour, time.Hour)
		if !b.workshops() {
			t.Fatal("not a workshop")
		}
		b.workshopFinds(at(time.Second))
		if handover {
			b.hand.claim = 7
		}
		b.world.Apply(ItemList{Items: []Item{{ObjectID: 900, TemplateID: cScroll, Count: 1}}}, at(2*time.Second))
		b.workshopFinds(at(3 * time.Second))
		b.hand.claim = 0
		b.workshopFinds(at(4 * time.Second))
		want := uint64(1)
		if handover {
			want = 0
		}
		if got := huntCounts(b.cfg.Market, cScroll).Found; got != want {
			t.Fatalf("hand-over %v: finds %d, want %d", handover, got, want)
		}
		b.workshopFinds(at(5 * time.Minute))
		if got := huntCounts(b.cfg.Market, cScroll).Found; got != want {
			t.Fatalf("hand-over %v: finds %d after a quiet check, want %d", handover, got, want)
		}
	}
}

// TestScrollPartyHunt checks the party formed for a C scroll's order
// (#901): its leader holds the hunt's spot, which drops the scroll, and
// claims the want for the receiver; the registry tallies the party once and
// the line says so.
func TestScrollPartyHunt(t *testing.T) {
	band, low := testSpot("band", 1000, 0, 32, 35, 9), testSpot("axe", 3000, 0, 22, 24, 9)
	b := newLeadSpotBrain(t, 34, []PartyMember{mate(abelID, 34)}, band, low)
	m := &TravelMap{itemNames: map[int32]string{cScroll: "Recipe: Battle Axe"}, grades: map[int32]int{cProduct: 2}}
	m.recipes = map[int32]datapack.Recipe{cRecipe: {
		ID: cRecipe, ScrollID: cScroll, Level: 4, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: cProduct, Count: 1},
	}}
	r := NewStoreRegistry(nil, m, 5, 150)
	var buf bytes.Buffer
	b.cfg.Market, b.cfg.Ground, b.cfg.log = r, NewGroundClaims(), slog.New(slog.NewTextHandler(&buf, nil))
	b.world.Party.Loot = partyLootFindersKeepers
	r.SetWants(dhWorkshop, []WantPiece{{item: cScroll, units: 30, price: 200_000}})
	b.setPartySlot(Command{Kind: CommandLead, Arg: "Abel Beth Cole", Hunt: &PartyHunt{
		NPC: cMob, Level: 24, Spot: "axe", Items: []int32{cScroll}, Receiver: leadNames[abelID],
	}})
	now := at(time.Second)
	b.pickSpot(now)
	b.partyClaims(now)
	b.partyClaims(at(2 * time.Second))
	if c := huntCounts(r, cScroll); c.Parties != 1 {
		t.Fatalf("tally %+v, want one party formed", c)
	}
	if line := buf.String(); !strings.Contains(line, "party=true") || !strings.Contains(line, "item=2301") {
		t.Fatalf("no party line:\n%s", line)
	}
}

// TestWorkshopBoardWantsC checks a workshop's want of a C-grade scroll
// (#901): a level 40 workshop with Create Item 4 aiming at a C product
// whose scroll it neither carries nor stores posts it at its worth, the
// 200,000 cap (a Flamberge is worth millions), at most the adena it holds
// past its workshop tier's floor.
func TestWorkshopBoardWantsC(t *testing.T) {
	for _, tt := range []struct {
		name  string
		over  int64
		price int64
	}{
		{name: "adena past the floor", over: 5_000_000, price: 200_000},
		{name: "little past the floor", over: 30_000, price: 30_000},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := newHuntCBrain(t, false)
			r := NewStoreRegistry(nil, b.cfg.Travel, 5, 150)
			b.cfg.Market = r
			b.world.Apply(ItemList{Items: []Item{adenaStack(int32(b.floor(tierWorkshop) + tt.over))}}, t0)
			b.demandTick(t0)
			v, _ := r.Snapshot(0, t0)
			var got []WantPiece
			for _, w := range v.wants {
				got = append(got, w.WantPiece)
			}
			if want := []WantPiece{{item: huntCScroll, units: 1, price: tt.price}}; !slices.Equal(got, want) {
				t.Fatalf("wants %+v, want %+v", got, want)
			}
		})
	}
}

// TestWorkshopScrollWithdrawn checks that a scroll a workshop takes out of
// its private warehouse is no find (#901): the warehouse counts with the
// inventory.
func TestWorkshopScrollWithdrawn(t *testing.T) {
	var buf bytes.Buffer
	b := newScrollBrain(t, 10, &buf)
	b.persona.Workshop = wsPolicy(time.Hour, time.Hour)
	b.wh.private.Known = true
	b.wh.private.Contents = []WarehouseItem{{ObjectID: 800, TemplateID: cScroll, Count: 1}}
	b.workshopFinds(at(time.Second))
	b.wh.private.Contents = nil
	b.world.Apply(ItemList{Items: []Item{{ObjectID: 900, TemplateID: cScroll, Count: 1}}}, at(2*time.Second))
	b.workshopFinds(at(3 * time.Second))
	b.workshopFinds(at(5 * time.Minute))
	if c := huntCounts(b.cfg.Market, cScroll); c.Found != 0 {
		t.Fatalf("tally %+v after a withdrawal, want no find", c)
	}
}

// TestWorkshopScrollStoredKnownLate checks that a scroll stored in the
// private warehouse is no find when the look at the warehouse comes after
// the first check (#901): a Brain is built per session, so the contents
// become known a tick after the baseline, and the known tick is a new
// baseline.
func TestWorkshopScrollStoredKnownLate(t *testing.T) {
	var buf bytes.Buffer
	b := newScrollBrain(t, 10, &buf)
	b.persona.Workshop = wsPolicy(time.Hour, time.Hour)
	b.workshopFinds(at(time.Second))
	b.wh.private.Known = true
	b.wh.private.Contents = []WarehouseItem{{ObjectID: 800, TemplateID: cScroll, Count: 1}}
	b.workshopFinds(at(2 * time.Second))
	b.workshopFinds(at(5 * time.Minute))
	if c := huntCounts(b.cfg.Market, cScroll); c.Found != 0 {
		t.Fatalf("tally %+v for a stored scroll that became known, want no find", c)
	}
	b.world.Apply(ItemList{Items: []Item{{ObjectID: 900, TemplateID: cScroll, Count: 1}}}, at(6*time.Minute))
	b.workshopFinds(at(7 * time.Minute))
	if c := huntCounts(b.cfg.Market, cScroll); c.Found != 1 {
		t.Fatalf("tally %+v after a looted scroll, want one find", c)
	}
}

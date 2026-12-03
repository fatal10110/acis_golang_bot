package botclient

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The demand hunt's fixture (DH1, #1054): the D soulshot's recipe 20 and
// its scroll 1804, the Turek War Hound 20494 that spoils it at 2.48 %, a
// toad of the bot's band worth adena, and the workshop wanting one scroll
// at dhPrice on the board.
const (
	dhScroll   int32 = 1804
	dhRecipe   int32 = 20
	dhShot     int32 = 1463
	dhTurek    int32 = 20494
	dhBandMob        = toadNPC + 6
	dhWorkshop int32 = 0x10000f01
	dhPrice    int64 = 200_000
)

// dhSpot is a spot at x of five monsters npc of level, the toads' combat.
func dhSpot(name string, x, npc int32, level int) datapack.Spot {
	s := earnSpot(name, x)
	s.MinLevel, s.MaxLevel, s.AggroLevel = level, level, level
	s.Mobs = []datapack.Mob{{NPCID: npc, Level: level, Count: 5, Combat: giantToad}}
	s.Monsters = s.Mobs
	return s
}

// newDemandBrain is a Scavenger of level at the origin picking from spots,
// selling its D-grade recipe scrolls (scrollSaleOn), the Turek spoiling the
// scroll, the band toad worth 100 adena a kill, on a board whose workshop
// wants one scroll at dhPrice, its ledger built (DH4: a bot hunts the want
// at the ledger's hunt worth).
func newDemandBrain(t *testing.T, level int32, spots ...datapack.Spot) *Brain {
	t.Helper()
	b := newSpotBrain(t, level, spots...)
	b.persona.Potions = []int32{lesserHealingPotion}
	setSquire(b, squire{level: level, pAtk: 300, pDef: 400, evasion: 60, accuracy: 60, atkSpd: 400, maxHP: 2000}, 0)
	b.world.Self.ClassID = classScavenger
	b.world.Skills[skillSpoil] = KnownSkill{ID: skillSpoil, Level: 1}
	b.world.Skills[skillSweeper] = KnownSkill{ID: skillSweeper, Level: 1}
	m := b.cfg.Travel
	m.recipes = map[int32]datapack.Recipe{dhRecipe: {
		ID: dhRecipe, ScrollID: dhScroll, Level: 1, SuccessRate: 100, Dwarven: true,
		Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 2}}, Product: datapack.Ingredient{ItemID: dhShot, Count: 156},
	}}
	m.craftItems = indexCraftItems(m.recipes)
	m.grades = map[int32]int{dhShot: 1}
	m.prices = map[int32]int32{dhScroll: 15_000, dhShot: 10}
	m.drops = indexDrops(map[int32]datapack.NPC{dhTurek: dropsOf(datapack.DropKindSpoil, 100, dhScroll, 2.48, 1, 1)})
	m.killValues = map[int32]float64{dhBandMob: 100, dhTurek: 1}
	b.persona.Workshop = WorkshopPolicy{}
	b.persona.Project.SellScrolls, b.persona.Project.SellGrade = true, 1
	r := NewStoreRegistry(nil, m, 5, 150)
	b.cfg.Market = r
	r.setWants(dhWorkshop, []wantPiece{{item: dhScroll, units: 1, price: dhPrice}})
	r.rebuildLedger(t0)
	return b
}

// dhCands are cands over every spot of b, the walk its x.
func dhCands(b *Brain) []spotCand {
	cands := make([]spotCand, len(b.cfg.Spots.spots))
	for i := range cands {
		d := float64(b.cfg.Spots.spots[i].Center.X)
		cands[i] = spotCand{i: i, d: d, line: d}
	}
	return cands
}

// TestDemandHuntRanks checks who hunts a workshop's scroll want (DH1): a
// level 27 Scavenger with a sale route values the scroll at the want's
// price times the demand weight and ranks the Turek spot, of its band,
// over its adena-best one; weight 0, the want's claims full (twice its
// units), a find by another bot, the scroll carried, a clan member whose
// crafters keep its scrolls (memberActive) or a workshop add nothing.
func TestDemandHuntRanks(t *testing.T) {
	const other1, other2 int32 = 0x10000f11, 0x10000f12
	tests := []struct {
		name  string
		edit  func(b *Brain)
		worth float64
	}{
		{name: "the want", worth: float64(dhPrice)},
		{name: "weight 2", edit: func(b *Brain) { b.cfg.Spots.SetDemand(DemandSettings{Weight: 2, Hold: time.Hour}) }, worth: 2 * float64(dhPrice)},
		{name: "weight 0", edit: func(b *Brain) { b.cfg.Spots.SetDemand(DemandSettings{Hold: time.Hour}) }},
		{name: "claims full", edit: func(b *Brain) {
			b.cfg.Market.claimWant(other1, dhScroll, false, wantClaimTTL, t0)
			b.cfg.Market.claimWant(other2, dhScroll, false, wantClaimTTL, t0)
		}},
		{name: "one claim of two", edit: func(b *Brain) {
			b.cfg.Market.claimWant(other1, dhScroll, false, wantClaimTTL, t0)
		}, worth: float64(dhPrice)},
		{name: "found by another", edit: func(b *Brain) {
			b.cfg.Market.claimWant(other1, dhScroll, true, wantClaimTTL, t0)
		}},
		{name: "carried", edit: func(b *Brain) {
			b.world.Apply(ItemList{Items: []Item{{ObjectID: 900, TemplateID: dhScroll, Count: 1}}}, t0)
		}},
		{name: "a clan member", edit: func(b *Brain) {
			b.cfg.CraftBoard = NewCraftBoard()
			b.cfg.CraftBoard.Publish(memberClan, CrafterEntry{Bot: memberCrafty, Name: "crafter", Recipes: []int32{dhRecipe}})
			b.world.Clan.ID = memberClan
			b.persona.ClanMember = true
		}},
		{name: "no sale route", edit: func(b *Brain) { b.persona.Project.SellScrolls = false }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newDemandBrain(t, 27, dhSpot("adena", 1000, dhBandMob, 25), dhSpot("turek", 3000, dhTurek, 24))
			if tt.edit != nil {
				tt.edit(b)
			}
			if got := b.huntWants()[dhScroll]; got != tt.worth {
				t.Fatalf("scroll worth %v, want %v", got, tt.worth)
			}
			want := []int{0, 1}
			if tt.worth > 0 {
				want = []int{1, 0}
			}
			if order, _ := b.claimOrder(dhCands(b), at(time.Second)); !slices.Equal(order, want) {
				t.Fatalf("claim order %v, want %v", order, want)
			}
		})
	}
}

// TestDemandLowerSpot checks the lower demand spot (DH1): a level 34
// Scavenger with a spot of its band still claims the Turek spot under its
// level window when the want pays, with a board claim on the want; it
// keeps it past spotRetry though it outlevelled it, leaves it once
// DemandSettings.Hold ran out and then values the want at nothing for the
// cooldown. The death breaker barring the Turek spot, or the bot leading a
// bot party, leaves it the band spot.
func TestDemandLowerSpot(t *testing.T) {
	spots := func() []datapack.Spot {
		return []datapack.Spot{dhSpot("band", 1000, dhBandMob, 32), dhSpot("turek", 3000, dhTurek, 24)}
	}
	t.Run("held then left", func(t *testing.T) {
		b := newDemandBrain(t, 34, spots()...)
		b.pickSpot(at(time.Second))
		v, self := &b.spot, b.world.Self.ObjectID
		if !v.held || v.idx != 1 || !v.lower || !v.demand {
			t.Fatalf("spot %d held %v lower %v demand %v, want the Turek spot for its want", v.idx, v.held, v.lower, v.demand)
		}
		if got := claimsOf(b.cfg.Market, dhScroll, at(time.Second)); !slices.Equal(got, []int32{self}) {
			t.Fatalf("want claims %v, want the bot's", got)
		}
		later := at(spotRetry + time.Minute)
		b.demandTick(later)
		if !b.outleveled() || b.repicks(later) {
			t.Fatalf("outleveled %v repicks %v past spotRetry, want the spot kept", b.outleveled(), b.repicks(later))
		}
		over := at(time.Hour + 2*time.Second)
		b.demandTick(over)
		if !b.repicks(over) {
			t.Fatal("no re-pick after demand_hold")
		}
		b.pickSpot(over)
		if !v.held || v.idx != 0 || v.demand {
			t.Fatalf("spot %d held %v demand %v after demand_hold, want the band spot", v.idx, v.held, v.demand)
		}
		if got := claimsOf(b.cfg.Market, dhScroll, over); len(got) != 0 {
			t.Fatalf("want claims %v after demand_hold, want none", got)
		}
		if w := b.huntWants()[dhScroll]; w != 0 {
			t.Fatalf("scroll worth %v in the cooldown, want 0", w)
		}
	})
	t.Run("want withdrawn", func(t *testing.T) {
		b := newDemandBrain(t, 34, spots()...)
		b.pickSpot(at(time.Second))
		if v := &b.spot; !v.held || v.idx != 1 || !v.demand {
			t.Fatalf("spot %d held %v demand %v, want the Turek spot for its want", v.idx, v.held, v.demand)
		}
		b.cfg.Market.setWants(dhWorkshop, nil)
		later := at(spotRetry + demandGap + 2*time.Second)
		b.demandTick(later)
		if !b.repicks(later) || b.demandHolds() {
			t.Fatalf("repicks %v holds %v a demandGap after the want left, want the re-pick", b.repicks(later), b.demandHolds())
		}
		if got := claimsOf(b.cfg.Market, dhScroll, later); len(got) != 0 {
			t.Fatalf("want claims %v after the want left, want none", got)
		}
	})
	t.Run("want claim lost", func(t *testing.T) {
		// The board the bot read (demandCands) had room; two other
		// hunters fill the want before its claim (claimWantsAt): the
		// lower spot goes back at once.
		const other1, other2 int32 = 0x10000f11, 0x10000f12
		b := newDemandBrain(t, 34, spots()...)
		r, now := b.cfg.Market, at(time.Second)
		stale := *b.readBoard(now)
		r.claimWant(other1, dhScroll, false, wantClaimTTL, t0)
		r.claimWant(other2, dhScroll, false, wantClaimTTL, t0)
		stale.version = r.boardVersion(now)
		b.board = stale
		b.pickSpot(now)
		if v := &b.spot; v.held || v.demand || v.lower {
			t.Fatalf("spot %d held %v demand %v lower %v, want the lower spot given back", v.idx, v.held, v.demand, v.lower)
		}
		if got := claimsOf(r, dhScroll, now); !slices.Equal(got, []int32{other1, other2}) {
			t.Fatalf("want claims %v, want only the others'", got)
		}
		if len(b.dem.claims) != 0 {
			t.Fatalf("brain claims %v, want none", b.dem.claims)
		}
	})
	tests := []struct {
		name string
		edit func(b *Brain)
	}{
		{name: "the death breaker bars it", edit: func(b *Brain) {
			for i := range 3 {
				b.spot.deaths = append(b.spot.deaths, deathMark{at: at(time.Duration(i-3) * time.Minute), npc: dhTurek})
			}
		}},
		{name: "a party leader", edit: func(b *Brain) {
			b.cfg.link = newSlotLink(standing{})
			b.setPartySlot(lead("Abel"))
			feed(t, b, 0, leadWindow(mate(abelID, 34)))
		}},
		{name: "weight 0", edit: func(b *Brain) { b.cfg.Spots.SetDemand(DemandSettings{Hold: time.Hour}) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newDemandBrain(t, 34, spots()...)
			tt.edit(b)
			b.pickSpot(at(time.Second))
			if v := &b.spot; !v.held || v.idx != 0 || v.demand {
				t.Fatalf("spot %d held %v demand %v, want the band spot", v.idx, v.held, v.demand)
			}
			if got := claimsOf(b.cfg.Market, dhScroll, at(time.Second)); len(got) != 0 {
				t.Fatalf("want claims %v, want none", got)
			}
		})
	}
}

// TestDemandFind checks a find (DH1): the held count of the wanted scroll
// rising marks the bot's claim found, which fills the want's one unit for
// the others, and the finder takes a sale trip (causeSale) instead of
// hunting it on; the sale's end gives the claim back.
func TestDemandFind(t *testing.T) {
	b := newDemandBrain(t, 27, dhSpot("adena", 1000, dhBandMob, 25), dhSpot("turek", 3000, dhTurek, 24))
	r, self := b.cfg.Market, b.world.Self.ObjectID
	b.pickSpot(at(time.Second))
	if v := &b.spot; !v.held || v.idx != 1 || v.demand {
		t.Fatalf("spot %d held %v demand %v, want the Turek spot of its band", v.idx, v.held, v.demand)
	}
	b.demandTick(at(2 * time.Second))
	if b.demandFound() {
		t.Fatal("found before any scroll")
	}
	b.world.Apply(ItemList{Items: []Item{{ObjectID: 900, TemplateID: dhScroll, Count: 1}}}, at(3*time.Second))
	b.demandTick(at(10 * time.Second))
	if !b.demandFound() || b.supplyCause() != causeSale {
		t.Fatalf("found %v cause %v, want the sale trip", b.demandFound(), b.supplyCause())
	}
	if w := b.huntWants()[dhScroll]; w != 0 {
		t.Fatalf("scroll worth %v once found, want 0", w)
	}
	const other int32 = 0x10000f11
	if r.claimWant(other, dhScroll, false, wantClaimTTL, at(11*time.Second)) {
		t.Fatal("another bot claims the want its one unit found")
	}
	b.leaveSpot()
	if got := claimsOf(r, dhScroll, at(12*time.Second)); !slices.Equal(got, []int32{self}) {
		t.Fatalf("want claims %v after leaving the spot, want the found one", got)
	}
	b.hand.sale = dhScroll
	b.dropHandover("sold")
	if got := claimsOf(r, dhScroll, at(12*time.Second)); len(got) != 0 {
		t.Fatalf("want claims %v after the sale, want none", got)
	}
}

// TestDemandTrippedFind checks a found claim a sale trip took (DH1): it
// stays through the trip and ends at the bot's next spot claim, the bot
// back from the trip.
func TestDemandTrippedFind(t *testing.T) {
	b := newDemandBrain(t, 27, dhSpot("adena", 1000, dhBandMob, 25), dhSpot("turek", 3000, dhTurek, 24))
	r, self := b.cfg.Market, b.world.Self.ObjectID
	b.pickSpot(at(time.Second))
	b.demandTick(at(2 * time.Second))
	b.world.Apply(ItemList{Items: []Item{{ObjectID: 900, TemplateID: dhScroll, Count: 1}}}, at(3*time.Second))
	b.demandTick(at(10 * time.Second))
	if !b.demandFound() {
		t.Fatal("no find")
	}
	b.demandTripped()
	b.leaveSpot()
	if got := claimsOf(r, dhScroll, at(11*time.Second)); !slices.Equal(got, []int32{self}) {
		t.Fatalf("want claims %v on the trip, want the found one", got)
	}
	b.pickSpot(at(12 * time.Second))
	if !b.spot.held {
		t.Fatal("no spot claimed back from the trip")
	}
	if got := claimsOf(r, dhScroll, at(12*time.Second)); len(got) != 0 || len(b.dem.claims) != 0 {
		t.Fatalf("want claims %v (brain %v) at the next spot claim, want none", got, b.dem.claims)
	}
}

// TestWantClaims checks the board's claims on a want (DH1): at most twice
// its units hunt it, a find takes a claim with no room and fills a unit,
// an unrenewed claim expires after its TTL, a renewed one stays, and a
// bot's stop (leave) takes its claims and wants off.
func TestWantClaims(t *testing.T) {
	r := NewStoreRegistry(nil, nil, 5, 150)
	r.setWants(dhWorkshop, []wantPiece{{item: dhScroll, units: 1, price: dhPrice}})
	const a, b, c int32 = 1, 2, 3
	if !r.claimWant(a, dhScroll, false, wantClaimTTL, t0) || !r.claimWant(b, dhScroll, false, wantClaimTTL, t0) {
		t.Fatal("two bots of one unit refused")
	}
	if r.claimWant(c, dhScroll, false, wantClaimTTL, t0) {
		t.Fatal("a third bot claims a want of one unit")
	}
	if r.claimWant(c, dhScroll+1, false, wantClaimTTL, t0) {
		t.Fatal("a claim on an item no workshop wants")
	}
	if !r.claimWant(c, dhScroll, true, wantClaimTTL, t0) {
		t.Fatal("a find refused for want of room")
	}
	v0 := r.boardVersion(t0)
	if !r.claimWant(a, dhScroll, false, wantClaimTTL, at(2*time.Minute)) || r.boardVersion(at(2*time.Minute)) != v0 {
		t.Fatal("a renewal refused or moved the version")
	}
	if got := claimsOf(r, dhScroll, at(4*time.Minute)); !slices.Equal(got, []int32{a}) {
		t.Fatalf("claims %v past the TTL of the unrenewed, want the renewed one", got)
	}
	r.leave(a)
	r.leave(dhWorkshop)
	v, _ := r.snapshot(0, at(4*time.Minute))
	if len(v.claims) != 0 || len(v.wants) != 0 {
		t.Fatalf("claims %v wants %v after leave, want none", v.claims, v.wants)
	}

	// The want withdrawn: a hunting claim's renewal is refused and ends it,
	// a found claim keeps renewing until its sale ends.
	r.setWants(dhWorkshop, []wantPiece{{item: dhScroll, units: 1, price: dhPrice}})
	if !r.claimWant(a, dhScroll, false, wantClaimTTL, at(5*time.Minute)) || !r.claimWant(c, dhScroll, true, wantClaimTTL, at(5*time.Minute)) {
		t.Fatal("a hunt and a find refused")
	}
	r.setWants(dhWorkshop, nil)
	v1 := r.boardVersion(at(6 * time.Minute))
	if r.claimWant(a, dhScroll, false, wantClaimTTL, at(6*time.Minute)) || r.boardVersion(at(6*time.Minute)) == v1 {
		t.Fatal("a hunting claim renewed on a want withdrawn, or its end kept the version")
	}
	if !r.claimWant(c, dhScroll, false, wantClaimTTL, at(6*time.Minute)) {
		t.Fatal("a found claim's renewal refused on a want withdrawn")
	}
	if got := claimsOf(r, dhScroll, at(6*time.Minute)); !slices.Equal(got, []int32{c}) {
		t.Fatalf("claims %v after the want is withdrawn, want the found one", got)
	}
}

// claimsOf are the bots claiming the want of item on r at now, sorted.
func claimsOf(r *StoreRegistry, item int32, now time.Time) []int32 {
	v, _ := r.snapshot(0, now)
	var out []int32
	for _, c := range v.claims {
		if c.item == item {
			out = append(out, c.bot)
		}
	}
	slices.Sort(out)
	return out
}

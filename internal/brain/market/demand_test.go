package market

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestDemandKept holds the customer sale's keep: an item the ledger says a buyer pays more
// for than a merchant is kept for DemandSettings.Keep from the first time it is carried and
// while the load is not slowed, by Keeps (the shop's keep reads it through the needs list),
// and still is a sale's item: keepsOwn, which saleItems asks, skips it, so the item waits for
// its customer and then is posted.
func TestDemandKept(t *testing.T) {
	r := newRig(t, nil, adena(10000), botclient.Item{ObjectID: 301, TemplateID: skinTpl, Count: 5})
	r.m.d.Now = func() time.Time { return t0 }
	if r.m.Keeps(skinTpl) {
		t.Fatal("an item no buyer pays for is kept")
	}
	if got := r.m.saleItems(); len(got) == 0 || got[0] != skinTpl {
		t.Fatalf("saleItems = %v, want the skin among them", got)
	}
	r.m.hunt.kept = map[int32]time.Time{skinTpl: t0}
	if !r.m.Keeps(skinTpl) {
		t.Fatal("an item noted for a buyer is not kept")
	}
	if r.m.keepsOwn(skinTpl) || r.m.ownKeeps {
		t.Fatalf("keepsOwn = true or the flag stayed set (%v): the kept item is not one for the customer sale", r.m.ownKeeps)
	}
	if got := r.m.saleItems(); len(got) == 0 || got[0] != skinTpl {
		t.Fatalf("saleItems = %v, want the kept skin among them", got)
	}
	r.m.d.Now = func() time.Time { return t0.Add(r.m.demandSettings().Keep) }
	if r.m.Keeps(skinTpl) {
		t.Fatal("the keep outlasts DemandSettings.Keep")
	}
}

// TestWantPieces holds a workshop's wants: the recipe scrolls it hunts at their worth, the
// drop-only materials no merchant sells at their reference price, each at most the adena past
// its tier's floor, one unit each, lowest item first.
func TestWantPieces(t *testing.T) {
	r := newRig(t, nil, adena(1005))
	r.m.d.Hooks.HuntScrolls = func() []craftplan.Target { return []craftplan.Target{{Scroll: 5000, Value: 1_000_000}} }
	r.m.d.Hooks.HuntShortfall = func() map[int32]bool { return map[int32]bool{thread: true, skinTpl: true, lesser: true} }
	if floor := r.m.floor(needs.TierWorkshop); floor != 1000 {
		t.Fatalf("the workshop tier's floor = %d, want the rig's 1000", floor)
	}
	want := map[int32]int64{skinTpl: 5, thread: 1, 5000: 5}
	got := r.m.wantPieces()
	if len(got) != len(want) {
		t.Fatalf("wants %v, want %v", got, want)
	}
	for i, w := range got {
		if p, ok := want[w.Item()]; !ok || w.Price() != p || i > 0 && got[i-1].Item() >= w.Item() {
			t.Errorf("want %d of %d at %d, want %v lowest item first", i, w.Item(), w.Price(), want)
		}
	}
}

// TestRecipeFor holds the recipe that makes a product: the lowest level, then the lowest id.
func TestRecipeFor(t *testing.T) {
	dp := datapackOf()
	dp.Recipes[9100] = datapack.Recipe{ID: 9100, Level: 1, Product: datapack.Ingredient{ItemID: chainA, Count: 1}}
	dp.Recipes[9050] = datapack.Recipe{ID: 9050, Level: 3, Product: datapack.Ingredient{ItemID: chainA, Count: 1}}
	r := newRigDP(t, dp, nil, adena(1000))
	if got := r.m.recipeFor(chainA); got != chainLow {
		t.Errorf("recipeFor = %d, want the lowest id of the lowest level (%d)", got, chainLow)
	}
	if got := r.m.recipeFor(legs); got != 0 {
		t.Errorf("recipeFor of a product no recipe makes = %d, want 0", got)
	}
}

// TestDemandClaims holds the found claim's life: a scroll found and not yet taken calls the
// sale trip (DemandFound), the trip starting marks it taken (DemandTripped), and a hunting
// claim is no call.
func TestDemandClaims(t *testing.T) {
	r := newRig(t, nil, adena(1000), botclient.Item{ObjectID: 301, TemplateID: skinTpl, Count: 2})
	if r.m.DemandFound() {
		t.Fatal("a bot with no claim has found a scroll")
	}
	r.m.hunt.claims = map[int32]demandClaim{skinTpl: {since: t0, lower: true}}
	if r.m.DemandFound() {
		t.Fatal("a hunting claim is a find")
	}
	r.m.hunt.claims[skinTpl] = demandClaim{since: t0, found: true}
	if !r.m.DemandFound() {
		t.Fatal("a found claim of a carried item does not call the sale trip")
	}
	r.m.DemandTripped(t0)
	if r.m.DemandFound() || !r.m.hunt.claims[skinTpl].tripped {
		t.Fatal("the trip starting did not take the found claim")
	}
	r.m.ReleaseWants()
	if len(r.m.hunt.claims) != 1 {
		t.Fatal("giving the spot back released a found claim, which stays for its sale")
	}
}

// TestNoHunt holds that a bot with no party hunt claims no hunt spot and looks for none, and
// that a bot with no board makes no demand tick and no buy town.
func TestNoHunt(t *testing.T) {
	r := newRig(t, nil, adena(1000))
	if r.m.ClaimHuntSpot(nil, t0) || r.m.HuntMoves(t0) || r.m.DemandHolds() {
		t.Error("a bot with no hunt claims or looks for a hunt spot")
	}
	r.m.DemandTick(t0)
	if p, ok := r.m.buyTown(t0); ok || p != (botclient.Point{}) || r.m.BuyCalled(t0) {
		t.Error("a bot with no board is called to a buy town")
	}
	if r.m.DemandWants(t0) != nil {
		t.Error("a bot with no board wants an item")
	}
}

// The near-level demand's cast (#1501, #1365): the monsters at a level the bot of 63 takes
// half its drops from or not, each dropping the wanted scroll.
const (
	mobGap1   = int32(20701) // level 57: 82 % of the drops
	mobGap2   = int32(20702) // level 56: 64 %
	mobGap3   = int32(20703) // level 55: 46 %
	mobFarLow = int32(20704) // level 25: a tenth
	mobCrowd  = int32(20705) // level 57, with neighbors about its spot
)

// crowdCombat is the stats of the monsters of the cast and the neighbors about the crowded
// spot.
var crowdCombat = datapack.Combat{HP: 900, PAtk: 120, PDef: 300, AtkSpd: 300, Crit: 4, STR: 40, CON: 43, DEX: 30}

// nearRig is a level 63 bot that sells scrolls, on a board whose workshop wants scrollTop, over
// the real spots on the split navigation at the world's origin: a spot of each monster of the
// cast, named for it, its Monsters the monster alone. near is Persona.DemandNearLevel.
func nearRig(t *testing.T, near bool) (*rig, *spots.Spots, walk.NavPoint) {
	t.Helper()
	dp := datapackOf()
	top := dp.Recipes[chainTop]
	top.ScrollID = scrollTop
	dp.Recipes[chainTop] = top
	dp.Prices[scrollTop] = 2000
	dp.Grades = map[int32]int{shirt: gradeC}
	var sp []datapack.Spot
	for k, c := range []struct {
		npc   int32
		level int
	}{{mobGap1, 57}, {mobGap2, 56}, {mobGap3, 55}, {mobFarLow, 25}, {mobCrowd, 57}} {
		dp.NPCs[c.npc] = datapack.NPC{ID: c.npc, Type: "Monster", Drops: []datapack.DropCategory{{Kind: datapack.DropKindDrop, Chance: 100, Drops: []datapack.Drop{{ItemID: scrollTop, Min: 1, Max: 1, Chance: 50}}}}}
		s := spotOf(string(rune('a'+k)), 1000*int32(k+1), c.level, c.level, 9)
		s.Monsters = []datapack.Mob{{NPCID: c.npc, Level: c.level, Count: 3, Combat: crowdCombat}}
		s.Mobs, s.Aggressive, s.AggroLevel, s.AggroRange, s.ClanRange, s.RunSpeed, s.Area = s.Monsters, 3, c.level, 1000, 300, 100, 1e6
		if c.npc == mobCrowd {
			s.Neighbors = []datapack.Neighbor{{NPCID: 20999, Level: 57, Combat: &crowdCombat, Count: 6}}
		}
		sp = append(sp, s)
	}
	r := newRigDP(t, dp, func(p *botclient.Persona) {
		p.Supply.Extra = nil
		p.Project.SellScrolls, p.Project.SellGrade = true, 1
		p.DemandNearLevel = near
	}, adena(5000))
	r.w.Self.Level = 63
	reg := botclient.NewStoreRegistry([]Point{{}, {X: 100000}}, r.tm, 5, 150)
	r.cfg.Market = reg
	r.cfg.Spots = botclient.NewSpotRegistry(sp, 1)
	r.m.d.Now = func() time.Time { return t0 }
	r.m.d.Log = newLogger(&r.log)
	var want botclient.WantPiece
	want.SetItem(scrollTop)
	want.SetUnits(1)
	want.SetPrice(1500)
	const workshop = int32(0x10000e21)
	reg.SetWants(workshop, []botclient.WantPiece{want})
	r.publishAt(workshopListing(workshop, 0), 0)
	wk := walk.New(r.w, &fakeClock{now: t0}, nil, r.metrics, splitNav(t), walk.Hooks{})
	// A bot with a spot margin and the stats of a level 63 fighter, so that the fight model judges.
	self := &r.w.Self
	s := spots.New(spots.Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg, Walker: wk,
		Build: func() facts.Build { return facts.Build{Build: botclient.Build{Kit: botclient.ClassKit{SpotMargin: 2}}} },
		Hooks: spots.Hooks{Profile: func() charmodel.Profile {
			return charmodel.Profile{MaxHP: 3000, PAtk: 400, PAtkSpd: 400, Accuracy: 100, Evasion: 60, PDef: float64(self.Level) * 8}
		}},
	})
	r.m.d.Spots, r.m.d.Walker = s, wk
	here, ok := r.m.locate(t0)
	if !ok {
		t.Fatal("the bot is off walkable ground")
	}
	return r, s, here
}

// TestDemandNearLevelSources holds the 50 % limit of #1365, where DemandCands and ClaimWantsAt
// ask: with the demand near its level, a monster 8 or more levels under a solo bot (dropShare
// under half) is no source of a want, so its spot is no demand candidate and a claim at it
// takes no want. The crowded spot's monster is one at half its drops or more, so a source.
// Off, every monster that drops it is a source, as today.
func TestDemandNearLevelSources(t *testing.T) {
	for _, tt := range []struct {
		name string
		near bool
		want map[int32]bool
	}{
		{"off", false, map[int32]bool{mobGap1: true, mobGap2: true, mobGap3: true, mobFarLow: true, mobCrowd: true}},
		{"on", true, map[int32]bool{mobGap1: true, mobGap2: true, mobCrowd: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, _, here := nearRig(t, tt.near)
			wants := r.m.DemandWants(at(time.Second))
			if len(wants) != 1 || wants[scrollTop] == 0 {
				t.Fatalf("wants %v, want the scroll", wants)
			}
			sp := r.cfg.Spots.Spots()
			for i := range sp {
				npc := sp[i].Monsters[0].NPCID
				if got := len(r.m.wantSources(&sp[i], wants)) > 0; got != tt.want[npc] {
					t.Errorf("spot of %d: sources %v, want %v", npc, got, tt.want[npc])
				}
			}
			var got []int32
			for _, c := range r.m.DemandCands(here, at(time.Second)) {
				got = append(got, sp[c.I].Monsters[0].NPCID)
			}
			// The crowded spot is a source, and no candidate with the reading on
			// (TestDemandNearLevelReading).
			var want []int32
			for npc := range tt.want {
				if !tt.near || npc != mobCrowd {
					want = append(want, npc)
				}
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("DemandCands = %v, want the spots of %v", got, want)
			}
			// ClaimWantsAt agrees: a claim at a far lower spot takes a want only when it
			// is a source.
			for i := range sp {
				npc := sp[i].Monsters[0].NPCID
				took := r.m.ClaimWantsAt(i, true, at(2*time.Second))
				r.m.ReleaseWants()
				if took != tt.want[npc] {
					t.Errorf("claim at the spot of %d took %v, want %v", npc, took, tt.want[npc])
				}
			}
		})
	}
}

// TestDemandNearLevelParty holds that a bot of a bot party stays as it was: the gate is a
// solo bot's, so a demand party's hunt claim (DH5, #1172) takes the want of a monster far
// under its leader.
func TestDemandNearLevelParty(t *testing.T) {
	r, _, _ := nearRig(t, true)
	r.cfg.AttachLink()
	r.cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandLead, Arg: "Abel"})
	r.w.Apply(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{{ObjectID: partyMate, Name: "Abel", Level: 63}}}, t0)
	if !r.m.leadsBotMembers() {
		t.Fatal("the rig leads no bot member")
	}
	sp := r.cfg.Spots.Spots()
	if got := r.m.wantSources(&sp[3], map[int32]int64{scrollTop: 1500}); !slices.Equal(got, []int32{scrollTop}) {
		t.Errorf("sources %v at the spot of the monster 38 levels under a party's leader, want the scroll", got)
	}
}

// TestDemandNearLevelHolds holds the held lower spot to the same rule (DemandHolds, which asks
// heldNear): the hold a want claim gives it ends when no monster of the spot is a source any
// more, as when a level gained takes the monster under half its drops, and stays while one is.
// With the switch off the hold is not asked: nearLevel is false, so DemandHolds is today's.
func TestDemandNearLevelHolds(t *testing.T) {
	for _, tt := range []struct {
		name  string
		level int32
		spot  int
		want  bool
	}{
		{"a source", 63, 0, true},
		{"far under", 63, 3, false},
		{"a source until the level is gained", 66, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r, _, _ := nearRig(t, true)
			r.w.Self.Level = tt.level
			r.m.hunt.claims = map[int32]demandClaim{scrollTop: {since: t0, lower: true}}
			if got := r.m.heldNear(tt.spot); got != tt.want {
				t.Errorf("the hold at spot %d = %v, want %v", tt.spot, got, tt.want)
			}
		})
	}
	r, _, _ := nearRig(t, false)
	if r.m.nearLevel() {
		t.Error("the demand is near its level with the switch off")
	}
}

// TestDemandNearLevelReading holds the pack reading of the lower demand spots: the spot of
// the crowded monster, which the mean passes (LowerFits, the fallback's fit), is no demand
// candidate with the demand near the bot's level, and the hold of a bot on it ends; the calm
// spot of the same monster level is both.
func TestDemandNearLevelReading(t *testing.T) {
	r, s, here := nearRig(t, true)
	const crowd, calm = 4, 0
	if !s.LowerFits(s.Spot(crowd), at(time.Second)) || !s.LowerFits(s.Spot(calm), at(time.Second)) {
		t.Fatal("the mean refuses a spot of the cast: the fixture does not hold the reading apart from it")
	}
	got := map[int32]bool{}
	for _, c := range r.m.DemandCands(here, at(time.Second)) {
		got[s.Spot(c.I).Monsters[0].NPCID] = true
	}
	if !got[mobGap1] || got[mobCrowd] {
		t.Errorf("DemandCands %v, want the calm spot and not the crowded one", got)
	}
	r.m.hunt.claims = map[int32]demandClaim{scrollTop: {since: t0, lower: true}}
	if !r.m.heldNear(calm) || r.m.heldNear(crowd) {
		t.Errorf("the hold at the calm spot %v and at the crowded one %v, want true and false", r.m.heldNear(calm), r.m.heldNear(crowd))
	}
}

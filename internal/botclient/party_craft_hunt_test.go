package botclient

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// workshopLeads makes b, a hunt brain, lead its bot party with a level 6
// human fighter beside it, the fighter's class template on its travel map.
func workshopLeads(t *testing.T, b *Brain) {
	t.Helper()
	b.cfg.Travel.classes = map[int32]datapack.Class{0: humanFighterTmpl}
	b.cfg.link = newSlotLink(standing{})
	b.setPartySlot(lead("Abel Beth Cole"))
	fighter := mate(bethID, 6)
	feed(t, b, 0, leadWindow(fighter))
	b.world.Party.Members[bethID].Pos, b.world.Party.Members[bethID].PosAt = Point{X: 100}, t0
}

// TestWorkshopPartyHuntValue checks a workshop leader's hunt value (#1008):
// its hunt targets' worth a kill over the party's kill time, with its
// fighter member killing faster than the workshop alone, so the far toads
// that drop its recipe scroll are worth more an hour than to a solo
// workshop, whose value stays huntValues'.
func TestWorkshopPartyHuntValue(t *testing.T) {
	npcs := map[int32]datapack.NPC{huntToad: dropsOf(datapack.DropKindDrop, 70, huntPlateScroll, 2, 1, 3)}
	cands := []spotCand{{i: 0, d: 1000}, {i: 1, d: 3000}}
	now := at(time.Second)

	solo := newHuntBrain(t, npcs, huntSpots()...)
	if got, want := solo.claimHunt(cands, now)[1], solo.huntValues(cands)[1]; got != want || got <= 0 {
		t.Fatalf("solo workshop value %v, want huntValues' %v", got, want)
	}

	b := newHuntBrain(t, npcs, huntSpots()...)
	workshopLeads(t, b)
	s := &b.cfg.Spots.spots[1]
	alone, ok := b.killTime(s)
	if !ok {
		t.Fatal("no kill time alone at the far toads")
	}
	bd, c := b.build(), b.partyCrew(now)
	party, ok := b.crewKill(s, &bd, &c)
	if !ok || party >= alone {
		t.Fatalf("party kill time %v (%v), want under %v alone", party, ok, alone)
	}
	want := b.huntWants()
	each := 0.70 * 0.02 * 2.0
	if got, exp := b.claimHunt(cands, now)[1], each*want[huntPlateScroll]*3600/party; math.Abs(got-exp) > 1e-6*exp {
		t.Fatalf("party hunt value %v, want %v", got, exp)
	}
}

// TestWorkshopWideBandHunt checks a workshop leading a wide band (#1008):
// its spots rank by its hunt targets, so it claims the level 2 toads that
// drop its recipe scroll, where a leader of another preset ranks them by
// the party's exp an hour and claims the level 7 ones
// (TestPartyWideBandSpot).
func TestWorkshopWideBandHunt(t *testing.T) {
	lv2 := expSpot("lv2", 1000, 2, 200)
	lv2.Mobs[0].NPCID = huntToad
	lv2.Monsters = lv2.Mobs
	spots := []datapack.Spot{lv2, expSpot("lv7", 3000, 7, 100)}
	b := newLeadSpotBrain(t, 30, []PartyMember{mate(abelID, 5)}, spots...)
	setSquire(b, squire6, 5)
	b.world.Self.Level = 30
	b.persona.Workshop = wsPolicy(time.Hour, time.Hour)
	m := b.cfg.Travel
	m.recipes = huntRecipes
	m.gear = map[int32]gearItem{huntPlate: {}}
	m.prices = map[int32]int32{huntPlate: 1_000_000, wsOre: 300}
	m.drops = indexDrops(map[int32]datapack.NPC{huntToad: dropsOf(datapack.DropKindDrop, 70, huntPlateScroll, 2, 1, 1)})
	b.world.Recipes = RecipeBook{DwarvenKnown: true, CommonKnown: true}
	b.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem, Level: 1}
	if !b.leadsWide() {
		t.Fatal("a band of 5 to 30 not wide")
	}
	cands := []spotCand{{i: 0, d: 1000}, {i: 1, d: 3000}}
	if order, _ := b.claimOrder(cands, at(0)); order[0] != 0 {
		t.Fatalf("workshop order %v, want the scroll's lv2 first", order)
	}
	b.persona.Workshop = WorkshopPolicy{}
	cands = []spotCand{{i: 0, d: 1000}, {i: 1, d: 3000}}
	if order, _ := b.claimOrder(cands, at(0)); order[0] != 1 {
		t.Fatalf("farmer order %v, want lv7 by its exp first", order)
	}
}

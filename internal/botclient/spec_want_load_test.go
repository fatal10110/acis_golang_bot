package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The specs of a want past its workshop's load (#1719, docs/new-brain/market.md "A workshop past its
// load"), on the new brain: the present brain marks no want and reads no mark (onNewBrain).
func init() {
	registerSpecs(TestSpecWantPastLoadMarked, TestSpecSaleWantPastLoad)
}

// Features: market, workshop.
//
// A workshop that cannot carry one unit of an item it wants says so on the want, which stays on the
// board at its price; with room for one again the mark goes at its next publish.
func TestSpecWantPastLoadMarked(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the mark on a want is the new brain's")
	}
	travel := botclient.ArmorIntermediatesTravel()
	botclient.SetWeights(travel, map[int32]int32{botclient.ArmorLeatherScroll: 700})
	s, reg := intermediatesWorkshopOver(t, travel, []int32{botclient.ArmorRecipe}, armorParts()[2:]...)
	self := me(botclient.CrafterLine()[2], 40, 0)
	self.MaxMP, self.MP = 400, 400
	mark := func(maxLoad int32) bool {
		self.MaxLoad = maxLoad
		s.feed(self)
		s.played(3 * time.Minute)
		if got := botclient.BoardWantPrice(reg, botclient.ArmorLeatherScroll, s.now); got != 45600 {
			t.Fatalf("board price %d, want the want at 45600", got)
		}
		full, wanted := botclient.BoardWantFull(reg, botclient.ArmorLeatherScroll, s.now)
		return full && wanted
	}
	if !mark(1000) {
		t.Fatal("no mark on a want the workshop cannot carry one unit of")
	}
	if mark(10000) {
		t.Fatal("the mark stays with room for a unit")
	}
}

// Features: market, supplytrip, trade.
//
// A seller posts no sale for a workshop whose want is marked past its load, and a post already
// standing for it alone ends with no buyer; the present brain reads no mark.
func TestSpecSaleWantPastLoad(t *testing.T) {
	mark := func(m *botclient.StoreRegistry, now time.Time) {
		botclient.BoardMarkWant(m, saleBuyer, saleHide, 1, int64(salePays), true, now)
	}
	l, market := saleRoundsBot(t, func(m *botclient.StoreRegistry) { mark(m, specStart) }, itemGained(saleHeld, saleHide, 1))
	want := []int32{}
	if !onNewBrain(t) {
		want = []int32{saleHide}
	}
	if got := salesPosted(l); !slices.Equal(got, want) {
		t.Fatalf("posts %v for a workshop past its load, want %v", got, want)
	}

	l, market = saleRoundsBot(t, nil, itemGained(saleHeld, saleHide, 1))
	if st := market.HandoverStates(l.now); !slices.Equal(st, []string{"posted"}) {
		t.Fatalf("board %v, want the post", st)
	}
	mark(market, l.now)
	l.framesFor(20 * time.Second)
	over, states := []string{"no buyer"}, []string{}
	if !onNewBrain(t) {
		over, states = nil, []string{"posted"}
	}
	var why []string
	for _, r := range l.records("recipe hand-over over") {
		why = append(why, r["why"].(string))
	}
	if st := market.HandoverStates(l.now); !slices.Equal(st, states) || !slices.Equal(why, over) {
		t.Fatalf("board %v ended %v, want %v ended %v", st, why, states, over)
	}
}

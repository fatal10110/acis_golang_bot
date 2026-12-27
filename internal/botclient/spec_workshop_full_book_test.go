package botclient_test

// A recipe book with no place left, and a scroll enough workshops know (#1614), seen from outside, on
// the new brain: such a workshop posts no want of the scroll, its roster entry names it as bought on
// no sale, and a seller names the workshop for none. The present brain has neither rule.

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func init() {
	registerSpecs(TestSpecWorkshopFullBookWantsNoScroll, TestSpecWorkshopKnownEnoughNotWanted, TestSpecScrollSalesNoFullBook)
}

// rosterKnows puts workshops of other owners whose book holds recipe on the board's roster.
func rosterKnows(reg *botclient.StoreRegistry, recipe int32, owners ...int32) {
	for _, o := range owners {
		var e botclient.RosterEntry
		e.SetBook([]int32{recipe})
		reg.SetRoster(o, &e)
	}
}

// ownSkips are the scrolls the bot's own roster entry on reg buys on no sale.
func ownSkips(t *testing.T, reg *botclient.StoreRegistry, now time.Time) []int32 {
	t.Helper()
	v, _ := reg.Snapshot(0, now)
	for _, e := range v.Roster() {
		if e.Owner() == selfID {
			return e.Skip()
		}
	}
	t.Fatal("the workshop is not on the roster")
	return nil
}

// Features: market, workshop.
//
// A workshop that knows Mithril Boots and lacks the Crafted Leather's recipe posts the Crafted
// Leather's scroll while its book has a place (the leather is an intermediate its own recipe needs,
// however many know it). With the one place the server gives it taken, it posts none and its roster
// entry names the scroll as bought on no sale.
func TestSpecWorkshopFullBookWantsNoScroll(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the full book's rules are the new brain's")
	}
	for _, tt := range []struct {
		name string
		room int32
		want int64
		skip bool
	}{
		{name: "a place left", room: 50, want: 45600},
		{name: "a full book", room: 1, skip: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, reg := intermediatesWorkshop(t, []int32{botclient.ArmorRecipe}, armorParts()[2:]...)
			rosterKnows(reg, botclient.ArmorLeatherRecipe, 0x10000f21, 0x10000f22)
			s.feed(botclient.ExStorageMaxCount{DwarfRecipe: tt.room, CommonRecipe: 50})
			s.played(10 * time.Minute)
			if got := botclient.BoardWantPrice(reg, botclient.ArmorLeatherScroll, s.now); got != tt.want {
				t.Fatalf("board price of scroll %d = %d, want %d", botclient.ArmorLeatherScroll, got, tt.want)
			}
			if got := slices.Contains(ownSkips(t, reg, s.now), botclient.ArmorLeatherScroll); got != tt.skip {
				t.Fatalf("roster entry skips the scroll: %v, want %v", got, tt.skip)
			}
		})
	}
}

// Features: market, workshop.
//
// A workshop without Mithril Boots' recipe posts its scroll while fewer than two other workshops know
// it; once two do, it posts none and its roster entry names the scroll as bought on no sale.
func TestSpecWorkshopKnownEnoughNotWanted(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the full book's rules are the new brain's")
	}
	for _, tt := range []struct {
		name   string
		owners []int32
		wanted bool
	}{
		{name: "one knows it", owners: []int32{0x10000f21}, wanted: true},
		{name: "two know it", owners: []int32{0x10000f21, 0x10000f22}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, reg := intermediatesWorkshop(t, nil, armorParts()[2:]...)
			rosterKnows(reg, botclient.ArmorRecipe, tt.owners...)
			s.played(10 * time.Minute)
			if got := botclient.BoardWantPrice(reg, botclient.ArmorScroll, s.now) > 0; got != tt.wanted {
				t.Fatalf("the Boots' scroll is wanted: %v, want %v", got, tt.wanted)
			}
			if got := slices.Contains(ownSkips(t, reg, s.now), botclient.ArmorScroll); got == tt.wanted {
				t.Fatalf("roster entry skips the scroll: %v, want %v", got, !tt.wanted)
			}
		})
	}
}

// Features: market, supplytrip, project.
//
// A seller posts no sale of a recipe scroll to a workshop whose roster book has no place for it (the
// room the server gave the seller); with a place it posts the scroll of the recipe the book lacks.
func TestSpecScrollSalesNoFullBook(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the full book's rules are the new brain's")
	}
	for _, tt := range []struct {
		name string
		room int32
		want []int32
	}{
		{name: "a full book", room: 1},
		{name: "a place left", room: 2, want: []int32{botclient.SaleScrollLow}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := supplyConfig(t)
			botclient.SetSaleRecipes(cfg.Travel)
			cfg.Persona.Project = botclient.DefaultProjectPolicy()
			cfg.Persona.Project.Enabled = false
			board := botclient.NewStoreRegistry([]botclient.Point{saleAt}, nil, 5, 150)
			var e botclient.RosterEntry
			e.SetTown(0)
			e.SetCreateItem(botclient.SaleRecipeLvl)
			e.SetBook([]int32{botclient.ProjectArtisanRcp})
			board.SetRoster(scrollSaleWorkshop, &e)
			cfg.Market = board
			l := newLogged(t, cfg)
			l.arrivesByGatekeeper(botclient.ExStorageMaxCount{DwarfRecipe: tt.room, CommonRecipe: 50},
				itemGained(scrollSaleObj, botclient.SaleScroll, 1), itemGained(scrollSaleObjLow, botclient.SaleScrollLow, 1))
			l.framesFor(20 * time.Second)
			if got := posted(l); !slices.Equal(got, tt.want) {
				t.Fatalf("posts %v, want %v", got, tt.want)
			}
		})
	}
}

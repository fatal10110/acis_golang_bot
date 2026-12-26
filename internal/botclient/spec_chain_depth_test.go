package botclient_test

// The armor chain one level under its intermediates (#1593): with the Crafted Leather's recipe in
// the book the boots lack its materials, and the workshop asks the market board for the scroll of
// the dearest one it could craft.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func init() { registerSpecs(TestSpecArmorChainDepthScrollWanted) }

// Features: market, workshop.
//
// A workshop that knows Mithril Boots and the Crafted Leather posts the Leather's scroll on the
// market board at 28,800 (32 Leather at 900), and not the Cord's beside it: it asks for one scroll
// at a time. Without the Crafted Leather's recipe the Leather's scroll is not asked for, since the
// boots lack the Crafted Leather itself. The new brain's: the present brain plans no want for an
// intermediate's scroll.
func TestSpecArmorChainDepthScrollWanted(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the intermediates' scroll wants are the new brain's")
	}
	for _, tt := range []struct {
		name    string
		book    []int32
		leather int64
	}{
		{"the Crafted Leather unknown", []int32{botclient.ArmorRecipe}, 0},
		{"the Crafted Leather known", []int32{botclient.ArmorRecipe, botclient.ArmorLeatherRecipe}, 28800},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, reg := intermediatesWorkshopOver(t, botclient.ArmorChainDepthTravel(), tt.book, armorParts()[2:]...)
			s.played(10 * time.Minute)
			if got := botclient.BoardWantPrice(reg, botclient.ArmorLeatherMatScroll, s.now); got != tt.leather {
				t.Fatalf("board price of scroll %d = %d, want %d", botclient.ArmorLeatherMatScroll, got, tt.leather)
			}
			if got := botclient.BoardWantPrice(reg, botclient.ArmorCordScroll, s.now); got != 0 {
				t.Fatalf("board price of scroll %d = %d, want 0", botclient.ArmorCordScroll, got)
			}
		})
	}
}

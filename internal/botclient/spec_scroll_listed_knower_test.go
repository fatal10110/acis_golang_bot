package botclient_test

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func init() { registerSpecs(TestSpecScrollSaleListedKnower) }

// Features: market, supplytrip, project.
//
// A listed workshop whose roster book holds the recipe claims no sale of its scroll (#1611): no post names
// it, its want sets no price, and the book counts whatever town the roster entry is of. A listed workshop
// whose book lacks the recipe is still named.
func TestSpecScrollSaleListedKnower(t *testing.T) {
	const wanted int64 = 60000
	tests := []struct {
		name  string
		town  int   // the board town of the knower's roster entry, the sale's being 0
		book  int32 // the recipe of its book
		other bool  // a second listed workshop, with no roster entry
		buyer int32 // the only one that may claim the post, 0 for no post
	}{
		{name: "the roster entry is of another town", town: 1, book: botclient.ProjectArtisanRcp},
		{name: "the book lacks the recipe", book: botclient.ProjectRecipe, buyer: scrollSaleWorkshop},
		{name: "another workshop lacks it", book: botclient.ProjectArtisanRcp, other: true, buyer: scrollSaleOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			listings := []botclient.MarketListing{botclient.ProjectBoardWorkshop(scrollSaleWorkshop, botclient.SaleRecipeLvl)}
			if tt.other {
				listings = append(listings, botclient.ProjectBoardWorkshop(scrollSaleOther, botclient.SaleRecipeLvl))
			}
			l, board := scrollSaleBot(t, func(_ *botclient.BrainConfig, r *botclient.StoreRegistry) {
				botclient.BoardRosterIn(r, tt.town, scrollSaleWorkshop, botclient.SaleRecipeLvl, tt.book)
				if tt.other {
					botclient.BoardWant(r, scrollSaleWorkshop, botclient.SaleScroll, 1, wanted, specStart)
				}
			}, listings...)
			posts := l.records("recipe scroll sale posted")
			if tt.buyer == 0 {
				if len(posts) != 0 {
					t.Fatalf("posts %v, want none", posts)
				}
				return
			}
			if len(posts) != 1 || posts[0]["owners"] != float64(1) || posts[0]["price"] != float64(botclient.SalePrice) {
				t.Fatalf("posts %v, want one at the reference price to one workshop", posts)
			}
			if !board.StandReady(selfID, tt.buyer, saleAt, l.now) {
				t.Fatalf("workshop %#x could not claim the post", tt.buyer)
			}
		})
	}
}

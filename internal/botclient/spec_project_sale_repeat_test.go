package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The specs of the scroll sale's posts no workshop claims (#1610, docs/new-brain/project.md "The scroll
// sale of the wanted"), on the new brain. The present brain posts one scroll a town visit and keeps no
// memory of it; a spec says so where the brains differ (onNewBrain).
func init() {
	registerSpecs(TestSpecScrollSaleRepeatWithheld, TestSpecScrollSaleVisitBound, TestSpecScrollSaleKnowerNotNamed, TestSpecScrollSaleNoBuyerLeft)
}

// revisits plays the bot's next town visit: it is back at its spot right after the visit it arrived in,
// farms there while its post runs out unclaimed, runs out of potions again past the supply trip's gap and
// takes the gatekeeper home; it returns once the visit posted.
func revisits(l *logged) {
	l.t.Helper()
	const potion int32 = 0x30000003
	l.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.GateFrom},
		itemGained(potion, botclient.LesserPotion, 20))
	l.framesFor(12 * time.Minute)
	l.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: potion, TemplateID: botclient.LesserPotion}}}})
	l.asksGatekeeperList()
	l.asksGatekeeperTown()
	l.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: botclient.TravelDest}})
	l.framesFor(20 * time.Second)
}

// lastPost is the board's live hand-over of the bot, the newest; ok is false for none.
func lastPost(board *botclient.StoreRegistry, l *logged) (h botclient.MarketHandover, ok bool) {
	v, _ := board.Snapshot(0, l.now)
	hs := v.Handovers()
	if len(hs) == 0 {
		return h, false
	}
	return slices.MaxFunc(hs, func(a, b botclient.MarketHandover) int { return a.ID() - b.ID() }), true
}

// Features: market, supplytrip, project.
//
// A scroll whose post no workshop claimed is not posted again to that workshop on the next visit, until
// the board changes for it: the workshop wants it now, or another workshop lists in the town, which the
// post then names alone. The rule is the new brain's: the present brain keeps no memory of a post.
func TestSpecScrollSaleRepeatWithheld(t *testing.T) {
	const price int64 = 60000
	for _, tt := range []struct {
		name   string
		change func(t *testing.T, board *botclient.StoreRegistry, now time.Time)
		owners []int32 // the workshops the next visit's post of the lowest scroll names, nil for no post
	}{
		{name: "nothing changed", change: func(*testing.T, *botclient.StoreRegistry, time.Time) {}},
		{name: "a new want", owners: []int32{scrollSaleWorkshop}, change: func(_ *testing.T, r *botclient.StoreRegistry, now time.Time) {
			botclient.BoardWant(r, scrollSaleWorkshop, botclient.SaleScrollLow, 1, price, now)
		}},
		{name: "a workshop newly listed", owners: []int32{scrollSaleOther}, change: func(t *testing.T, r *botclient.StoreRegistry, now time.Time) {
			botclient.BoardPublish(t, r, botclient.Point{X: saleAt.X + 600}, botclient.ProjectBoardWorkshop(scrollSaleOther, botclient.SaleRecipeLvl), now)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, board := scrollSalesBot(t, nil, botclient.ProjectBoardWorkshop(scrollSaleWorkshop, botclient.SaleRecipeLvl))
			if got := posted(l); !slices.Equal(got, []int32{botclient.SaleScrollLow}) {
				t.Fatalf("first visit posts %v, want the lowest", got)
			}
			if !onNewBrain(t) {
				return
			}
			tt.change(t, board, l.now)
			// The visit's second post, the other scroll's, is made and runs out while the bot farms.
			revisits(l)
			got := posted(l)
			want := []int32{botclient.SaleScrollLow, botclient.SaleScroll}
			if tt.owners != nil {
				want = append(want, botclient.SaleScrollLow)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("posts %v, want %v", got, want)
			}
			if h, ok := lastPost(board, l); tt.owners != nil && (!ok || !slices.Equal(h.Crafters(), tt.owners)) {
				t.Fatalf("the next visit's post names %v, want %v", h.Crafters(), tt.owners)
			}
		})
	}
}

// Features: market, supplytrip, project.
//
// The visit waits on its posts one roster window in all: a post that names a workshop with no store open
// takes it whole, so once it expired the visit posts no other. The present brain posts one a visit.
func TestSpecScrollSaleVisitBound(t *testing.T) {
	l, board := scrollSalesBot(t, func(_ *botclient.BrainConfig, r *botclient.StoreRegistry) {
		botclient.BoardRoster(r, scrollSaleWorkshop, botclient.SaleRecipeLvl, nil)
	})
	l.framesFor(botclient.SaleRosterTTL + 2*time.Minute)
	if got := posted(l); !slices.Equal(got, []int32{botclient.SaleScrollLow}) {
		t.Fatalf("posts %v, want the one the visit's wait holds", got)
	}
	if st := board.HandoverStates(l.now); len(st) != 0 {
		t.Fatalf("board %v, want no post left to wait for", st)
	}
}

// Features: market, supplytrip, project.
//
// A workshop with a store open whose roster book holds the recipe claims no such sale: no post names it.
// The present brain reads the listing alone and names it.
func TestSpecScrollSaleKnowerNotNamed(t *testing.T) {
	l, _ := scrollSaleBot(t, func(_ *botclient.BrainConfig, r *botclient.StoreRegistry) {
		botclient.BoardRoster(r, scrollSaleWorkshop, botclient.SaleRecipeLvl, nil, botclient.ProjectArtisanRcp)
	}, botclient.ProjectBoardWorkshop(scrollSaleWorkshop, botclient.SaleRecipeLvl))
	l.framesFor(time.Minute)
	want := 0
	if !onNewBrain(t) {
		want = 1
	}
	if got := posted(l); len(got) != want {
		t.Fatalf("posts %v, want %d", got, want)
	}
}

// Features: market, supplytrip, project.
//
// A post whose named workshop can no longer buy its scroll (it carries it now) is not waited for: the
// next scroll is posted at once. The present brain waits its window out.
func TestSpecScrollSaleNoBuyerLeft(t *testing.T) {
	l, board := scrollSalesBot(t, func(_ *botclient.BrainConfig, r *botclient.StoreRegistry) {
		botclient.BoardRoster(r, scrollSaleWorkshop, botclient.SaleRecipeLvl, nil)
	})
	botclient.BoardRoster(board, scrollSaleWorkshop, botclient.SaleRecipeLvl, []int32{botclient.SaleScrollLow})
	l.framesFor(30 * time.Second)
	want := []int32{botclient.SaleScrollLow}
	if onNewBrain(t) {
		want = append(want, botclient.SaleScroll)
	}
	if got := posted(l); !slices.Equal(got, want) {
		t.Fatalf("posts %v, want %v", got, want)
	}
}

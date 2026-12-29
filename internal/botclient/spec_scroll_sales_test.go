package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the scroll sale of what a workshop wants (#1551, docs/new-brain/project.md "The scroll
// sale of the wanted"), on the new brain: the present brain's sale posts one scroll a town visit, the
// lowest template first, and a spec says so where the brains differ (onNewBrain). The scroll a workshop
// wants is the Artisan's Sword's, the higher template; the other, the Falchion's, is the lowest.
func init() {
	registerSpecs(TestSpecScrollSalesWantedFirst, TestSpecScrollSalesNext, TestSpecScrollSalesRefused, TestSpecScrollSalesStoredWanted, TestSpecScrollSalesStoredNoValuable)
}

const scrollSaleObjLow int32 = 0x30000f11

// scrollSalesBot is scrollSaleBot with the Falchion's scroll beside the Artisan's Sword's.
func scrollSalesBot(t *testing.T, edit func(*botclient.BrainConfig, *botclient.StoreRegistry), listings ...botclient.MarketListing) (*logged, *botclient.StoreRegistry) {
	t.Helper()
	cfg := supplyConfig(t)
	botclient.SetSaleRecipes(cfg.Travel)
	cfg.Persona.Project = botclient.DefaultProjectPolicy()
	cfg.Persona.Project.Enabled = false
	board := botclient.NewStoreRegistry([]botclient.Point{saleAt}, nil, 5, 150)
	for i, l := range listings {
		botclient.BoardPublish(t, board, botclient.Point{X: saleAt.X + int32(i)*200}, l, specStart)
	}
	cfg.Market = board
	if edit != nil {
		edit(&cfg, board)
	}
	l := newLogged(t, cfg)
	l.arrivesByGatekeeper(itemGained(scrollSaleObj, botclient.SaleScroll, 1), itemGained(scrollSaleObjLow, botclient.SaleScrollLow, 1))
	l.framesFor(20 * time.Second) // lands and posts its sale
	return l, board
}

// posted are the scrolls of the sale posts the log records, in order.
func posted(l *logged) []int32 {
	var out []int32
	for _, r := range l.records("recipe scroll sale posted") {
		out = append(out, int32(r["scroll"].(float64)))
	}
	return out
}

// Features: market, supplytrip, project.
//
// A bot that carries two recipe scrolls posts first the one a workshop of the town that does not know
// its recipe wants on the board, at the want's price; the present brain posts the lowest template. With
// no want, or a want of a workshop that knows the recipe, the lowest goes first on both.
func TestSpecScrollSalesWantedFirst(t *testing.T) {
	const price int64 = 60000
	workshop := botclient.ProjectBoardWorkshop(scrollSaleWorkshop, botclient.SaleRecipeLvl)
	tests := []struct {
		name string
		edit func(*botclient.BrainConfig, *botclient.StoreRegistry)
		work botclient.MarketListing
		want int32 // on the new brain
		cost float64
	}{
		{name: "a want of the higher template", work: workshop, want: botclient.SaleScroll, cost: float64(price), edit: func(_ *botclient.BrainConfig, r *botclient.StoreRegistry) {
			botclient.BoardWant(r, scrollSaleWorkshop, botclient.SaleScroll, 1, price, specStart)
		}},
		{name: "no want", work: workshop, want: botclient.SaleScrollLow},
		{name: "a want of a workshop that knows the recipe", work: botclient.ProjectBoardWorkshop(scrollSaleWorkshop, botclient.SaleRecipeLvl, botclient.ProjectArtisanRcp), want: botclient.SaleScrollLow, edit: func(_ *botclient.BrainConfig, r *botclient.StoreRegistry) {
			botclient.BoardWant(r, scrollSaleWorkshop, botclient.SaleScroll, 1, price, specStart)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l, _ := scrollSalesBot(t, tt.edit, tt.work)
			got := posted(l)
			want := tt.want
			if !onNewBrain(t) {
				want = botclient.SaleScrollLow
			}
			if len(got) == 0 || got[0] != want {
				t.Fatalf("posts %v, want %d first", got, want)
			}
			if p := l.records("recipe scroll sale posted")[0]; tt.cost != 0 && onNewBrain(t) && p["price"] != tt.cost {
				t.Fatalf("post %v, want the want's price %v", p, tt.cost)
			}
		})
	}
}

// Features: market, supplytrip, project.
//
// A post that no workshop claims expires, and the next scroll is posted in the same visit, each scroll
// once, none past the visit's three; the present brain posts one a visit.
func TestSpecScrollSalesNext(t *testing.T) {
	l, board := scrollSalesBot(t, nil, botclient.ProjectBoardWorkshop(scrollSaleWorkshop, botclient.SaleRecipeLvl))
	l.framesFor(botclient.HandoverPostTTL + time.Minute)
	got := posted(l)
	if !onNewBrain(t) {
		if !slices.Equal(got, []int32{botclient.SaleScrollLow}) {
			t.Fatalf("posts %v, want the present brain's one", got)
		}
		return
	}
	if want := []int32{botclient.SaleScrollLow, botclient.SaleScroll}; !slices.Equal(got, want) {
		t.Fatalf("posts %v, want %v: the lowest, then the other once it expired", got, want)
	}
	if st := board.HandoverStates(l.now); len(st) != 1 || st[0] != "posted" {
		t.Fatalf("board %v, want the second post alone", st)
	}
	l.framesFor(2 * botclient.HandoverPostTTL)
	if got := posted(l); len(got) != 2 {
		t.Fatalf("posts %v, want each scroll once a visit", got)
	}
}

// Features: trade, market, supplytrip, project.
//
// A workshop that claimed the post and refused the bot's trade request does not keep the next scroll from
// its sale, but it holds its claim: the bot posts the next scroll at once, not when the first post's
// window ends, naming the workshops that hold none, and none when no other workshop is free (the scroll
// is not spent, a next visit offers it). The present brain keeps the first post's slot until it expires
// and posts no other. The new brain takes the refused post off the board (#1658), so the workshop goes
// on, and passes it over for the visit all the same.
func TestSpecScrollSalesRefused(t *testing.T) {
	free := botclient.ProjectBoardWorkshop(scrollSaleOther, botclient.SaleRecipeLvl)
	workshop := botclient.ProjectBoardWorkshop(scrollSaleWorkshop, botclient.SaleRecipeLvl)
	for _, tt := range []struct {
		name     string
		listings []botclient.MarketListing
		want     []int32
		owners   []int32 // the last post's
	}{
		{name: "another workshop is free", listings: []botclient.MarketListing{workshop, free}, want: []int32{botclient.SaleScrollLow, botclient.SaleScroll}, owners: []int32{scrollSaleOther}},
		{name: "the only workshop holds its claim", listings: []botclient.MarketListing{workshop}, want: []int32{botclient.SaleScrollLow}, owners: []int32{scrollSaleWorkshop}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, board := scrollSalesBot(t, nil, tt.listings...)
			if !board.StandReady(selfID, scrollSaleWorkshop, saleAt, l.now) {
				t.Fatal("the workshop could not claim the sale")
			}
			l.feed(botclient.CharInfo{ObjectID: scrollSaleWorkshop, Name: "workshop", Pos: saleAt, RunSpeed: 100, Running: true})
			l.want(time.Minute, handRule, botwire.ClientTradeRequest{ObjectID: scrollSaleWorkshop})
			l.feed(botclient.SystemMessage{ID: botclient.MsgTradeDeclined})
			l.framesFor(30 * time.Second)
			got := posted(l)
			if !onNewBrain(t) {
				if !slices.Equal(got, []int32{botclient.SaleScrollLow}) {
					t.Fatalf("posts %v, want the present brain's one", got)
				}
				return
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("posts %v, want %v", got, tt.want)
			}
			v, _ := board.Snapshot(0, l.now)
			hs := v.Handovers()
			if len(tt.want) == 1 {
				if len(hs) != 0 {
					t.Fatalf("board %v, want the refused post off it", board.HandoverStates(l.now))
				}
				return
			}
			if len(hs) != 1 || !slices.Equal(hs[0].Crafters(), tt.owners) {
				t.Fatalf("board %v, want the next post alone, naming %v: the refusing workshop is passed over", board.HandoverStates(l.now), tt.owners)
			}
		})
	}
}

// Features: project, warehouse, market.
//
// A recipe scroll a workshop of the town wants, stored in the private warehouse, is withdrawn at the
// visit by the warehouse rule, one unit, and once it is carried the visit posts it at the want's price;
// the present brain withdraws nothing. A scroll no workshop wants stays stored.
func TestSpecScrollSalesStoredWanted(t *testing.T) {
	const price int64 = 60000
	stored := botclient.WarehouseItem{ObjectID: 930, TemplateID: botclient.SaleScroll, Count: 2}
	workshop := projectWorkshop(botclient.SaleRecipeLvl)
	for _, wanted := range []bool{true, false} {
		name := "a want"
		if !wanted {
			name = "no want"
		}
		t.Run(name, func(t *testing.T) {
			var board *botclient.StoreRegistry
			s := projectTrip(t, withdrawSetup{stored: []botclient.WarehouseItem{stored}, edit: func(cfg *botclient.BrainConfig) {
				botclient.SetSaleRecipes(cfg.Travel)
				board = cfg.Market
				if wanted {
					botclient.BoardWant(cfg.Market, chainCrafter, botclient.SaleScroll, 1, price, specStart)
				}
			}}, workshop)
			if wanted && onNewBrain(t) {
				withdrawWant(t, s.withdrawsFrom(stored), botwire.WarehouseRow{Object: 930, Count: 1})
				s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 931, TemplateID: botclient.SaleScroll, Count: 1}}}})
				s.played(30 * time.Second)
				v, _ := board.Snapshot(0, s.now)
				if posts := v.Handovers(); len(posts) != 1 || int64(posts[0].Price()) != price || posts[0].Recipe() != botclient.ProjectArtisanRcp {
					t.Fatalf("board %v, want the withdrawn scroll's post at the want's price %d", posts, price)
				}
				return
			}
			for _, f := range s.played(5 * time.Minute) {
				if f.Rule == "warehouse" {
					t.Fatalf("the warehouse rule wrote %x with nothing to withdraw", f.Frame)
				}
			}
		})
	}
}

// Features: valuables, market, project.
//
// A valuable recipe scroll stored in the private warehouse that a workshop of the bot's town wants on the
// board is held as no valuable: the round neither counts nor advertises it, for it is the workshop's
// (the sale takes it out). With no want, or on the present brain, the stored scroll is a valuable as any.
func TestSpecScrollSalesStoredNoValuable(t *testing.T) {
	for _, wanted := range []bool{false, true} {
		name := "no want"
		if wanted {
			name = "a want"
		}
		t.Run(name, func(t *testing.T) {
			cfg, reg := valuablesConfig(t)
			cfg.Travel = botclient.ValuableScrollTravel()
			cfg.Persona.Project = botclient.DefaultProjectPolicy()
			cfg.Persona.Project.Enabled = false
			cfg.Market = cfg.Stores
			botclient.BoardPublish(t, cfg.Market, botclient.Point{X: 100}, botclient.ProjectBoardWorkshop(scrollSaleWorkshop, botclient.SaleRecipeLvl), specStart)
			if wanted {
				botclient.BoardWant(cfg.Market, scrollSaleWorkshop, botclient.ValuableSword, 1, 60000, specStart)
			}
			bag := botclient.ItemList{Items: []botclient.Item{stack(100, adenaItem, 100000)}}
			v := enterValuables(t, cfg, reg, bag)
			v.looks(botclient.WarehouseItem{ObjectID: valuablesSword, TemplateID: botclient.ValuableSword, Count: 1})
			v.played(5 * time.Minute)
			held := int64(1)
			if wanted && onNewBrain(t) {
				held = 0
			}
			if got := v.snap().ValuablesHeld; got != held {
				t.Fatalf("held %d valuables, want %d", got, held)
			}
		})
	}
}

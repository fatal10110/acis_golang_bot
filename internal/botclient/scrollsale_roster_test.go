package botclient

import (
	"maps"
	"slices"
	"testing"
	"time"
)

// BoardRosterIn puts workshop owner's roster entry on r in board town town, at
// Create Item level, its book holding book: BoardRoster's is of the first town.
func BoardRosterIn(r *StoreRegistry, town int, owner, createItem int32, book ...int32) {
	r.SetRoster(owner, &RosterEntry{town: town, createItem: createItem, book: book})
}

// TestMarketRoster checks the board's roster (#1005): an entry moves the
// version only when it changes, a snapshot copies it, and it goes when its
// workshop withdraws it or stops (leave).
func TestMarketRoster(t *testing.T) {
	r := NewStoreRegistry([]Point{{}}, nil, 5, 150)
	e := RosterEntry{town: 0, createItem: 3, book: []int32{wsSwordRcp}}
	r.SetRoster(selfID, &e)
	v0 := r.boardVersion(t0)
	v, _ := r.Snapshot(0, t0)
	want := []RosterEntry{{owner: selfID, town: 0, createItem: 3, book: []int32{wsSwordRcp}}}
	if len(v.roster) != 1 || !v.roster[0].same(&want[0]) {
		t.Fatalf("roster %+v, want %+v", v.roster, want)
	}
	if r.SetRoster(selfID, &e); r.boardVersion(t0) != v0 {
		t.Fatal("an unchanged entry moved the version")
	}
	e.createItem = 4
	if r.SetRoster(selfID, &e); r.boardVersion(t0) == v0 {
		t.Fatal("a changed entry kept the version")
	}
	r.SetRoster(hoStranger, &e)
	r.SetRoster(hoStranger, nil)
	r.Leave(selfID)
	if v, _ := r.Snapshot(0, t0); len(v.roster) != 0 {
		t.Fatalf("roster %+v after the withdrawal and the leave, want none", v.roster)
	}
}

// TestScrollSaleRosterPost checks the sale's post with the roster (#1005):
// a workshop of the town with no store listing, its Create Item level at
// most one below the recipe's and its book without it, is named, the post
// then waiting saleRosterTTL; one also listed in the town waits
// handoverPostTTL. One whose entry skips the scroll (it carries it or had
// it refused, rosterSkips) is named neither by its entry nor by its
// listing. A town with no such workshop posts nothing and holds no one.
func TestScrollSaleRosterPost(t *testing.T) {
	tests := []struct {
		name    string
		roster  *RosterEntry
		listing *MarketListing
		ttl     time.Duration
	}{
		{name: "a roster workshop, its book empty", roster: &RosterEntry{createItem: 3}, ttl: SaleRosterTTL},
		{name: "a roster workshop at the recipe's level", roster: &RosterEntry{createItem: 4, book: []int32{wsSwordRcp}}, ttl: SaleRosterTTL},
		{name: "a roster workshop two levels below", roster: &RosterEntry{createItem: 2}},
		{name: "a roster workshop holding the recipe", roster: &RosterEntry{createItem: 4, book: []int32{artisanRecipe}}},
		{name: "a roster workshop of another town", roster: &RosterEntry{town: 1, createItem: 3}},
		{name: "no workshop"},
		{name: "a roster workshop with a listing", roster: &RosterEntry{createItem: 3}, listing: &saleListing, ttl: HandoverPostTTL},
		{name: "a roster workshop skipping the scroll", roster: &RosterEntry{createItem: 3, skip: []int32{artisanScroll}}},
		{name: "a listed roster workshop skipping the scroll", roster: &RosterEntry{createItem: 3, skip: []int32{artisanScroll}}, listing: &saleListing},
		{name: "a roster workshop skipping another scroll", roster: &RosterEntry{createItem: 3, skip: []int32{falchScroll}}, ttl: SaleRosterTTL},
		{name: "a roster workshop whose listing lists the recipe", roster: &RosterEntry{createItem: 4}, listing: &MarketListing{createItem: 4, craft: []MarketCraftRow{{recipe: artisanRecipe, product: artisansSword, fee: 100}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewStoreRegistry([]Point{{}, {X: 100000}}, nil, 5, 150)
			if tt.roster != nil {
				r.SetRoster(selfID, tt.roster)
			}
			if tt.listing != nil {
				claim, ok := r.Claim(Point{}, true)
				l := *tt.listing
				l.kind, l.owner = storeManufacture, selfID
				if !ok || !r.Publish(claim, l, t0) {
					t.Fatal("workshop listing not published")
				}
			}
			cust := newSaleCustomer(t, r)
			now := at(time.Second)
			_, held := cust.ruleHandover(now)
			if posted := tt.ttl > 0; held != posted || (cust.hand.id != 0) != posted {
				t.Fatalf("held %v hand-over %+v, want posted %v", held, cust.hand, posted)
			}
			if tt.ttl == 0 {
				return
			}
			e, ok := cust.boardHandover(cust.hand.id, now)
			if !ok || !slices.Equal(e.crafters, []int32{selfID}) || e.price != salePrice || !e.expires.Equal(now.Add(tt.ttl)) {
				t.Fatalf("post %+v, want the workshop named at %d until %v", e, salePrice, now.Add(tt.ttl))
			}
		})
	}
}

// TestScrollSaleHuntingWorkshop walks the sale of #1005: an empty-book
// workshop out hunting (the farm path) keeps its roster entry for the town
// its trip home reaches; a customer arriving there with a sale scroll names
// it, its hunting spell ends at once and sends it home on the workshop
// supply trip, and in its town spell it claims the sale and stands ready
// for the trade (TestScrollSaleFlow runs the trade).
func TestScrollSaleHuntingWorkshop(t *testing.T) {
	r := NewStoreRegistry([]Point{town}, nil, 5, 150)
	ws := newRosterWorkshop(t, r)

	// The first decision at its spot, out of town, starts the hunting spell.
	ws.workshopRotate(t0)
	if ws.ws.town || !ws.ws.until.Equal(t0.Add(rosterHunt)) || !ws.workshopFarms(t0) {
		t.Fatalf("cycle %+v farms %v, want the farm path's hunting spell", ws.ws, ws.workshopFarms(t0))
	}
	want := RosterEntry{owner: selfID, town: 0, createItem: 3}
	if !ws.ws.rostered || !ws.ws.roster.same(&want) {
		t.Fatalf("roster %+v (%v), want %+v", ws.ws.roster, ws.ws.rostered, want)
	}

	cust := newSaleCustomer(t, r)
	hoDeliver(t, cust, t0, TeleportToLocation{ObjectID: hoCustomer, Pos: town})
	now := at(time.Second)
	if _, held := cust.ruleHandover(now); !held || cust.hand.id == 0 {
		t.Fatalf("held %v hand-over %+v, want the sale posted", held, cust.hand)
	}

	now = at(2 * time.Second)
	ws.workshopRotate(now)
	if ws.ws.town || !ws.ws.until.Equal(now) || ws.workshopFarms(now) || !ws.huntOver(now) {
		t.Fatalf("cycle %+v farms %v, want the hunting spell over off the farm path", ws.ws, ws.workshopFarms(now))
	}
	if c := ws.supplyDue(now); c != causeWorkshop {
		t.Fatalf("supply cause %v, want the workshop's", c)
	}

	// Home: the town spell starts; at its sessions step it claims.
	now = at(5 * time.Minute)
	hoDeliver(t, ws, now, TeleportToLocation{ObjectID: selfID, Pos: town})
	ws.supplyTrip.end(now)
	ws.workshopRotate(now)
	if !ws.ws.town {
		t.Fatalf("cycle %+v, want the town spell", ws.ws)
	}
	ws.ws.step = wsSessions
	if !ws.handoverClaim(now) {
		t.Fatal("the workshop did not claim the sale")
	}
	if e, ok := ws.boardHandover(cust.hand.id, now); !ok || e.state != HandoverClaimed || e.crafter != selfID || e.price != salePrice {
		t.Fatalf("hand-over %+v, want claimed by the workshop at the price", e)
	}
	if ws.workshopRotate(now); !ws.ws.town {
		t.Fatal("the farm path ended the town spell under a live claim")
	}
	if _, held := cust.ruleHandover(now); !held {
		t.Fatal("customer not held under the claim")
	}
}

// rosterHunt is newRosterWorkshop's hunting spell.
const rosterHunt = 30 * time.Minute

// newRosterWorkshop is an empty-book workshop at Create Item 3 at its spot,
// out of town, on board r, with saleWsAdena and the recipes of projRecipes
// (artisanScroll's among them) on its travel map.
func newRosterWorkshop(t *testing.T, r *StoreRegistry) *Brain {
	t.Helper()
	ws := newWorkshopBrain(t, rosterHunt, 20*time.Minute, soeStack(2))
	ws.cfg.Market = r
	m := ws.cfg.Travel
	maps.Copy(m.recipes, projRecipes)
	m.craftItems = indexCraftItems(m.recipes)
	ws.world.Recipes.Dwarven = nil
	ws.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem, Level: 3}
	ws.world.Inventory.Items[100] = adenaStack(saleWsAdena)
	return ws
}

// TestWorkshopRosterPublish checks the workshop's roster entry at the brain
// (#1005): a scroll it carries or had refused goes on the entry's skip, and
// with no Create Item, or no board town where it stands or nearest to it,
// the entry leaves the board and the workshop no longer counts it posted.
func TestWorkshopRosterPublish(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*Brain)
		skip  []int32
		gone  bool
	}{
		{name: "unchanged", setup: func(*Brain) {}},
		{name: "carrying the scroll", setup: func(b *Brain) { b.world.Inventory.Items[0x2a01] = lootStack(0x2a01, artisanScroll, 1) }, skip: []int32{artisanScroll}},
		{name: "the scroll refused", setup: func(b *Brain) { b.ws.refused = map[int32]bool{artisanScroll: true} }, skip: []int32{artisanScroll}},
		{name: "no Create Item", setup: func(b *Brain) { b.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem} }, gone: true},
		{name: "no board town", setup: func(b *Brain) { b.towns = []Point{{X: 900000, Y: 900000}} }, gone: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewStoreRegistry([]Point{town}, nil, 5, 150)
			ws := newRosterWorkshop(t, r)
			ws.workshopRotate(t0)
			if v, _ := r.Snapshot(0, t0); !ws.ws.rostered || len(v.roster) != 1 {
				t.Fatalf("roster %+v (%v), board %+v: want the entry posted", ws.ws.roster, ws.ws.rostered, v.roster)
			}
			tt.setup(ws)
			now := at(time.Second)
			ws.workshopRotate(now)
			v, _ := r.Snapshot(0, now)
			if tt.gone {
				if ws.ws.rostered || len(v.roster) != 0 {
					t.Fatalf("roster %+v (%v), board %+v: want the entry withdrawn", ws.ws.roster, ws.ws.rostered, v.roster)
				}
				return
			}
			want := RosterEntry{owner: selfID, town: 0, createItem: 3, skip: tt.skip}
			if !ws.ws.rostered || len(v.roster) != 1 || !v.roster[0].same(&want) || !ws.ws.roster.same(&want) {
				t.Fatalf("roster %+v (%v), board %+v: want %+v", ws.ws.roster, ws.ws.rostered, v.roster, want)
			}
		})
	}
}

// TestScrollSaleCallsNot checks that a hunting workshop keeps its hunting
// spell for a sale naming it that does not call it (saleCalls, #1005): one
// posted in a board town other than its roster town, one at a price its
// adena past its floor does not pay, and one of a scroll it carries. A sale
// in its roster town that it takes cuts the spell.
func TestScrollSaleCallsNot(t *testing.T) {
	tests := []struct {
		name  string
		town  int
		price int32
		setup func(*Brain)
		cut   bool
	}{
		{name: "its roster town", price: salePrice, cut: true},
		{name: "another board town", town: 1, price: salePrice},
		{name: "a price it does not pay", price: saleWsAdena + 1},
		{name: "a scroll it carries", price: salePrice, setup: func(b *Brain) { b.world.Inventory.Items[0x2a01] = lootStack(0x2a01, artisanScroll, 1) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewStoreRegistry([]Point{town, {X: 100000}}, nil, 5, 150)
			ws := newRosterWorkshop(t, r)
			ws.workshopRotate(t0)
			until := ws.ws.until
			if tt.setup != nil {
				tt.setup(ws)
			}
			now := at(time.Second)
			r.PostHandoverFor(hoCustomer, artisanRecipe, tt.town, []int32{selfID}, tt.price, SaleRosterTTL, now)
			ws.workshopRotate(now)
			if tt.cut {
				if !ws.ws.until.Equal(now) || !ws.huntOver(now) {
					t.Fatalf("cycle %+v, want the hunting spell cut", ws.ws)
				}
				return
			}
			if ws.ws.town || !ws.ws.until.Equal(until) || ws.huntOver(now) {
				t.Fatalf("cycle %+v, want the hunting spell kept until %v", ws.ws, until)
			}
		})
	}
}

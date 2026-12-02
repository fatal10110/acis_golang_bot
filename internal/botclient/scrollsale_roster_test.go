package botclient

import (
	"maps"
	"slices"
	"testing"
	"time"
)

// TestMarketRoster checks the board's roster (#1005): an entry moves the
// version only when it changes, a snapshot copies it, and it goes when its
// workshop withdraws it or stops (leave).
func TestMarketRoster(t *testing.T) {
	r := NewStoreRegistry([]Point{{}}, 5, 150)
	e := rosterEntry{town: 0, createItem: 3, book: []int32{wsSwordRcp}}
	r.setRoster(selfID, &e)
	v0 := r.boardVersion(t0)
	v, _ := r.snapshot(0, t0)
	want := []rosterEntry{{owner: selfID, town: 0, createItem: 3, book: []int32{wsSwordRcp}}}
	if len(v.roster) != 1 || !v.roster[0].same(&want[0]) {
		t.Fatalf("roster %+v, want %+v", v.roster, want)
	}
	if r.setRoster(selfID, &e); r.boardVersion(t0) != v0 {
		t.Fatal("an unchanged entry moved the version")
	}
	e.createItem = 4
	if r.setRoster(selfID, &e); r.boardVersion(t0) == v0 {
		t.Fatal("a changed entry kept the version")
	}
	r.setRoster(hoStranger, &e)
	r.setRoster(hoStranger, nil)
	r.leave(selfID)
	if v, _ := r.snapshot(0, t0); len(v.roster) != 0 {
		t.Fatalf("roster %+v after the withdrawal and the leave, want none", v.roster)
	}
}

// TestScrollSaleRosterPost checks the sale's post with the roster (#1005):
// a workshop of the town with no store listing, its Create Item level at
// most one below the recipe's and its book without it, is named, the post
// then waiting saleRosterTTL; one also listed in the town waits
// handoverPostTTL. A town with no such workshop posts nothing and holds no
// one.
func TestScrollSaleRosterPost(t *testing.T) {
	tests := []struct {
		name    string
		roster  *rosterEntry
		listing *marketListing
		ttl     time.Duration
	}{
		{name: "a roster workshop, its book empty", roster: &rosterEntry{createItem: 3}, ttl: saleRosterTTL},
		{name: "a roster workshop at the recipe's level", roster: &rosterEntry{createItem: 4, book: []int32{wsSwordRcp}}, ttl: saleRosterTTL},
		{name: "a roster workshop two levels below", roster: &rosterEntry{createItem: 2}},
		{name: "a roster workshop holding the recipe", roster: &rosterEntry{createItem: 4, book: []int32{artisanRecipe}}},
		{name: "a roster workshop of another town", roster: &rosterEntry{town: 1, createItem: 3}},
		{name: "no workshop"},
		{name: "a roster workshop with a listing", roster: &rosterEntry{createItem: 3}, listing: &saleListing, ttl: handoverPostTTL},
		{name: "a roster workshop whose listing lists the recipe", roster: &rosterEntry{createItem: 4}, listing: &marketListing{createItem: 4, craft: []marketCraftRow{{recipe: artisanRecipe, product: artisansSword, fee: 100}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewStoreRegistry([]Point{{}, {X: 100000}}, 5, 150)
			if tt.roster != nil {
				r.setRoster(selfID, tt.roster)
			}
			if tt.listing != nil {
				claim, ok := r.claim(Point{}, true)
				l := *tt.listing
				l.kind, l.owner = storeManufacture, selfID
				if !ok || !r.publish(claim, l, t0) {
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
	const hunt = 30 * time.Minute
	ws := newWorkshopBrain(t, hunt, 20*time.Minute, soeStack(2))
	r := NewStoreRegistry([]Point{town}, 5, 150)
	ws.cfg.Market = r
	m := ws.cfg.Travel
	maps.Copy(m.recipes, projRecipes)
	m.craftItems = indexCraftItems(m.recipes)
	ws.world.Recipes.Dwarven = nil
	ws.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem, Level: 3}
	ws.world.Inventory.Items[100] = adenaStack(saleWsAdena)

	// The first decision at its spot, out of town, starts the hunting spell.
	ws.workshopRotate(t0)
	if ws.ws.town || !ws.ws.until.Equal(t0.Add(hunt)) || !ws.workshopFarms(t0) {
		t.Fatalf("cycle %+v farms %v, want the farm path's hunting spell", ws.ws, ws.workshopFarms(t0))
	}
	want := rosterEntry{owner: selfID, town: 0, createItem: 3}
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
	if e, ok := ws.boardHandover(cust.hand.id, now); !ok || e.state != handoverClaimed || e.crafter != selfID || e.price != salePrice {
		t.Fatalf("hand-over %+v, want claimed by the workshop at the price", e)
	}
	if ws.workshopRotate(now); !ws.ws.town {
		t.Fatal("the farm path ended the town spell under a live claim")
	}
	if _, held := cust.ruleHandover(now); !held {
		t.Fatal("customer not held under the claim")
	}
}

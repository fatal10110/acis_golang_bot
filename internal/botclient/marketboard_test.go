package botclient

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// boardView is r's board at now, failing t when no copy comes.
func boardView(t *testing.T, r *StoreRegistry, now time.Time) MarketView {
	t.Helper()
	v, ok := r.Snapshot(0, now)
	if !ok && r.boardVersion(now) != 0 {
		t.Fatal("snapshot(0) copied nothing from a board that moved")
	}
	return v
}

// TestMarketBoardListings publishes, updates and removes listings: the
// version and the update time move only on a change, and reads copy out.
func TestMarketBoardListings(t *testing.T) {
	r := NewStoreRegistry([]Point{{}, {X: 100000}}, nil, 5, 150)
	a, _ := r.Claim(Point{X: 10}, false)
	w, _ := r.Claim(Point{X: 100010}, true)
	skin := MarketListing{kind: storeSell, owner: 1, name: "A", sell: []MarketSellRow{{item: animalSkin, count: 10, price: 7}}}
	sold := skin
	sold.sell = []MarketSellRow{{item: animalSkin, count: 4, price: 7}}
	craft := MarketListing{kind: storeManufacture, owner: 2, name: "W", craft: []MarketCraftRow{{recipe: 5, product: 6, fee: 100}}, createItem: 3, maxMP: 400}
	steps := []struct {
		name    string
		at      time.Duration
		do      func() bool
		want    bool
		moved   bool
		listing []MarketListing
	}{
		{name: "publish", do: func() bool { return r.Publish(a, skin, at(0)) }, want: true, moved: true, listing: []MarketListing{
			{kind: storeSell, owner: 1, name: "A", town: 0, at: Point{X: 10}, sell: skin.sell, updated: at(0)},
		}},
		{name: "same rows", at: time.Second, do: func() bool { return r.Publish(a, skin, at(time.Second)) }, want: true, listing: []MarketListing{
			{kind: storeSell, owner: 1, name: "A", town: 0, at: Point{X: 10}, sell: skin.sell, updated: at(0)},
		}},
		{name: "a sale", at: 2 * time.Second, do: func() bool { return r.Publish(a, sold, at(2*time.Second)) }, want: true, moved: true, listing: []MarketListing{
			{kind: storeSell, owner: 1, name: "A", town: 0, at: Point{X: 10}, sell: sold.sell, updated: at(2 * time.Second)},
		}},
		{name: "a workshop in the second town", at: 3 * time.Second, do: func() bool { return r.Publish(w, craft, at(3*time.Second)) }, want: true, moved: true, listing: []MarketListing{
			{kind: storeSell, owner: 1, name: "A", town: 0, at: Point{X: 10}, sell: sold.sell, updated: at(2 * time.Second)},
			{kind: storeManufacture, owner: 2, name: "W", town: 1, at: Point{X: 100010}, craft: craft.craft, createItem: 3, maxMP: 400, updated: at(3 * time.Second)},
		}},
		{name: "no place", at: 4 * time.Second, do: func() bool { return r.Publish(99, skin, at(4*time.Second)) }, listing: []MarketListing{
			{kind: storeSell, owner: 1, name: "A", town: 0, at: Point{X: 10}, sell: sold.sell, updated: at(2 * time.Second)},
			{kind: storeManufacture, owner: 2, name: "W", town: 1, at: Point{X: 100010}, craft: craft.craft, createItem: 3, maxMP: 400, updated: at(3 * time.Second)},
		}},
		{name: "the store closes", at: 5 * time.Second, do: func() bool { r.Release(a); return true }, want: true, moved: true, listing: []MarketListing{
			{kind: storeManufacture, owner: 2, name: "W", town: 1, at: Point{X: 100010}, craft: craft.craft, createItem: 3, maxMP: 400, updated: at(3 * time.Second)},
		}},
		{name: "a placeless release", at: 6 * time.Second, do: func() bool { r.Release(a); return true }, want: true, listing: []MarketListing{
			{kind: storeManufacture, owner: 2, name: "W", town: 1, at: Point{X: 100010}, craft: craft.craft, createItem: 3, maxMP: 400, updated: at(3 * time.Second)},
		}},
	}
	var seen uint64
	for _, s := range steps {
		if got := s.do(); got != s.want {
			t.Fatalf("%s: %v, want %v", s.name, got, s.want)
		}
		v, moved := r.Snapshot(seen, at(s.at))
		if moved != s.moved {
			t.Fatalf("%s: version moved %v, want %v", s.name, moved, s.moved)
		}
		if moved {
			seen = v.version
		}
		if got := boardView(t, r, at(s.at)).listings; !reflect.DeepEqual(got, s.listing) {
			t.Fatalf("%s: listings %+v, want %+v", s.name, got, s.listing)
		}
	}
	// The view is shared and read-only (#1475): the rows a caller published
	// are the caller's, the board holds its own.
	craft.craft[0].fee = 2
	if got := boardView(t, r, at(time.Minute)).listings[0].craft[0].fee; got != 100 {
		t.Errorf("fee %d after writing the published rows, want the board's own 100", got)
	}
}

// TestMarketBoardDemand sets, changes and clears a customer's demand: the
// version moves only on a change.
func TestMarketBoardDemand(t *testing.T) {
	r := NewStoreRegistry(nil, nil, 5, 150)
	glove := []DemandPiece{{item: 50, most: 2000, recipe: 7}}
	two := []DemandPiece{{item: 50, most: 2000, recipe: 7}, {item: 60, most: 900}}
	steps := []struct {
		name     string
		customer int32
		pieces   []DemandPiece
		moved    bool
		want     []MarketDemand
	}{
		{name: "nothing to clear", customer: 1},
		{name: "set", customer: 1, pieces: glove, moved: true, want: []MarketDemand{{1, glove[0]}}},
		{name: "same", customer: 1, pieces: []DemandPiece{{item: 50, most: 2000, recipe: 7}}, want: []MarketDemand{{1, glove[0]}}},
		{name: "another customer", customer: 2, pieces: two, moved: true, want: []MarketDemand{{1, glove[0]}, {2, two[0]}, {2, two[1]}}},
		{name: "a goal reached", customer: 2, pieces: two[1:], moved: true, want: []MarketDemand{{1, glove[0]}, {2, two[1]}}},
		{name: "clear", customer: 1, moved: true, want: []MarketDemand{{2, two[1]}}},
	}
	var seen uint64
	for _, s := range steps {
		r.SetDemand(s.customer, s.pieces)
		v, moved := r.Snapshot(seen, t0)
		if moved != s.moved {
			t.Fatalf("%s: version moved %v, want %v", s.name, moved, s.moved)
		}
		if moved {
			seen = v.version
		}
		if got := boardView(t, r, t0).demand; !reflect.DeepEqual(got, s.want) {
			t.Fatalf("%s: demand %+v, want %+v", s.name, got, s.want)
		}
	}
	two[1].most = 1
	if got := boardView(t, r, t0).demand[0].most; got != 900 {
		t.Errorf("most %d after writing the set pieces, want the board's own 900", got)
	}
}

// TestMarketBoardHandovers runs hand-overs through their states and their
// post and claim expiry on the caller's clock.
func TestMarketBoardHandovers(t *testing.T) {
	const customer, crafter, other, recipe = 1, 2, 3, 77
	// readyAt is where the crafter stands ready: the board keeps it for
	// the customer's walk.
	readyAt := Point{X: 300, Y: -40}
	r := NewStoreRegistry(nil, nil, 5, 150)
	var id int
	steps := []struct {
		name  string
		at    time.Duration
		do    func(now time.Time) bool
		want  bool
		moved bool
		state []MarketHandover
	}{
		{name: "post", do: func(now time.Time) bool {
			id = r.PostHandover(customer, recipe, 0, []int32{crafter}, 0, now)
			return id == 1
		}, want: true, moved: true, state: []MarketHandover{
			{id: 1, customer: customer, recipe: recipe, crafters: []int32{crafter}, state: HandoverPosted, expires: at(HandoverPostTTL)},
		}},
		{name: "posted again", at: time.Minute, do: func(now time.Time) bool { return r.PostHandover(customer, recipe, 0, []int32{crafter}, 0, now) == id }, want: true, state: []MarketHandover{
			{id: 1, customer: customer, recipe: recipe, crafters: []int32{crafter}, state: HandoverPosted, expires: at(HandoverPostTTL)},
		}},
		{name: "ready before a claim", at: time.Minute, do: func(now time.Time) bool { return r.ReadyHandover(id, crafter, readyAt, now) }, state: []MarketHandover{
			{id: 1, customer: customer, recipe: recipe, crafters: []int32{crafter}, state: HandoverPosted, expires: at(HandoverPostTTL)},
		}},
		{name: "claim by a workshop the post does not name", at: 2 * time.Minute, do: func(now time.Time) bool { return r.ClaimHandover(id, other, 0, now) }, state: []MarketHandover{
			{id: 1, customer: customer, recipe: recipe, crafters: []int32{crafter}, state: HandoverPosted, expires: at(HandoverPostTTL)},
		}},
		{name: "claim", at: 2 * time.Minute, do: func(now time.Time) bool { return r.ClaimHandover(id, crafter, 0, now) }, want: true, moved: true, state: []MarketHandover{
			{id: 1, customer: customer, crafter: crafter, recipe: recipe, crafters: []int32{crafter}, state: HandoverClaimed, expires: at(2*time.Minute + handoverClaimTTL)},
		}},
		{name: "claimed already", at: 3 * time.Minute, do: func(now time.Time) bool { return r.ClaimHandover(id, other, 0, now) }, state: []MarketHandover{
			{id: 1, customer: customer, crafter: crafter, recipe: recipe, crafters: []int32{crafter}, state: HandoverClaimed, expires: at(2*time.Minute + handoverClaimTTL)},
		}},
		{name: "ready by another crafter", at: 3 * time.Minute, do: func(now time.Time) bool { return r.ReadyHandover(id, other, readyAt, now) }, state: []MarketHandover{
			{id: 1, customer: customer, crafter: crafter, recipe: recipe, crafters: []int32{crafter}, state: HandoverClaimed, expires: at(2*time.Minute + handoverClaimTTL)},
		}},
		{name: "ready", at: 4 * time.Minute, do: func(now time.Time) bool { return r.ReadyHandover(id, crafter, readyAt, now) }, want: true, moved: true, state: []MarketHandover{
			{id: 1, customer: customer, crafter: crafter, recipe: recipe, crafters: []int32{crafter}, state: HandoverReady, expires: at(2*time.Minute + handoverClaimTTL), at: readyAt},
		}},
		{name: "done by a stranger", at: 5 * time.Minute, do: func(now time.Time) bool { return r.DoneHandover(id, other, now) }, state: []MarketHandover{
			{id: 1, customer: customer, crafter: crafter, recipe: recipe, crafters: []int32{crafter}, state: HandoverReady, expires: at(2*time.Minute + handoverClaimTTL), at: readyAt},
		}},
		{name: "done", at: 5 * time.Minute, do: func(now time.Time) bool { return r.DoneHandover(id, customer, now) }, want: true, moved: true, state: []MarketHandover{
			{id: 1, customer: customer, crafter: crafter, recipe: recipe, crafters: []int32{crafter}, state: HandoverDone, expires: at(2*time.Minute + handoverClaimTTL), at: readyAt},
		}},
		{name: "the claim ends", at: 2*time.Minute + handoverClaimTTL, do: func(time.Time) bool { return true }, want: true, moved: true},
		{name: "a second post", at: 13 * time.Minute, do: func(now time.Time) bool {
			id = r.PostHandover(customer, recipe, 0, []int32{crafter}, 0, now)
			return id == 2
		}, want: true, moved: true, state: []MarketHandover{
			{id: 2, customer: customer, recipe: recipe, crafters: []int32{crafter}, state: HandoverPosted, expires: at(13*time.Minute + HandoverPostTTL)},
		}},
		{name: "posted again naming another workshop", at: 14 * time.Minute, do: func(now time.Time) bool {
			return r.PostHandover(customer, recipe, 0, []int32{other}, 0, now) == id
		}, want: true, moved: true, state: []MarketHandover{
			{id: 2, customer: customer, recipe: recipe, crafters: []int32{other}, state: HandoverPosted, expires: at(13*time.Minute + HandoverPostTTL)},
		}},
		{name: "claimed as its post ends", at: 13*time.Minute + HandoverPostTTL, do: func(now time.Time) bool { return r.ClaimHandover(id, crafter, 0, now) }, moved: true},
	}
	var seen uint64
	for _, s := range steps {
		now := at(s.at)
		if got := s.do(now); got != s.want {
			t.Fatalf("%s: %v, want %v", s.name, got, s.want)
		}
		v, moved := r.Snapshot(seen, now)
		if moved != s.moved {
			t.Fatalf("%s: version moved %v, want %v", s.name, moved, s.moved)
		}
		if moved {
			seen = v.version
		}
		if got := boardView(t, r, now).handovers; !reflect.DeepEqual(got, s.state) {
			t.Fatalf("%s: hand-overs %+v, want %+v", s.name, got, s.state)
		}
	}
}

// TestMarketBoardLeave takes a stopping bot off the board: its listings,
// demand and every hand-over it is a side of; the other bots' stay.
func TestMarketBoardLeave(t *testing.T) {
	r := NewStoreRegistry([]Point{{}}, nil, 5, 150)
	a, _ := r.Claim(Point{}, false)
	b, _ := r.Claim(Point{X: 500}, false)
	r.Publish(a, MarketListing{kind: storeSell, owner: 1}, t0)
	r.Publish(b, MarketListing{kind: storeBuy, owner: 2, buy: []MarketBuyRow{{item: 60, count: 5, price: 30, wanted: 3}}}, t0)
	r.SetDemand(1, []DemandPiece{{item: 50, most: 10}})
	r.SetDemand(2, []DemandPiece{{item: 60, most: 10}})
	r.PostHandover(1, 7, 0, []int32{3}, 0, t0)
	asCrafter := r.PostHandover(3, 8, 0, []int32{1}, 0, t0)
	r.ClaimHandover(asCrafter, 1, 0, t0)
	others := r.PostHandover(2, 9, 0, []int32{4}, 0, t0)
	r.ClaimHandover(others, 4, 0, t0)
	before := r.boardVersion(t0)
	r.Leave(1)
	v := boardView(t, r, t0)
	if v.version == before || len(v.listings) != 1 || v.listings[0].owner != 2 || v.listings[0].buy[0].wanted != 3 ||
		!reflect.DeepEqual(v.demand, []MarketDemand{{2, DemandPiece{item: 60, most: 10}}}) ||
		len(v.handovers) != 1 || v.handovers[0].id != others {
		t.Errorf("board %+v after bot 1 left, want only bot 2's listing and demand and hand-over %d, the version moved", v, others)
	}
	if r.Leave(5); r.boardVersion(t0) != v.version {
		t.Error("version moved as a bot with nothing on the board left")
	}
	if _, ok := r.Snapshot(v.version, t0); ok {
		t.Error("snapshot copied with the version unmoved")
	}
}

// TestStoreRegistryWorkshopPlace: one place of each town is a workshop's
// with -stores-per-town 2 or more, none with 1.
func TestStoreRegistryWorkshopPlace(t *testing.T) {
	tests := []struct {
		name    string
		perTown int
		claims  []bool // workshop or not, in order
		want    []bool
	}{
		{name: "merchants leave the last place", perTown: 3, claims: []bool{false, false, false}, want: []bool{true, true, false}},
		{name: "a workshop takes it", perTown: 3, claims: []bool{false, false, true}, want: []bool{true, true, true}},
		{name: "a workshop holding a place frees the merchants", perTown: 3, claims: []bool{true, false, false, false}, want: []bool{true, true, true, false}},
		{name: "two", perTown: 2, claims: []bool{false, false, true}, want: []bool{true, false, true}},
		{name: "nothing reserved with one", perTown: 1, claims: []bool{false, true}, want: []bool{true, false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewStoreRegistry([]Point{{}}, nil, tt.perTown, 150)
			for i, w := range tt.claims {
				at := Point{X: int32(i) * 200}
				if room := r.HasRoom(at, w); room != tt.want[i] {
					t.Fatalf("claim %d (workshop %v): room %v, want %v", i, w, room, tt.want[i])
				}
				if _, ok := r.Claim(at, w); ok != tt.want[i] {
					t.Fatalf("claim %d (workshop %v) = %v, want %v", i, w, ok, tt.want[i])
				}
			}
		})
	}
}

// TestStorePublishesListing: the merchant's sell store lists its rows on
// the board once open, shows each sale, and goes off the board as it
// closes.
func TestStorePublishesListing(t *testing.T) {
	b := newStoreBrain(t, 1000, adenaStack(1000), skinLoot, swordLoot)
	b.cfg.Market = b.cfg.Stores
	b.world.Self.Sitting = true
	manage := PrivateStoreManageListSell{OwnerID: selfID, Adena: 1000, Candidates: []StoreItem{skinCand, swordCand}}
	runTrainerSteps(t, b, []trainerStep{
		{name: "stand up", at: time.Second, wantRule: "store", wantKind: ActSitStand},
		{name: "wait for the stand to end", at: 2 * time.Second, events: []Event{ChangeWaitType{ObjectID: selfID, Type: WaitStanding}}, wantRule: "store"},
		{name: "open", at: 5 * time.Second, wantRule: "store", wantKind: ActStoreManage},
		{name: "title", at: 7 * time.Second, events: []Event{manage}, wantRule: "store", wantKind: ActStoreTitle},
		{
			name: "list", at: 8 * time.Second, wantRule: "store", wantKind: ActStoreList,
			wantPayload: botwire.EncodeSetPrivateStoreListSell(false, []storeRow{{Object: 102, Count: 10, Price: 7}, {Object: 107, Count: 1, Price: 700}}),
		},
	})
	if v, ok := b.cfg.Stores.Snapshot(0, at(8*time.Second)); ok {
		t.Fatalf("board %+v before the store showed open, want nothing listed", v)
	}
	name := b.world.Self.Name
	listing := func(updated time.Duration, rows ...MarketSellRow) []MarketListing {
		return []MarketListing{{kind: storeSell, owner: selfID, name: name, sell: rows, updated: at(updated)}}
	}
	sword := MarketSellRow{item: stoneSword, count: 1, price: 700}
	steps := []struct {
		step  trainerStep
		moved bool
		want  []MarketListing
	}{
		{
			step:  trainerStep{name: "open for business", at: 10 * time.Second, setup: func(b *Brain) { b.world.Self.StoreType = storeTypeSell }, wantRule: "store"},
			moved: true, want: listing(10*time.Second, MarketSellRow{item: animalSkin, count: 10, price: 7}, sword),
		},
		{step: trainerStep{name: "no sale", at: 20 * time.Second, wantRule: "store"}, want: listing(10*time.Second, MarketSellRow{item: animalSkin, count: 10, price: 7}, sword)},
		{
			step: trainerStep{name: "six skins sold", at: 30 * time.Second, wantRule: "store", events: []Event{InventoryUpdate{Changes: []ItemChange{
				{State: ItemModified, Item: adenaStack(1042)}, {State: ItemModified, Item: Item{ObjectID: 102, TemplateID: animalSkin, Count: 4, SubCategory: 5}},
			}}}},
			moved: true, want: listing(30*time.Second, MarketSellRow{item: animalSkin, count: 4, price: 7}, sword),
		},
		{
			step: trainerStep{name: "the sword sold", at: 40 * time.Second, wantRule: "store", events: []Event{InventoryUpdate{Changes: []ItemChange{
				{State: ItemModified, Item: adenaStack(1742)}, {State: ItemRemoved, Item: swordLoot},
			}}}},
			moved: true, want: listing(40*time.Second, MarketSellRow{item: animalSkin, count: 4, price: 7}),
		},
		{
			step:  trainerStep{name: "closed", at: time.Minute, setup: func(b *Brain) { b.world.Self.StoreType = 0 }, wantRule: "store"},
			moved: true,
		},
	}
	seen, _ := b.cfg.Stores.Snapshot(0, at(8*time.Second))
	for _, s := range steps {
		runTrainerSteps(t, b, []trainerStep{s.step})
		now := at(s.step.at)
		v, moved := b.cfg.Stores.Snapshot(seen.version, now)
		if moved != s.moved {
			t.Fatalf("%s: version moved %v, want %v", s.step.name, moved, s.moved)
		}
		if moved {
			seen = v
		}
		got := boardView(t, b.cfg.Stores, now).listings
		for i := range got {
			got[i].town, got[i].at = 0, Point{}
		}
		if !reflect.DeepEqual(got, s.want) {
			t.Fatalf("%s: listings %+v, want %+v", s.step.name, got, s.want)
		}
	}
}

// TestStoreRunLeavesMarket: the store rule's stop hook gives the place
// back and takes the bot off the board when Run ends; other bots stay.
func TestStoreRunLeavesMarket(t *testing.T) {
	b := newStoreBrain(t, 1000)
	r := b.cfg.Stores
	b.cfg.Market = r
	id, _ := r.Claim(Point{}, false)
	b.store.claim, b.store.claimed, b.store.step = id, true, storeOpen
	r.Publish(id, MarketListing{kind: storeSell, owner: selfID}, t0)
	r.SetDemand(selfID, []DemandPiece{{item: 50, most: 10}})
	r.SetDemand(pcID, []DemandPiece{{item: 60, most: 10}})
	r.ClaimHandover(r.PostHandover(pcID, 7, 0, []int32{selfID}, 0, t0), selfID, 0, t0)
	done := make(chan struct{})
	close(done)
	if err := b.Run(done, nil); err != nil {
		t.Fatal(err)
	}
	v := boardView(t, r, t0)
	if r.Open() != 0 || len(v.listings) != 0 || len(v.handovers) != 0 || !reflect.DeepEqual(v.demand, []MarketDemand{{pcID, DemandPiece{item: 60, most: 10}}}) {
		t.Errorf("registry %d open, board %+v after Run, want only the other bot's demand", r.Open(), v)
	}
}

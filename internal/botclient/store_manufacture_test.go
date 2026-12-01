package botclient

import (
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// mfRecipes are wsRecipes with MP costs: a sword craft costs 40 MP, a helm
// craft 30.
func mfRecipes() map[int32]datapack.Recipe {
	r := maps.Clone(wsRecipes)
	sword, helm := r[wsSwordRcp], r[wsHelmRcp]
	sword.MPCost, helm.MPCost = 40, 30
	r[wsSwordRcp], r[wsHelmRcp] = sword, helm
	return r
}

// newManufactureBrain is a workshop in its town spell's sessions step,
// standing in the store registry's only town, the board its market board:
// Create Item 1, the sword and helm recipes in its dwarven book, the
// workshop fixture's recipes and gear on its travel map with the sword at
// 50000 adena (a fee of 1000) and the helm at 3000 (under FeeMin), the
// workshop persona's title, fee, MP idle and a fixed 10 minute session.
func newManufactureBrain(t *testing.T) *Brain {
	t.Helper()
	b := newStoreBrain(t, 0, adenaStack(1000))
	b.cfg.Market = b.cfg.Stores
	m := b.cfg.Travel
	m.recipes = mfRecipes()
	m.craftItems = indexCraftItems(m.recipes)
	m.gear = map[int32]gearItem{wsSword: {}, wsHelm: {}, wsShield: {}}
	m.prices = map[int32]int32{wsSword: 50000, wsHelm: 3000, wsShield: 9000, wsOre: 10, wsGem: 20}
	b.world.Recipes = RecipeBook{Dwarven: []int32{wsSwordRcp, wsHelmRcp}, DwarvenKnown: true, CommonKnown: true}
	b.world.Skills[skillCreateItem] = KnownSkill{ID: skillCreateItem, Level: 1}
	s := &b.world.Self
	s.HP, s.MaxHP, s.MP, s.MaxMP = 500, 500, 300, 300
	w := WorkshopPersona().Workshop
	b.persona.Workshop = wsPolicy(time.Hour, time.Hour)
	b.persona.Workshop.Title, b.persona.Workshop.FeePercent, b.persona.Workshop.FeeMin, b.persona.Workshop.MPIdle = w.Title, w.FeePercent, w.FeeMin, w.MPIdle
	b.persona.Store.SessionMin, b.persona.Store.SessionMax = 10*time.Minute, 10*time.Minute
	b.wireWorkshop()
	b.ws.town, b.ws.until, b.ws.step = true, at(time.Hour), wsSessions
	return b
}

// mfManage is the workshop manage list of the dwarven page: the sword and
// helm recipes, and a recipe id the travel map does not know.
var mfManage = RecipeShopManageList{
	OwnerID: selfID, Adena: 1000, Dwarven: true,
	Book: []botwire.WorkshopRecipe{{RecipeID: wsSwordRcp, Index: 1}, {RecipeID: 9999, Index: 2}, {RecipeID: wsHelmRcp, Index: 3}},
}

// mfRows is the list of mfManage: the targets by value, the sword at 2 %
// of 50000, the helm at FeeMin; never the unknown id, nor the shield, which
// the travel map knows but the server did not name.
var mfRows = []botwire.WorkshopOffer{{RecipeID: wsSwordRcp, Cost: 1000}, {RecipeID: wsHelmRcp, Cost: 100}}

// manufactureOpenSteps open the workshop: the town spell picks the session,
// the opening goes out at 2 s (the deadline at 10 min 2 s), the list at 4
// s (the MP idle clock's start) and the workshop shows open at 6 s.
func manufactureOpenSteps() []trainerStep {
	return []trainerStep{
		{name: "the town spell picks the workshop", at: time.Second},
		{name: "open", at: 2 * time.Second, wantRule: "store", wantKind: actStoreManage, wantPayload: botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture)},
		{name: "wait for the manage list", at: 2*time.Second + 500*time.Millisecond, wantRule: "store"},
		{name: "title", at: 3 * time.Second, events: []Event{mfManage}, wantRule: "store", wantKind: actStoreTitle, wantPayload: botwire.EncodeRequestRecipeShopMessageSet("Workshop")},
		{name: "list", at: 4 * time.Second, wantRule: "store", wantKind: actStoreList, wantPayload: botwire.EncodeRequestRecipeShopListSet(mfRows)},
		{name: "wait for the workshop", at: 5 * time.Second, wantRule: "store"},
		{
			// The server seats a crafter opening a workshop.
			name: "open for business", at: 6 * time.Second,
			setup:    func(b *Brain) { b.world.Self.StoreType = storeTypeManufacture },
			events:   []Event{ChangeWaitType{ObjectID: selfID, Type: WaitSitting}},
			wantRule: "store",
		},
	}
}

// TestManufactureSession walks a workshop session: the town spell picks
// it, it opens on the workshop place with action 37, titles and lists only
// the recipe ids the server named, publishes its recipes on the board,
// counts its orders, and ends at its deadline, idling with too little MP, on
// an attack or on a refused list; it then stands up, gives the place back
// and the next opening is Retry away.
func TestManufactureSession(t *testing.T) {
	quit := botwire.EncodeRequestRecipeShopManageQuit()
	closed := func(b *Brain) { b.world.Self.StoreType = 0 }
	lowMP := func(b *Brain) { b.world.Self.MP = 20 }
	stood := []Event{ChangeWaitType{ObjectID: selfID, Type: WaitStanding}}
	made := SystemMessage{ID: msgS2CreatedForS1ForS3Adena, Text: [2]string{"buyer"}}
	const deadline, listed = 10*time.Minute + 2*time.Second, 4 * time.Second
	idle := listed + 5*time.Minute
	tests := []struct {
		name string
		tail []trainerStep
		// endAt is when the session ended; orders and fees what it took in.
		endAt  time.Duration
		orders int
		fees   int64
	}{
		{
			name: "deadline: orders counted, MP left",
			tail: []trainerStep{
				{name: "order made", at: time.Minute, events: []Event{made}, wantRule: "store"},
				{
					name: "order of several units", at: 2 * time.Minute,
					events:   []Event{SystemMessage{ID: msgS2S3SCreatedForS1ForS4Adena, Text: [2]string{"buyer"}, Number: 3}},
					wantRule: "store",
				},
				{
					name: "order failed: the fee is paid all the same", at: 3 * time.Minute,
					events:   []Event{SystemMessage{ID: msgCreationOfS2ForS1AtS3AdenaFail, Text: [2]string{"buyer"}}, InventoryUpdate{Changes: []ItemChange{{State: ItemModified, Item: adenaStack(4000)}}}},
					wantRule: "store",
				},
				{name: "the customer's message is not an order", at: 4 * time.Minute, events: []Event{SystemMessage{ID: msgS1CreatedS2ForS3Adena, Text: [2]string{"other"}}}, wantRule: "store"},
				{name: "hold before the deadline", at: deadline - time.Second, wantRule: "store"},
				{name: "quit at the deadline", at: deadline, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
				{name: "stand up", at: deadline + time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
				{name: "stood: session over", at: deadline + 2*time.Second, events: stood},
			},
			endAt: deadline + 2*time.Second, orders: 3, fees: 3000,
		},
		{
			name: "MP idle",
			tail: []trainerStep{
				{name: "hold before MP idle", at: idle - time.Second, setup: lowMP, wantRule: "store"},
				{name: "quit after MP idle", at: idle, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
				{name: "stand up", at: idle + time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
				{name: "stood: session over", at: idle + 2*time.Second, events: stood},
			},
			endAt: idle + 2*time.Second,
		},
		{
			name: "an order restarts the MP idle clock",
			tail: []trainerStep{
				{name: "order made", at: 3 * time.Minute, setup: lowMP, events: []Event{made}, wantRule: "store"},
				{name: "no quit at the first MP idle", at: idle, wantRule: "store"},
				{name: "quit MP idle after the order", at: 8 * time.Minute, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
				{name: "stand up", at: 8*time.Minute + time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
				{name: "stood: session over", at: 8*time.Minute + 2*time.Second, events: stood},
			},
			endAt: 8*time.Minute + 2*time.Second, orders: 1,
		},
		{
			name: "MP enough for the helm: no MP idle",
			tail: []trainerStep{
				{name: "no quit at MP idle", at: idle, setup: func(b *Brain) { b.world.Self.MP = 30 }, wantRule: "store"},
				{name: "quit at the deadline", at: deadline, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
				{name: "stand up", at: deadline + time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
				{name: "stood: session over", at: deadline + 2*time.Second, events: stood},
			},
			endAt: deadline + 2*time.Second,
		},
		{
			name: "attack",
			tail: []trainerStep{
				{
					name: "quit", at: time.Minute,
					events:   []Event{Attack{AttackerID: kindsMob, Hits: []AttackHit{{TargetID: selfID, Damage: 12}}}},
					wantRule: "store", wantKind: actStoreQuit, wantPayload: quit,
				},
				{name: "stand up", at: time.Minute + time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
				{name: "stood: session over", at: time.Minute + 2*time.Second, events: stood},
			},
			endAt: time.Minute + 2*time.Second,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newManufactureBrain(t)
			b.world.Apply(NPCInfo{ObjectID: kindsMob, NPCID: 20001, Attackable: true, Pos: Point{X: 100}}, t0)
			runTrainerSteps(t, b, manufactureOpenSteps())
			st := &b.store
			if st.kind != storeManufacture || !st.claimed || !st.deadline.Equal(at(deadline)) {
				t.Fatalf("open workshop %+v, want it claimed with its deadline at %v", *st, at(deadline))
			}
			v := boardView(t, b.cfg.Stores, at(6*time.Second))
			want := []marketCraftRow{{recipe: wsSwordRcp, product: wsSword, fee: 1000}, {recipe: wsHelmRcp, product: wsHelm, fee: 100}}
			if len(v.listings) != 1 || v.listings[0].kind != storeManufacture || !reflect.DeepEqual(v.listings[0].craft, want) ||
				v.listings[0].createItem != 1 || v.listings[0].maxMP != 300 {
				t.Fatalf("board listings %+v, want the workshop's recipes %+v with Create Item 1 and max MP 300", v.listings, want)
			}
			for _, step := range tt.tail {
				runTrainerSteps(t, b, []trainerStep{step})
				if at(step.at).Before(at(tt.endAt)) && !b.store.claimed {
					t.Fatalf("%s: place released before the session ended", step.name)
				}
			}
			if st.active() || st.claimed || b.cfg.Stores.Open() != 0 || st.kind != storeSell || !st.nextAt.Equal(at(tt.endAt+5*time.Minute)) {
				t.Errorf("store %+v, registry %d open, want it ended, released and the next opening Retry after %v", *st, b.cfg.Stores.Open(), tt.endAt)
			}
			if st.craft.orders != tt.orders || st.craft.fees != tt.fees {
				t.Errorf("orders %d fees %d, want %d and %d", st.craft.orders, st.craft.fees, tt.orders, tt.fees)
			}
			if v := boardView(t, b.cfg.Stores, at(tt.endAt)); len(v.listings) != 0 {
				t.Errorf("board listings %+v after the session, want none", v.listings)
			}
		})
	}
}

// TestManufactureOpeningRefused: a manage list after the list went out is
// the server refusing it; an empty book opens no workshop.
func TestManufactureOpeningRefused(t *testing.T) {
	t.Run("list refused", func(t *testing.T) {
		b := newManufactureBrain(t)
		steps := manufactureOpenSteps()[:5]
		steps = append(steps,
			trainerStep{name: "refused: quit", at: 5 * time.Second, events: []Event{mfManage}, wantRule: "store", wantKind: actStoreQuit, wantPayload: botwire.EncodeRequestRecipeShopManageQuit()},
		)
		runTrainerSteps(t, b, steps)
		if st := &b.store; st.active() || st.claimed || st.kind != storeSell || !st.nextAt.Equal(at(5*time.Second+5*time.Minute)) {
			t.Fatalf("store %+v, want the opening ended and the next Retry away", *st)
		}
	})
	t.Run("empty book", func(t *testing.T) {
		b := newManufactureBrain(t)
		b.world.Recipes = RecipeBook{DwarvenKnown: true, CommonKnown: true}
		runTrainerSteps(t, b, []trainerStep{{name: "no pick", at: time.Second}, {name: "no opening", at: 2 * time.Second}})
		if st := &b.store; st.active() || st.claimed || st.kind != storeSell {
			t.Fatalf("store %+v, want no workshop", *st)
		}
	})
	t.Run("no recipe the travel map knows: no list", func(t *testing.T) {
		b := newManufactureBrain(t)
		unknown := RecipeShopManageList{OwnerID: selfID, Dwarven: true, Book: []botwire.WorkshopRecipe{{RecipeID: 9999, Index: 1}}}
		steps := manufactureOpenSteps()[:3]
		steps = append(steps,
			trainerStep{name: "title", at: 3 * time.Second, events: []Event{unknown}, wantRule: "store", wantKind: actStoreTitle},
			trainerStep{name: "quit", at: 4 * time.Second, wantRule: "store", wantKind: actStoreQuit, wantPayload: botwire.EncodeRequestRecipeShopManageQuit()},
		)
		runTrainerSteps(t, b, steps)
		if st := &b.store; st.active() || st.claimed {
			t.Fatalf("store %+v, want the opening ended", *st)
		}
	})
}

// TestWorkshopRows checks the workshop list's order and cap: hand-over
// recipes first, then targets and their intermediates, then demand, then
// the rest by product value, only ids the manage list named, at most 20.
func TestWorkshopRows(t *testing.T) {
	// Twenty-five extra recipes, products worth 100 to 2500, none of them
	// gear (no target), all in the book.
	const extra = int32(8000)
	setup := func(b *Brain, n int) []int32 {
		book := []int32{wsSwordRcp, wsHelmRcp}
		for i := range int32(n) {
			id, product := extra+i, extra+100+i
			b.cfg.Travel.recipes[id] = datapack.Recipe{
				ID: id, Level: 1, SuccessRate: 100, Dwarven: true, MPCost: 10,
				Materials: []datapack.Ingredient{{ItemID: wsOre, Count: 1}}, Product: datapack.Ingredient{ItemID: product, Count: 1},
			}
			b.cfg.Travel.prices[product] = 100 * (i + 1)
			book = append(book, id)
		}
		b.cfg.Travel.craftItems = indexCraftItems(b.cfg.Travel.recipes)
		return book
	}
	tests := []struct {
		name  string
		extra int
		// prep runs on the brain with the book; want are the listed ids.
		prep func(b *Brain)
		want []int32
	}{
		{
			name: "targets, then the rest by value", extra: 3,
			want: []int32{wsSwordRcp, wsHelmRcp, extra + 2, extra + 1, extra},
		},
		{
			name: "hand-over first, demand before the rest", extra: 3,
			prep: func(b *Brain) {
				r := b.cfg.Market
				id := r.postHandover(pcID, extra, 0, []int32{selfID}, 0, t0)
				r.claimHandover(id, selfID, 0, t0)
				r.setDemand(pcID, []demandPiece{{item: extra + 101, most: 500}})
				b.readBoard(t0)
			},
			want: []int32{extra, wsSwordRcp, wsHelmRcp, extra + 1, extra + 2},
		},
		{
			name: "another crafter's hand-over is not first", extra: 3,
			prep: func(b *Brain) {
				r := b.cfg.Market
				id := r.postHandover(pcID, extra, 0, []int32{kindsCustomer}, 0, t0)
				r.claimHandover(id, kindsCustomer, 0, t0)
				b.readBoard(t0)
			},
			want: []int32{wsSwordRcp, wsHelmRcp, extra + 2, extra + 1, extra},
		},
		{
			name: "at most 20", extra: 25,
			want: append([]int32{wsSwordRcp, wsHelmRcp}, func() []int32 {
				var ids []int32
				for i := int32(24); len(ids) < 18; i-- {
					ids = append(ids, extra+i)
				}
				return ids
			}()...),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newManufactureBrain(t)
			b.store.craft.book = setup(b, tt.extra)
			if tt.prep != nil {
				tt.prep(b)
			}
			rows := b.workshopRows()
			var got []int32
			for _, r := range rows {
				got = append(got, r.RecipeID)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("listed %v, want %v", got, tt.want)
			}
			if len(b.store.craft.rows) != len(rows) || b.store.craft.cheapest != 10 {
				t.Fatalf("kept rows %d cheapest %d, want %d rows, cheapest 10 MP", len(b.store.craft.rows), b.store.craft.cheapest, len(rows))
			}
		})
	}
}

// TestWorkshopFee: 2 % of the product's reference value, at least 100,
// 100 for a product with no reference price.
func TestWorkshopFee(t *testing.T) {
	b := newManufactureBrain(t)
	b.cfg.Travel.recipes[8000] = datapack.Recipe{ID: 8000, Product: datapack.Ingredient{ItemID: 8100, Count: 10}}
	b.cfg.Travel.prices[8100] = 2000
	for _, tt := range []struct {
		name   string
		recipe int32
		want   int32
	}{
		{"2 % of the reference price", wsSwordRcp, 1000},
		{"FeeMin over 2 %", wsHelmRcp, 100},
		{"the yield counts", 8000, 400},
		{"no reference price", 7777, 100},
	} {
		if got := b.workshopFee(tt.recipe); got != tt.want {
			t.Errorf("%s: fee %d, want %d", tt.name, got, tt.want)
		}
	}
}

// TestWorkshopPersonaSessions: the workshop's session defaults (D57).
func TestWorkshopPersonaSessions(t *testing.T) {
	p := WorkshopPersona()
	w := p.Workshop
	if w.Title == "" || !storeTitleFits(w.Title) || w.FeePercent != 2 || w.FeeMin != 100 || w.MPIdle != 5*time.Minute {
		t.Fatalf("Workshop = %+v, want a title, fee 2 %% min 100 and MP idle 5 min", w)
	}
	if p.Store.SessionMin != 10*time.Minute || p.Store.SessionMax != 20*time.Minute {
		t.Fatalf("Store sessions %v-%v, want 10-20 min", p.Store.SessionMin, p.Store.SessionMax)
	}
}

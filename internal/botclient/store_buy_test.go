package botclient

import (
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// buyOre and buyGem are the buy fixture's material stacks: one unit of
// each, what the buy store may list. buyFlux is a sellable untradable
// stack the manage list shows too.
var (
	buyOre  = Item{ObjectID: 9501, TemplateID: wsOre, Count: 1}
	buyGem  = Item{ObjectID: 9502, TemplateID: wsGem, Count: 1}
	buyFlux = Item{ObjectID: 9503, TemplateID: wsStone, Count: 7}
)

// buyManage is the buy store manage list of the fixture: the ore, the gem
// and the untradable stone.
var buyManage = PrivateStoreManageListBuy{
	OwnerID: selfID, Adena: 1000,
	Candidates: []botwire.BuyStoreItem{
		{TemplateID: wsOre, Count: 1, ReferencePrice: 300},
		{TemplateID: wsStone, Count: 7, ReferencePrice: 5},
		{TemplateID: wsGem, Count: 1, ReferencePrice: 400},
	},
}

// newBuyBrain is newManufactureBrain with a buy store's work: one ore
// (300 adena, a sword lacks 1 more) and one gem (400 adena, a helm lacks 2
// more) carried, both stackable and sold by no merchant, 1000 adena over a
// reserve floor of 500 (Gear.KeepAdena), a fixed 70 % markup (ore 210,
// gem 280), and the stone untradable (no reference price).
func newBuyBrain(t *testing.T, items ...Item) *Brain {
	t.Helper()
	b := newManufactureBrain(t)
	m := b.cfg.Travel
	m.prices[wsOre], m.prices[wsGem] = 300, 400
	m.stackable = map[int32]bool{wsOre: true, wsGem: true, wsStone: true}
	m.spawnedSold = map[int32]bool{}
	b.persona.Workshop.BuyMarkupMin, b.persona.Workshop.BuyMarkupMax = 70, 70
	b.persona.Shop.KeepAdena, b.persona.Gear.KeepAdena = 0, 500
	if items == nil {
		items = []Item{adenaStack(1000), buyOre, buyGem, buyFlux}
	}
	b.world.Apply(ItemList{Items: items}, t0)
	return b
}

// TestBuyListRows: the list names only the manage list's candidates the
// shortfall lacks, tradable and sold by no merchant, the most valuable
// first, at the markup, cut to the adena past the reserve floor and to the
// buy store limit.
func TestBuyListRows(t *testing.T) {
	gem := func(n int32) botwire.BuyListRow { return botwire.BuyListRow{TemplateID: wsGem, Count: n, Price: 280} }
	ore := botwire.BuyListRow{TemplateID: wsOre, Count: 1, Price: 210}
	tests := []struct {
		name   string
		items  []Item
		setup  func(b *Brain)
		manage []botwire.BuyStoreItem
		want   []botwire.BuyListRow
	}{
		{name: "cut to the adena past the floor: the gem row lists the unit it covers", want: []botwire.BuyListRow{gem(1), ore}},
		{name: "adena enough: each row the shortfall's need", items: []Item{adenaStack(2000), buyOre, buyGem}, want: []botwire.BuyListRow{gem(2), ore}},
		{name: "nothing past the floor", items: []Item{adenaStack(700), buyOre, buyGem}},
		{
			name:  "a merchant sells the gem: never listed",
			setup: func(b *Brain) { b.cfg.Travel.spawnedSold[wsGem] = true },
			want:  []botwire.BuyListRow{ore},
		},
		{
			name:  "an untradable candidate is never listed",
			setup: func(b *Brain) { delete(b.cfg.Travel.prices, wsGem) },
			want:  []botwire.BuyListRow{ore},
		},
		{
			name:   "a material held by no unit is not a candidate, never listed",
			items:  []Item{adenaStack(1000), buyOre},
			manage: []botwire.BuyStoreItem{{TemplateID: wsOre, Count: 1}},
			want:   []botwire.BuyListRow{ore},
		},
		{
			name: "the warehouse covers the helm: no gem",
			setup: func(b *Brain) {
				b.wh.private = WarehouseStatus{Known: true, Contents: []WarehouseItem{{TemplateID: wsGem, Count: 2}}}
			},
			want: []botwire.BuyListRow{ore},
		},
		{
			name:  "the buy store limit",
			setup: func(b *Brain) { b.world.Self.StorageLimits.BuyStore = 1 },
			want:  []botwire.BuyListRow{gem(1)},
		},
		{
			name:  "a template that does not stack lists one unit",
			items: []Item{adenaStack(2000), buyOre, buyGem},
			setup: func(b *Brain) { b.cfg.Travel.stackable[wsGem] = false },
			want:  []botwire.BuyListRow{gem(1), ore},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newBuyBrain(t, tt.items...)
			if tt.setup != nil {
				tt.setup(b)
			}
			b.store.kind, b.store.buy.markup = storeBuy, 70
			b.store.buy.candidates = buyManage.Candidates
			if tt.manage != nil {
				b.store.buy.candidates = tt.manage
			}
			got := b.buyListRows()
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rows %+v, want %+v", got, tt.want)
			}
			var total int64
			for _, r := range got {
				total += int64(r.Count) * int64(r.Price)
			}
			if budget := b.buyBudget(); total > budget {
				t.Fatalf("total %d over the budget %d", total, budget)
			}
		})
	}
}

// TestBuyWork: the buy kind has work while a shortfall material it holds a
// unit of is listable and the adena past the floor covers a unit of it.
func TestBuyWork(t *testing.T) {
	tests := []struct {
		name  string
		items []Item
		setup func(b *Brain)
		want  bool
	}{
		{name: "ore and gem lacking, held and covered", want: true},
		{name: "no unit held", items: []Item{adenaStack(1000)}},
		{name: "the adena past the floor covers no unit", items: []Item{adenaStack(700), buyOre, buyGem}},
		{name: "a unit at BuyMarkupMax covered", items: []Item{adenaStack(710), buyOre}, want: true},
		{name: "no buy store", setup: func(b *Brain) { b.persona.Workshop.BuyMarkupMax = 0 }},
		{
			name:  "merchants sell both",
			setup: func(b *Brain) { b.cfg.Travel.spawnedSold[wsOre], b.cfg.Travel.spawnedSold[wsGem] = true, true },
		},
		{
			name: "the shortfall is met",
			items: []Item{
				adenaStack(1000), {ObjectID: 9501, TemplateID: wsOre, Count: 2}, {ObjectID: 9502, TemplateID: wsGem, Count: 3},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newBuyBrain(t, tt.items...)
			if tt.setup != nil {
				tt.setup(b)
			}
			if got := b.buyWork(); got != tt.want {
				t.Fatalf("buyWork = %v, want %v", got, tt.want)
			}
		})
	}
}

// buyOpenSteps open the buy store: the town spell picks the session, the
// opening goes out at 2 s (the deadline at 10 min 2 s), the title and the
// list cut to adena at 3 and 4 s, and the store shows open at 6 s.
func buyOpenSteps() []trainerStep {
	rows := []botwire.BuyListRow{{TemplateID: wsGem, Count: 1, Price: 280}, {TemplateID: wsOre, Count: 1, Price: 210}}
	return []trainerStep{
		{name: "the town spell picks the buy store", at: time.Second},
		{name: "open", at: 2 * time.Second, wantRule: "store", wantKind: actStoreManage, wantPayload: botwire.EncodeRequestPrivateStoreManageBuy()},
		{name: "wait for the manage list", at: 2*time.Second + 500*time.Millisecond, wantRule: "store"},
		{name: "title", at: 3 * time.Second, events: []Event{buyManage}, wantRule: "store", wantKind: actStoreTitle, wantPayload: botwire.EncodeSetPrivateStoreMsgBuy("Workshop")},
		{name: "list", at: 4 * time.Second, wantRule: "store", wantKind: actStoreList, wantPayload: botwire.EncodeSetPrivateStoreListBuy(rows)},
		{name: "wait for the store", at: 5 * time.Second, wantRule: "store"},
		{
			name: "open for business", at: 6 * time.Second,
			setup:    func(b *Brain) { b.world.Self.StoreType = storeTypeBuy },
			events:   []Event{ChangeWaitType{ObjectID: selfID, Type: WaitSitting}},
			wantRule: "store",
		},
	}
}

// TestBuySession walks a buy store session: the town spell picks it, it
// opens on an ordinary place with 0x90, titles and lists, publishes its
// rows with their still-wanted counts on the board, and ends when the
// server empties it, its shortfall is met, at its deadline or on an
// attack; then the place goes back and the next opening is Retry away.
func TestBuySession(t *testing.T) {
	quit := botwire.EncodeRequestPrivateStoreQuitBuy()
	closed := func(b *Brain) { b.world.Self.StoreType = 0 }
	stood := []Event{ChangeWaitType{ObjectID: selfID, Type: WaitStanding}}
	bought := func(gems, ores int32) Event {
		return InventoryUpdate{Changes: []ItemChange{
			{State: ItemModified, Item: Item{ObjectID: buyGem.ObjectID, TemplateID: wsGem, Count: gems}},
			{State: ItemModified, Item: Item{ObjectID: buyOre.ObjectID, TemplateID: wsOre, Count: ores}},
		}}
	}
	const deadline = 10*time.Minute + 2*time.Second
	tests := []struct {
		name  string
		tail  []trainerStep
		endAt time.Duration
		// wanted are the board's rows at the end of the tail's first step.
		wanted []marketBuyRow
	}{
		{
			name: "the server empties the list",
			tail: []trainerStep{
				{name: "a seller fills the gem row", at: time.Minute, events: []Event{bought(2, 1)}, wantRule: "store"},
				{name: "the store closes: session over, the bot seated", at: time.Minute + time.Second, setup: closed, wantRule: "store"},
			},
			endAt: time.Minute + time.Second,
		},
		{
			name: "the shortfall is met",
			tail: []trainerStep{
				{name: "a seller sells one gem: still lacking", at: time.Minute, events: []Event{bought(2, 1)}, wantRule: "store"},
				{
					name: "the warehouse look covers the rest: quit on the next update", at: 2 * time.Minute,
					setup: func(b *Brain) {
						b.wh.private = WarehouseStatus{Known: true, Contents: []WarehouseItem{{TemplateID: wsGem, Count: 1}}}
					},
					events: []Event{bought(2, 2)}, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit,
				},
				{name: "stand up", at: 2*time.Minute + time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
				{name: "stood: session over", at: 2*time.Minute + 2*time.Second, events: stood},
			},
			endAt:  2*time.Minute + 2*time.Second,
			wanted: []marketBuyRow{{item: wsGem, count: 1, price: 280, wanted: 0}, {item: wsOre, count: 1, price: 210, wanted: 1}},
		},
		{
			name: "deadline",
			tail: []trainerStep{
				{name: "hold before the deadline", at: deadline - time.Second, wantRule: "store"},
				{name: "quit at the deadline", at: deadline, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
				{name: "stand up", at: deadline + time.Second, setup: closed, wantRule: "store", wantKind: actSitStand},
				{name: "stood: session over", at: deadline + 2*time.Second, events: stood},
			},
			endAt:  deadline + 2*time.Second,
			wanted: []marketBuyRow{{item: wsGem, count: 1, price: 280, wanted: 1}, {item: wsOre, count: 1, price: 210, wanted: 1}},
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
			b := newBuyBrain(t)
			b.world.Apply(NPCInfo{ObjectID: kindsMob, NPCID: 20001, Attackable: true, Pos: Point{X: 100}}, t0)
			runTrainerSteps(t, b, buyOpenSteps())
			st := &b.store
			if st.kind != storeBuy || !st.claimed || !st.deadline.Equal(at(deadline)) {
				t.Fatalf("open buy store %+v, want it claimed with its deadline at %v", *st, at(deadline))
			}
			v := boardView(t, b.cfg.Stores, at(6*time.Second))
			want := []marketBuyRow{{item: wsGem, count: 1, price: 280, wanted: 1}, {item: wsOre, count: 1, price: 210, wanted: 1}}
			if len(v.listings) != 1 || v.listings[0].kind != storeBuy || !reflect.DeepEqual(v.listings[0].buy, want) {
				t.Fatalf("board listings %+v, want the buy rows %+v", v.listings, want)
			}
			for i, step := range tt.tail {
				runTrainerSteps(t, b, []trainerStep{step})
				if at(step.at).Before(at(tt.endAt)) && !b.store.claimed {
					t.Fatalf("%s: place released before the session ended", step.name)
				}
				if i == 0 && tt.wanted != nil {
					if v := boardView(t, b.cfg.Stores, at(step.at)); len(v.listings) != 1 || !reflect.DeepEqual(v.listings[0].buy, tt.wanted) {
						t.Fatalf("%s: board listings %+v, want the buy rows %+v", step.name, v.listings, tt.wanted)
					}
				}
			}
			if st.active() || st.claimed || b.cfg.Stores.Open() != 0 || st.kind != storeSell || !st.nextAt.Equal(at(tt.endAt+5*time.Minute)) {
				t.Errorf("store %+v, registry %d open, want it ended, released and the next opening Retry after %v", *st, b.cfg.Stores.Open(), tt.endAt)
			}
			if st.buy.rows != nil || st.buy.candidates != nil || st.sold != 0 {
				t.Errorf("buy session %+v sold %d after the session, want it cleared and nothing sold", st.buy, st.sold)
			}
			if v := boardView(t, b.cfg.Stores, at(tt.endAt)); len(v.listings) != 0 {
				t.Errorf("board listings %+v after the session, want none", v.listings)
			}
		})
	}
}

// TestBuyOpeningRefused: a manage list after the list went out is the
// server refusing it (ExceededTheMaximum, PurchasePriceHigherThanMoney);
// a list with no row quits instead of sending an empty one.
func TestBuyOpeningRefused(t *testing.T) {
	quit := botwire.EncodeRequestPrivateStoreQuitBuy()
	t.Run("list refused", func(t *testing.T) {
		b := newBuyBrain(t)
		steps := append(buyOpenSteps()[:5],
			trainerStep{name: "refused: quit", at: 5 * time.Second, events: []Event{buyManage}, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
		)
		runTrainerSteps(t, b, steps)
		if st := &b.store; st.active() || st.claimed || st.kind != storeSell || !st.nextAt.Equal(at(5*time.Second+5*time.Minute)) {
			t.Fatalf("store %+v, want the opening ended and the next Retry away", *st)
		}
	})
	t.Run("no candidate listable: no list", func(t *testing.T) {
		b := newBuyBrain(t)
		none := PrivateStoreManageListBuy{OwnerID: selfID, Adena: 1000, Candidates: []botwire.BuyStoreItem{{TemplateID: wsStone, Count: 7}}}
		steps := append(buyOpenSteps()[:3],
			trainerStep{name: "title", at: 3 * time.Second, events: []Event{none}, wantRule: "store", wantKind: actStoreTitle},
			trainerStep{name: "quit", at: 4 * time.Second, wantRule: "store", wantKind: actStoreQuit, wantPayload: quit},
		)
		runTrainerSteps(t, b, steps)
		if st := &b.store; st.active() || st.claimed {
			t.Fatalf("store %+v, want the opening ended", *st)
		}
	})
}

// TestWorkshopPersonaBuyMarkup: the buy store pays 60-80 % of reference
// (D57), and a drawn markup stays in the range.
func TestWorkshopPersonaBuyMarkup(t *testing.T) {
	w := WorkshopPersona().Workshop
	if w.BuyMarkupMin != 60 || w.BuyMarkupMax != 80 {
		t.Fatalf("BuyMarkup %d-%d, want 60-80", w.BuyMarkupMin, w.BuyMarkupMax)
	}
	b := newBuyBrain(t)
	b.persona.Workshop.BuyMarkupMin, b.persona.Workshop.BuyMarkupMax = w.BuyMarkupMin, w.BuyMarkupMax
	for range 50 {
		b.store.kind, b.store.step = storeBuy, storeAskManage
		b.buyManageList(buyManage)
		if m := b.store.buy.markup; m < 60 || m > 80 {
			t.Fatalf("markup %d, want 60-80", m)
		}
	}
}

// TestBuyListableDatapack: on the shipped datapack, Gemstone C (a spawned
// merchant sells it) and an untradable item are never listed, while the
// basic materials only the unspawned Sales Cat of the Ivory Tower sells
// are: no merchant sells them to the bot.
func TestBuyListableDatapack(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := datapack.Load(dir)
	if err != nil {
		t.Fatalf("Load(%s): %v", dir, err)
	}
	b := newBuyBrain(t)
	b.cfg.Travel = NewTravelMap(dp, DefaultSupplyConfig())
	for _, tt := range []struct {
		name string
		id   int32
		want bool
	}{
		{"Gemstone C", 2131, false},
		{"Kendell's 1st Order, untradable", 1836, false},
		{"Animal Bone", 1872, true},
		{"Coarse Bone Powder", 1881, true},
	} {
		if got := b.buyListable(tt.id); got != tt.want {
			t.Errorf("buyListable(%s %d) = %v, want %v", tt.name, tt.id, got, tt.want)
		}
	}
}

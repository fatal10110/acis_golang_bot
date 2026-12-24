package store

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

var buyCands = []botwire.BuyStoreItem{
	{TemplateID: oreT, Count: 1, ReferencePrice: 300},
	{TemplateID: stoneT, Count: 7, ReferencePrice: 5},
	{TemplateID: gemT, Count: 1, ReferencePrice: 400},
}

func buyRow(t, n, price int32) botwire.BuyListRow {
	return botwire.BuyListRow{TemplateID: t, Count: n, Price: price}
}

// newBuyRig is a workshop with a buy store's work: one ore (300 adena, a sword lacks 1 more) and
// one gem (400 adena, a helm lacks 2 more) carried, both sold by no merchant, 1000 adena over a
// reserve floor of 500, a fixed 70 % markup (ore 210, gem 280), and the stone with no price.
func newBuyRig(t testing.TB, edit func(dp *datapack.Datapack), items ...botclient.Item) *srig {
	t.Helper()
	if items == nil {
		items = []botclient.Item{adena(1000), ore1, gem1, {ObjectID: 9503, TemplateID: stoneT, Count: 7}}
	}
	s := newSessionRig(t, edit, items...)
	s.ss.buy.markup, s.ss.buy.candidates = 70, buyCands
	s.rig.s.kind = Buy
	return s
}

// TestBuyListRows: the list names only the manage list's candidates the shortfall lacks, tradable
// and sold by no merchant, the most valuable first, at the markup, cut to the adena past the
// reserve floor and to the buy store limit.
func TestBuyListRows(t *testing.T) {
	tests := []struct {
		name   string
		items  []botclient.Item
		edit   func(dp *datapack.Datapack)
		setup  func(s *srig)
		manage []botwire.BuyStoreItem
		want   []botwire.BuyListRow
	}{
		{name: "cut to the adena past the floor: the gem row lists the unit it covers", want: []botwire.BuyListRow{buyRow(gemT, 1, 280), buyRow(oreT, 1, 210)}},
		{name: "adena enough: each row the shortfall's need", items: []botclient.Item{adena(2000), ore1, gem1}, want: []botwire.BuyListRow{buyRow(gemT, 2, 280), buyRow(oreT, 1, 210)}},
		{name: "nothing past the floor", items: []botclient.Item{adena(700), ore1, gem1}},
		{
			name: "a merchant sells the gem: never listed",
			edit: sells(gemT),
			want: []botwire.BuyListRow{buyRow(oreT, 1, 210)},
		},
		{
			name: "an untradable candidate is never listed",
			edit: func(dp *datapack.Datapack) { delete(dp.Prices, gemT) },
			want: []botwire.BuyListRow{buyRow(oreT, 1, 210)},
		},
		{
			name:   "a material held by no unit is not a candidate, never listed",
			items:  []botclient.Item{adena(1000), ore1},
			manage: []botwire.BuyStoreItem{{TemplateID: oreT, Count: 1}},
			want:   []botwire.BuyListRow{buyRow(oreT, 1, 210)},
		},
		{
			name: "the warehouse covers the helm: no gem",
			setup: func(s *srig) {
				s.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{{TemplateID: gemT, Count: 2}}}
			},
			want: []botwire.BuyListRow{buyRow(oreT, 1, 210)},
		},
		{
			name:  "the buy store limit",
			setup: func(s *srig) { s.w.Self.StorageLimits.BuyStore = 1 },
			want:  []botwire.BuyListRow{buyRow(gemT, 1, 280)},
		},
		{
			name:  "a template that does not stack lists one unit",
			items: []botclient.Item{adena(2000), ore1, gem1},
			edit:  func(dp *datapack.Datapack) { dp.Stackable[gemT] = false },
			want:  []botwire.BuyListRow{buyRow(gemT, 1, 280), buyRow(oreT, 1, 210)},
		},
		{
			name:   "a candidate the owner holds none of is never listed",
			manage: []botwire.BuyStoreItem{{TemplateID: oreT}, {TemplateID: gemT, Count: 1}},
			want:   []botwire.BuyListRow{buyRow(gemT, 1, 280)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newBuyRig(t, tt.edit, tt.items...)
			if tt.setup != nil {
				tt.setup(s)
			}
			if tt.manage != nil {
				s.ss.buy.candidates = tt.manage
			}
			got := s.ss.buyListRows()
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rows %+v, want %+v", got, tt.want)
			}
			var total int64
			for _, r := range got {
				total += int64(r.Count) * int64(r.Price)
			}
			if budget := s.ss.buyBudget(); total > budget {
				t.Fatalf("total %d over the budget %d", total, budget)
			}
			if len(s.ss.buy.rows) != len(got) {
				t.Errorf("the session keeps %d rows for the board, want %d", len(s.ss.buy.rows), len(got))
			}
		})
	}
}

// sells makes a spawned merchant sell template t.
func sells(t int32) func(dp *datapack.Datapack) {
	return func(dp *datapack.Datapack) {
		dp.NPCs = map[int32]datapack.NPC{30001: {Type: "Merchant"}}
		dp.Spawnlist = &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: []datapack.Spawn{{NPCID: 30001, Positions: []datapack.Position{{X: 100}}}}}}}
		dp.BuyLists = append(dp.BuyLists, datapack.BuyList{ID: 1, NPCID: 30001, Products: []datapack.Product{{ItemID: t, Price: 1}}})
	}
}

// TestBuyListGearRows: while Crystal D is short the rows left take one unit of each +0 candidate of
// gear to crystallize that crafting would buy, the most valuable first, at the markup, noting the
// objects carried then; a full list, no shortage, an enchanted candidate or a row the budget cannot
// cover take none.
func TestBuyListGearRows(t *testing.T) {
	cands := append([]botwire.BuyStoreItem{
		{TemplateID: swordT, Count: 1, ReferencePrice: 50000},
		{TemplateID: helmT, Count: 1, ReferencePrice: 3000},
		{TemplateID: shieldT, Count: 1, ReferencePrice: 9000, Enchant: 1},
	}, buyCands...)
	mats := []botwire.BuyListRow{buyRow(gemT, 2, 280), buyRow(oreT, 1, 210)}
	items := []botclient.Item{adena(20000), ore1, gem1, {ObjectID: 9601, TemplateID: helmT, Count: 1}}
	tests := []struct {
		name  string
		setup func(s *srig)
		want  []botwire.BuyListRow
		held  bool
	}{
		{name: "short: the gear row follows the materials", want: append(slicesClone(mats), buyRow(helmT, 1, 2100)), held: true},
		{name: "crystal D not short", setup: func(s *srig) { s.short = false }, want: mats},
		{name: "crafting buys none of it", setup: func(s *srig) { s.buyGear = nil }, want: mats},
		{name: "the list is full", setup: func(s *srig) { s.w.Self.StorageLimits.BuyStore = 2 }, want: mats},
		{name: "the budget covers no gear row", setup: func(s *srig) { s.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1500), ore1, gem1}}, t0) }, want: mats},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newBuyRig(t, nil, items...)
			s.short, s.buyGear = true, map[int32]bool{swordT: true, helmT: true, shieldT: true}
			s.ss.buy.candidates = cands
			if tt.setup != nil {
				tt.setup(s)
			}
			got := s.ss.buyListRows()
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("rows %+v, want %+v", got, tt.want)
			}
			if held := s.ss.buy.held != nil; held != tt.held {
				t.Errorf("held objects noted %v, want %v", held, tt.held)
			}
			if tt.held && (!s.ss.buy.held[9601] || !s.ss.buy.rows[len(got)-1].gear || s.ss.buy.rows[0].gear) {
				t.Errorf("held %v rows %+v, want the carried helm held and only the last row gear", s.ss.buy.held, s.ss.buy.rows)
			}
		})
	}
}

func slicesClone[T any](s []T) []T { return append([]T(nil), s...) }

// TestBuyWork: the buy kind has work while a shortfall material it holds a unit of is listable and
// the adena past the floor covers a unit of it, or while gear to crystallize is wanted.
func TestBuyWork(t *testing.T) {
	tests := []struct {
		name  string
		items []botclient.Item
		edit  func(dp *datapack.Datapack)
		setup func(s *srig)
		want  bool
	}{
		{name: "ore and gem lacking, held and covered", want: true},
		{name: "no unit held", items: []botclient.Item{adena(1000)}},
		{name: "the adena past the floor covers no unit", items: []botclient.Item{adena(700), ore1, gem1}},
		{name: "a unit at BuyMarkupMax covered", items: []botclient.Item{adena(710), ore1}, want: true},
		{name: "a unit at BuyMarkupMax not covered", items: []botclient.Item{adena(709), ore1}},
		{name: "no buy store", setup: func(s *srig) { s.cfg.Persona.Workshop.BuyMarkupMax = 0 }},
		{name: "merchants sell both", edit: func(dp *datapack.Datapack) { sells(oreT)(dp); sells(gemT)(dp) }},
		{
			name: "the shortfall is met",
			items: []botclient.Item{
				adena(1000), {ObjectID: 9501, TemplateID: oreT, Count: 2}, {ObjectID: 9502, TemplateID: gemT, Count: 3},
			},
		},
		{name: "no material, but gear to crystallize", items: []botclient.Item{adena(1000)}, setup: func(s *srig) { s.gearWork = true }, want: true},
		{name: "no travel map", setup: func(s *srig) { s.cfg.Travel = nil }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newBuyRig(t, tt.edit, tt.items...)
			if tt.setup != nil {
				tt.setup(s)
			}
			if got := s.ss.BuyWork(); got != tt.want {
				t.Fatalf("BuyWork = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestBuyNeeds: the shortfall by template, adena never a material, a shot lacking its crystal no
// target; the gear's reads missing answer none.
func TestBuyNeeds(t *testing.T) {
	s := newBuyRig(t, nil)
	if got, want := s.ss.BuyNeeds(), map[int32]int64{oreT: 1, gemT: 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("BuyNeeds = %v, want %v", got, want)
	}
	s.ss.r.Gear = nil
	if got := s.ss.BuyNeeds(); got != nil {
		t.Errorf("BuyNeeds with no gear read = %v, want none", got)
	}
	s = newBuyRig(t, nil)
	s.cfg.Travel = nil
	if got := s.ss.BuyNeeds(); got != nil {
		t.Errorf("BuyNeeds with no travel map = %v, want none", got)
	}
}

// TestBuyListable: tradable with a price and sold by no spawned merchant.
func TestBuyListable(t *testing.T) {
	s := newBuyRig(t, sells(helmT))
	for _, c := range []struct {
		id   int32
		want bool
	}{{oreT, true}, {stoneT, false}, {helmT, false}} {
		if got := s.ss.BuyListable(c.id); got != c.want {
			t.Errorf("BuyListable(%d) = %v, want %v", c.id, got, c.want)
		}
	}
	s.cfg.Travel = nil
	if s.ss.BuyListable(oreT) {
		t.Error("a buy store lists with no travel map")
	}
}

// TestBuyManageList: the manage list of the opening takes the candidates and draws the markup;
// another owner's, another kind's or one outside the opening is ignored; one after the list went out
// is the server refusing it.
func TestBuyManageList(t *testing.T) {
	mine := botclient.PrivateStoreManageListBuy{OwnerID: selfID, Candidates: buyCands}
	t.Run("the opening's", func(t *testing.T) {
		s := newBuyRig(t, nil)
		s.ss.buy = buySession{}
		s.rig.s.setStep(askManage)
		s.ss.BuyManageList(mine)
		if s.rig.s.step != manage || !reflect.DeepEqual(s.ss.buy.candidates, buyCands) || s.ss.buy.markup != 70 {
			t.Errorf("step %d buy %+v, want the manage step with the candidates at 70 %%", s.rig.s.step, s.ss.buy)
		}
	})
	t.Run("another owner's", func(t *testing.T) {
		s := newBuyRig(t, nil)
		s.rig.s.setStep(askManage)
		e := mine
		e.OwnerID++
		s.ss.BuyManageList(e)
		if s.rig.s.step != askManage {
			t.Errorf("step %d, want the opening still waiting", s.rig.s.step)
		}
	})
	t.Run("another kind's session", func(t *testing.T) {
		s := newBuyRig(t, nil)
		s.rig.s.kind = Manufacture
		s.rig.s.setStep(askManage)
		s.ss.BuyManageList(mine)
		if s.rig.s.step != askManage {
			t.Errorf("step %d, want the opening still waiting", s.rig.s.step)
		}
	})
	for _, st := range []step{titled, listed} {
		t.Run("refused after the list", func(t *testing.T) {
			s := newBuyRig(t, nil)
			s.rig.s.setStep(st)
			s.ss.BuyManageList(mine)
			if s.rig.s.step != quit {
				t.Errorf("step %d, want the opening taken down", s.rig.s.step)
			}
		})
	}
	t.Run("idle", func(t *testing.T) {
		s := newBuyRig(t, nil)
		s.ss.BuyManageList(mine)
		if s.rig.s.step != idle {
			t.Errorf("step %d, want a list outside an opening ignored", s.rig.s.step)
		}
	})
	t.Run("the markup stays in its range", func(t *testing.T) {
		s := newBuyRig(t, nil)
		s.cfg.Persona.Workshop.BuyMarkupMin, s.cfg.Persona.Workshop.BuyMarkupMax = 60, 80
		seen := map[int]bool{}
		for range 200 {
			s.rig.s.setStep(askManage)
			s.ss.BuyManageList(mine)
			m := s.ss.buy.markup
			if m < 60 || m > 80 {
				t.Fatalf("markup %d, want 60-80", m)
			}
			seen[m] = true
		}
		if !seen[60] && !seen[80] && len(seen) < 5 {
			t.Errorf("markups drawn %v, want the range used", seen)
		}
	})
	t.Run("no random source takes the lowest", func(t *testing.T) {
		s := newBuyRig(t, nil)
		s.cfg.Persona.Workshop.BuyMarkupMin, s.cfg.Persona.Workshop.BuyMarkupMax = 60, 80
		s.rig.s.d.Rand = nil
		s.rig.s.setStep(askManage)
		s.ss.BuyManageList(mine)
		if s.ss.buy.markup != 60 {
			t.Errorf("markup %d, want the lowest", s.ss.buy.markup)
		}
	})
}

// TestBuyBudget: the adena past the chain tier's floor, never negative; the row limit the server
// named, else the lower shipped one.
func TestBuyBudget(t *testing.T) {
	s := newBuyRig(t, nil)
	if got := s.ss.buyBudget(); got != 500 {
		t.Errorf("budget %d, want 1000 less the floor 500", got)
	}
	s.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(300)}}, t0)
	if got := s.ss.buyBudget(); got != 0 {
		t.Errorf("budget %d under the floor, want 0", got)
	}
	s.ss.r.Floor = nil
	if got := s.ss.buyBudget(); got != 300 {
		t.Errorf("budget %d with no floor, want the adena", got)
	}
	if got := s.ss.buyRowLimit(); got != 4 {
		t.Errorf("row limit %d before ExStorageMaxCount, want 4", got)
	}
	s.w.Self.StorageLimits.BuyStore = 7
	if got := s.ss.buyRowLimit(); got != 7 {
		t.Errorf("row limit %d, want the server's 7", got)
	}
	if got := s.ss.buyPrice(oreT, 70); got != 210 {
		t.Errorf("buyPrice = %d, want 210", got)
	}
	if got := s.ss.buyPrice(stoneT, 70); got != 1 {
		t.Errorf("buyPrice of an unpriced template = %d, want at least 1", got)
	}
}

// buySession opens the buy store at 2 s: the manage request, the title and the list, the server
// showing the store, returning the frames written.
func (s *srig) openBuy(t *testing.T) []botclient.ActionKind {
	t.Helper()
	s.stoodAt = at(-time.Hour)
	s.pick(Buy)
	a, ok := s.decide(at(2 * time.Second))
	if !ok || a.Kind() != botclient.ActStoreManage || string(a.Payload()) != string(botwire.EncodeRequestPrivateStoreManageBuy()) {
		t.Fatalf("the opening wrote %v %v %x, want the buy manage request", a.Kind(), ok, a.Payload())
	}
	s.ss.BuyManageList(botclient.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 1000, Candidates: buyCands})
	var kinds []botclient.ActionKind
	for i, want := range []botclient.ActionKind{botclient.ActStoreTitle, botclient.ActStoreList} {
		a, ok := s.decide(at(time.Duration(3+i) * time.Second))
		if !ok || a.Kind() != want {
			t.Fatalf("frame %d: %v %v, want %v", i, a.Kind(), ok, want)
		}
		kinds = append(kinds, a.Kind())
		if i == 0 && string(a.Payload()) != string(botwire.EncodeSetPrivateStoreMsgBuy("Workshop")) {
			t.Errorf("title %x, want the workshop's", a.Payload())
		}
		if i == 1 && string(a.Payload()) != string(botwire.EncodeSetPrivateStoreListBuy([]botwire.BuyListRow{buyRow(gemT, 1, 280), buyRow(oreT, 1, 210)})) {
			t.Errorf("list %x, want the gem and the ore", a.Payload())
		}
	}
	s.w.Self.StoreType = typeBuy
	if _, ok := s.decide(at(6 * time.Second)); !ok || s.rig.s.step != open {
		t.Fatalf("step %d, want the buy store open", s.rig.s.step)
	}
	return kinds
}

// TestBuySession walks a buy store: the town spell picks it, it opens with the buy packets, shows
// its rows with the units still wanted on the board, ends when its shortfall is met and counts the
// units it took in.
func TestBuySession(t *testing.T) {
	s := newBuyRig(t, nil)
	s.ss.buy = buySession{}
	s.openBuy(t)
	if s.rig.s.kind != Buy || !s.rig.s.claimed || !s.rig.s.deadline.Equal(at(2*time.Second+10*time.Minute)) {
		t.Fatalf("open buy store kind %d claimed %v deadline %v", s.rig.s.kind, s.rig.s.claimed, s.rig.s.deadline)
	}
	view := func(now time.Time) []botclient.MarketBuyRow {
		v, _ := s.cfg.Stores.Snapshot(0, now)
		var rows []botclient.MarketBuyRow
		for _, l := range v.Listings() {
			if l.Kind() != botclient.StoreKindBuy {
				t.Errorf("listing kind %d, want the buy store's", l.Kind())
			}
			rows = append(rows, l.Buy()...)
		}
		return rows
	}
	rows := view(at(6 * time.Second))
	if len(rows) != 2 || rows[0].Item() != gemT || rows[0].Wanted() != 1 || rows[1].Item() != oreT || rows[1].Wanted() != 1 {
		t.Fatalf("board rows %+v, want the gem and the ore, one wanted each", rows)
	}
	// A seller fills the gem row, the shortfall of the ore stays: the store goes on, the board counts.
	s.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000), ore1, {ObjectID: 9502, TemplateID: gemT, Count: 2}}}, t0)
	s.decide(at(time.Minute))
	rows = view(at(time.Minute))
	if len(rows) != 2 || rows[0].Wanted() != 0 || rows[1].Wanted() != 1 {
		t.Fatalf("board rows %+v after a gem sold, want the gem filled", rows)
	}
	// The server closes the store: the session ends counting what it took in.
	s.w.Self.StoreType = 0
	s.decide(at(2 * time.Minute))
	if s.rig.s.Bought() != 1 || s.rig.s.Spent() != 280 {
		t.Errorf("bought %d spent %d, want the one gem for 280", s.rig.s.Bought(), s.rig.s.Spent())
	}
	if s.rig.s.Active() || s.rig.s.claimed || s.rig.s.kind != Sell || s.ss.buy.rows != nil || s.ss.buy.candidates != nil {
		t.Errorf("after the session: active %v claimed %v kind %d buy %+v, want it cleared", s.rig.s.Active(), s.rig.s.claimed, s.rig.s.kind, s.ss.buy)
	}
	if v := view(at(2 * time.Minute)); len(v) != 0 {
		t.Errorf("board rows %+v after the session, want none", v)
	}
}

// TestBuyInventory: an InventoryUpdate of the open buy store ends the session once no listed
// template is lacking, nor a gear row still wanted while Crystal D is short; it never ends another
// kind's or an unopened buy store.
func TestBuyInventory(t *testing.T) {
	carry := func(s *srig, ores, gems int32) {
		s.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000), {ObjectID: 9501, TemplateID: oreT, Count: ores}, {ObjectID: 9502, TemplateID: gemT, Count: gems}}}, t0)
	}
	tests := []struct {
		name       string
		setup      func(s *srig)
		ores, gems int32
		kind       Kind
		ends       bool
	}{
		{name: "nothing arrived", ores: 1, gems: 1},
		{name: "the gem row filled, the ore still lacking", ores: 1, gems: 2},
		{name: "the shortfall is met", ores: 2, gems: 3, ends: true},
		{name: "the warehouse covers the rest", ores: 2, gems: 2, ends: true, setup: func(s *srig) {
			s.private = botclient.WarehouseStatus{Known: true, Contents: []botclient.WarehouseItem{{TemplateID: gemT, Count: 1}}}
		}},
		{name: "a workshop is no buy store", ores: 2, gems: 3, kind: Manufacture},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newBuyRig(t, nil)
			s.ss.buy = buySession{}
			s.openBuy(t)
			if tt.kind == Manufacture {
				s.rig.s.kind = Manufacture
			}
			if tt.setup != nil {
				tt.setup(s)
			}
			carry(s, tt.ores, tt.gems)
			s.ss.BuyInventory()
			if got := s.rig.s.step == quit; got != tt.ends {
				t.Errorf("step %d, want the session ended %v", s.rig.s.step, tt.ends)
			}
		})
	}
	t.Run("no store shown", func(t *testing.T) {
		s := newBuyRig(t, nil)
		s.ss.buy = buySession{}
		s.openBuy(t)
		s.w.Self.StoreType = 0
		carry(s, 2, 3)
		s.ss.BuyInventory()
		if s.rig.s.step != open {
			t.Errorf("step %d, want a buy store the server shows closed left to the closing handling", s.rig.s.step)
		}
	})
	t.Run("not open", func(t *testing.T) {
		s := newBuyRig(t, nil)
		s.rig.s.setStep(listed)
		s.w.Self.StoreType = typeBuy
		carry(s, 2, 3)
		s.ss.BuyInventory()
		if s.rig.s.step != listed {
			t.Errorf("step %d, want the listed store left alone", s.rig.s.step)
		}
	})
}

// TestBuyGearBought: the carried objects of the gear rows the bot did not carry when it listed them
// are marked bought, each once; the other rows' objects never.
func TestBuyGearBought(t *testing.T) {
	helm := botclient.Item{ObjectID: 9601, TemplateID: helmT, Count: 1}
	s := newBuyRig(t, nil, adena(20000), ore1, gem1, helm)
	s.short, s.buyGear = true, map[int32]bool{helmT: true}
	s.ss.buy = buySession{}
	s.ss.buy.markup, s.ss.buy.candidates = 70, append([]botwire.BuyStoreItem{{TemplateID: helmT, Count: 1}}, buyCands...)
	s.ss.buyListRows()
	// A fighter sells a second helm and a gem.
	s.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(20000), ore1, {ObjectID: 9502, TemplateID: gemT, Count: 3}, helm, {ObjectID: 9602, TemplateID: helmT, Count: 1}}}, t0)
	s.ss.noteBought()
	if !reflect.DeepEqual(s.marked, []int32{9602}) {
		t.Errorf("marked %v, want only the new helm", s.marked)
	}
	s.ss.buy.held = nil
	s.marked = nil
	s.ss.noteBought()
	if s.marked != nil {
		t.Errorf("marked %v with no gear row listed, want none", s.marked)
	}
}

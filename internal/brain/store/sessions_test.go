package store

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestMayPickAndPick: the workshop's town spell may pick when no store opens or is open, the next
// opening is the loot sell store's kind and its Retry is over; the pick sets the kind of the next
// opening, the sell kind the sell store of the products.
func TestMayPickAndPick(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(s *Store)
		want  bool
	}{
		{"idle", func(*Store) {}, true},
		{"the next opening is not due", func(s *Store) { s.nextAt = at(time.Minute) }, false},
		{"due exactly now", func(s *Store) { s.nextAt = at(0) }, true},
		{"a store under way", func(s *Store) { s.setStep(open) }, false},
		{"a kind already picked", func(s *Store) { s.kind = Buy }, false},
		{"the products already picked", func(s *Store) { s.products = true }, false},
	} {
		r := newRig(t, 1000, adena(1000))
		c.setup(r.s)
		if got := r.s.MayPick(at(0)); got != c.want {
			t.Errorf("%s: MayPick = %v, want %v", c.name, got, c.want)
		}
	}
	r := newRig(t, 1000, adena(1000))
	for _, c := range []struct {
		k        Kind
		products bool
	}{{Buy, false}, {Manufacture, false}, {Sell, true}} {
		r.s.Pick(c.k)
		if r.s.Kind() != c.k || r.s.Products() != c.products {
			t.Errorf("Pick(%d): kind %d products %v, want products %v", c.k, r.s.Kind(), r.s.Products(), c.products)
		}
	}
}

// TestSessionStart: a picked session opens when the bot is ready as a store opening is and has
// work; otherwise the pick is dropped and the loot sell store is the next kind again; the opening
// that finds no place drops it too. The products are stamped at every start of the products
// store, and the board's copy is taken.
func TestSessionStart(t *testing.T) {
	type kindCase struct {
		name     string
		k        Kind
		products bool
		items    []botclient.Item
		manage   string
	}
	kinds := []kindCase{
		{"buy", Buy, false, []botclient.Item{adena(1000), ore1, gem1}, string(botwire.EncodeRequestPrivateStoreManageBuy())},
		{"manufacture", Manufacture, false, []botclient.Item{adena(1000)}, string(botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture))},
		{"products", Sell, true, []botclient.Item{adena(1000), sword1}, string(botwire.EncodeRequestPrivateStoreManageSell())},
	}
	gates := []struct {
		name  string
		setup func(s *srig)
		at    time.Duration
		opens bool
	}{
		{name: "ready", at: time.Second, opens: true},
		{name: "the reopen wait is not over", setup: func(s *srig) { s.rig.s.nextAt = at(time.Minute) }, at: time.Second},
		{name: "not ready: in combat", setup: func(s *srig) { s.w.Self.InCombat = true }, at: time.Second},
		{name: "a trade request of its own waits for its answer", setup: func(s *srig) { s.own = true }, at: time.Second},
		{name: "no place in the town", setup: func(s *srig) { s.cfg.Stores = botclient.NewStoreRegistry([]Point{{X: 100000}}, nil, 5, 150) }, at: time.Second},
	}
	for _, kc := range kinds {
		for _, g := range gates {
			t.Run(kc.name+": "+g.name, func(t *testing.T) {
				s := newSessionRig(t, nil, kc.items...)
				s.stoodAt = at(-time.Hour)
				if g.setup != nil {
					g.setup(s)
				}
				s.rig.s.Pick(kc.k)
				if kc.products {
					s.rig.s.SetProducts(true)
				}
				a, ok := s.decide(at(g.at))
				if g.opens {
					if !ok || a.Kind() != botclient.ActStoreManage || string(a.Payload()) != kc.manage {
						t.Fatalf("the opening wrote %v %v %x, want the kind's manage request", a.Kind(), ok, a.Payload())
					}
					if !s.rig.s.claimed {
						t.Error("the opening holds no place")
					}
				} else {
					if ok || a.Kind() != 0 {
						t.Fatalf("the start wrote %v %v, want no decision", a.Kind(), ok)
					}
					if s.rig.s.Kind() != Sell || s.rig.s.Products() || s.rig.s.claimed {
						t.Errorf("after the dropped pick: kind %d products %v claimed %v, want the loot sell store's kind with no place", s.rig.s.Kind(), s.rig.s.Products(), s.rig.s.claimed)
					}
				}
				if kc.products && len(s.stamped) != 1 {
					t.Errorf("the products were stamped %d times, want once a start", len(s.stamped))
				}
				if !kc.products && len(s.stamped) != 0 {
					t.Errorf("the products were stamped at a %s start", kc.name)
				}
			})
		}
		t.Run(kc.name+": no work", func(t *testing.T) {
			s := newSessionRig(t, nil, adena(1000))
			s.w.Recipes = botclient.RecipeBook{}
			s.stoodAt = at(-time.Hour)
			s.rig.s.Pick(kc.k)
			if kc.products {
				s.rig.s.SetProducts(true)
			}
			if a, ok := s.decide(at(time.Second)); ok || a.Kind() != 0 || s.rig.s.Kind() != Sell || s.rig.s.Products() {
				t.Errorf("with no work: %v %v kind %d, want the pick dropped", a.Kind(), ok, s.rig.s.Kind())
			}
		})
	}
	t.Run("the loot sell store's kind is no session", func(t *testing.T) {
		s := newSessionRig(t, nil, adena(1000))
		if a, ok := s.ss.Start(at(time.Second)); ok || a.Kind() != 0 {
			t.Errorf("Start of the loot sell store = %v %v, want no decision", a.Kind(), ok)
		}
	})
	t.Run("a session picked for the products takes the board at the start", func(t *testing.T) {
		s := newSessionRig(t, nil, adena(1000), sword1)
		s.stoodAt = at(-time.Hour)
		s.rig.s.Pick(Sell)
		s.decide(at(time.Second))
		if s.ss.board != s.board {
			t.Error("the products' start took no copy of the board")
		}
	})
}

// TestSessionPackets: each kind sends its own manage request, quit and store types, and the
// products store the workshop's title and list over the sell store's manage and quit.
func TestSessionPackets(t *testing.T) {
	s := newSessionRig(t, nil, adena(1000), sword1)
	buy := s.ss.Packets(Buy, false)
	if string(buy.Manage()) != string(botwire.EncodeRequestPrivateStoreManageBuy()) || string(buy.Quit()) != string(botwire.EncodeRequestPrivateStoreQuitBuy()) || len(buy.Open) != 1 || buy.Open[0] != typeBuy {
		t.Errorf("buy packets %+v", buy)
	}
	mf := s.ss.Packets(Manufacture, false)
	if string(mf.Quit()) != string(botwire.EncodeRequestRecipeShopManageQuit()) || len(mf.Open) != 1 || mf.Open[0] != typeManufacture {
		t.Errorf("manufacture packets %+v", mf)
	}
	pr := s.ss.Packets(Sell, true)
	if pr.Manage != nil || pr.Quit != nil || pr.Open != nil || pr.Title == nil || pr.List == nil {
		t.Errorf("products packets %+v, want the title and list alone", pr)
	}
	if got := s.ss.Packets(Sell, false); got.Manage != nil || got.Title != nil || got.List != nil {
		t.Errorf("the loot sell store's packets %+v, want none of the hook's", got)
	}
	// A title the server would drop, or none, sends none.
	s.cfg.Persona.Workshop.Title = ""
	if buy.Title() != nil || mf.Title() != nil || pr.Title() != nil {
		t.Error("a title is sent with none set")
	}
	s.cfg.Persona.Workshop.Title = "a title of thirty characters or more, too long"
	if buy.Title() != nil || mf.Title() != nil || pr.Title() != nil {
		t.Error("a title the server drops is sent")
	}
}

// TestSessionPublish: every workshop's listing names its Create Item level (a scroll sale reads it),
// the loot sell store's too; the buy store its rows and kind, the workshop its recipes.
func TestSessionPublish(t *testing.T) {
	s := newSessionRig(t, nil, adena(1000))
	var l Listing
	s.ss.Publish(&l)
	if l.CreateItem() != 1 || l.Kind() != botclient.StoreKindSell {
		t.Errorf("loot listing createItem %d kind %d, want the level 1 on a sell listing", l.CreateItem(), l.Kind())
	}
	s.cfg.Persona.Features &^= 1 << botclient.FeatureWorkshop
	l = Listing{}
	s.ss.Publish(&l)
	if l.CreateItem() != 0 {
		t.Errorf("createItem %d of a bot that plays no workshop, want none", l.CreateItem())
	}
	s = newBuyRig(t, nil)
	s.ss.buyListRows()
	l = Listing{}
	s.ss.Publish(&l)
	if l.Kind() != botclient.StoreKindBuy || len(l.Buy()) != 2 || l.Buy()[0].Item() != gemT || l.Buy()[0].Price() != 280 || l.Buy()[0].Wanted() != 1 {
		t.Errorf("buy listing kind %d rows %+v", l.Kind(), l.Buy())
	}
}

// TestSessionHooksAreTheSessions: the hooks the entry sets are these methods; a store with none of
// them set answers each as its feature off.
func TestListedKey(t *testing.T) {
	r := newRig(t, 1000, adena(1000))
	r.s.valuables = []listedRow{{row: Row{Object: 200, Count: 1, Price: 150}, item: 9999, enchant: 2, atList: 1}}
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000), {ObjectID: 200, TemplateID: 9999, Count: 1, Enchant: 2}}}, t0)
	if _, ok := r.s.ListedKey(9999, 2); ok {
		t.Error("an entry is listed by a store not open")
	}
	r.s.setStep(open)
	if p, ok := r.s.ListedKey(9999, 2); !ok || p != 150 {
		t.Errorf("ListedKey = %d %v, want the row's 150", p, ok)
	}
	if _, ok := r.s.ListedKey(9999, 1); ok {
		t.Error("an entry of another enchant is listed")
	}
	if _, ok := r.s.ListedKey(9998, 2); ok {
		t.Error("an entry of another template is listed")
	}
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(1000)}}, t0)
	if _, ok := r.s.ListedKey(9999, 2); ok {
		t.Error("an entry whose units are all sold is listed")
	}
}

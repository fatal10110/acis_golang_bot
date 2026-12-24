package store

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestValuableSeam lists the released valuables first, counts their sales apart from the loot's and tells the
// valuables budget what they sold: the hooks are the valuables' typed seam.
func TestValuableSeam(t *testing.T) {
	gem := botclient.Item{ObjectID: 200, TemplateID: 9999, Count: 2, SubCategory: 5}
	gemCand := botclient.StoreItem{ObjectID: 200, TemplateID: 9999, Count: 2, Price: 1, ReferencePrice: 1}
	r := newRig(t, 1000, adena(1000), skinLoot, gem)
	var told struct{ adena, rows int }
	var room int64
	h := r.s.Hooks()
	h.Valuable = func(it botclient.Item) bool { return it.TemplateID == 9999 }
	h.Released = h.Valuable
	h.ValuablesLeft = func() int64 { return 500 }
	h.ValuableRows = func(cands []botclient.StoreItem, rm *int64) []Row {
		room = *rm
		*rm -= 300
		return []Row{{Object: 200, Count: 2, Price: 150}}
	}
	h.ValuablesSold = func(a int64, rows int) { told.adena, told.rows = int(a), rows }
	// Only valuables: the loot budget is spent, the store opens for the released one.
	r.cfg.Persona.Store.Budget = 0
	r.stoodAt = at(-time.Hour)
	if a, ok := r.decide(at(time.Second)); !ok || a.Kind() != botclient.ActStoreManage {
		t.Fatalf("with a released valuable: %v %v, want the opening", a.Kind(), ok)
	}
	r.manage(skinCand, gemCand)
	r.decide(at(time.Second))
	a, _ := r.decide(at(time.Second))
	want := botwire.EncodeSetPrivateStoreListSell(false, []Row{{Object: 200, Count: 2, Price: 150}})
	if a.Kind() != botclient.ActStoreList || !reflect.DeepEqual(a.Payload(), want) {
		t.Fatalf("the list %v %x, want the valuable's row alone %x", a.Kind(), a.Payload(), want)
	}
	if room <= 0 || room > 1<<31 {
		t.Errorf("room %d, want what the adena carried leaves", room)
	}
	r.w.Self.StoreType = storeShown
	r.decide(at(2 * time.Second))
	if price, ok := r.s.ListedPrice(200); !ok || price != 150 {
		t.Errorf("ListedPrice = %d %v, want the row's 150", price, ok)
	}
	if _, ok := r.s.ListedPrice(skinObj); ok {
		t.Error("ListedPrice of a loot row")
	}
	// One unit sold, its row priced 150 but the adena gained 100 (a part went elsewhere): what the valuable rows
	// count is capped by the adena gained, one valuable row is told, and none goes to the loot's sales.
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemModified, Item: adena(1100)}, {State: botclient.ItemModified, Item: botclient.Item{ObjectID: 200, TemplateID: 9999, Count: 1, SubCategory: 5}},
	}}, at(time.Minute))
	r.s.CloseStore(at(time.Minute))
	if told.adena != 100 || told.rows != 1 || r.s.Sold() != 0 {
		t.Errorf("told %+v, loot sold %d, want 100 adena in one row and none for the loot", told, r.s.Sold())
	}
}

// TestHeldKeepsTheStoreClosed holds the opening while a valuables round or the bot's own trade request holds it.
func TestHeldKeepsTheStoreClosed(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.stoodAt = at(-time.Hour)
	r.held = true
	if a, ok := r.decide(at(time.Second)); ok || a.Kind() != 0 {
		t.Fatalf("held: %v %v, want no opening", a.Kind(), ok)
	}
	r.held = false
	r.s.Hooks().Held = nil
	if a, ok := r.decide(at(time.Second)); !ok || a.Kind() != botclient.ActStoreManage {
		t.Fatalf("with no hook: %v %v, want the opening", a.Kind(), ok)
	}
}

// TestOtherKindsSeam hands the opening of a workshop, buy store or products store to the hooks, and sends what they
// name.
func TestOtherKindsSeam(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.stoodAt = at(-time.Hour)
	var started, ended, counted, listedAt int
	var idleNow bool
	var published *Listing
	h := r.s.Hooks()
	h.Start = func(now time.Time) (Action, bool) {
		started++
		return r.s.Open(now, Buy)
	}
	h.Packets = func(k Kind, products bool) Packets {
		return Packets{
			Manage: func() []byte { return []byte{0xb0} }, Quit: func() []byte { return []byte{0xb1} }, Open: []uint8{3},
			Title: func() []byte { return []byte{0xb2} }, List: func() []byte { return []byte{0xb3} },
		}
	}
	h.Deadline = func(time.Time) time.Time { return at(time.Hour) }
	h.Listed = func(time.Time) { listedAt++ }
	h.Counted = func(k Kind) { counted++ }
	h.Ended = func() { ended++ }
	h.Idle = func(time.Time) bool { return idleNow }
	h.Publish = func(l *Listing) { published = l }

	// Not the loot sell store: the opening is the hook's, which opens a buy store.
	r.s.kind = Buy
	if a, ok := r.decide(at(time.Second)); !ok || a.Kind() != botclient.ActStoreManage || string(a.Payload()) != "\xb0" || started != 1 {
		t.Fatalf("buy opening %v %v %x started %d, want the buy kind's manage request", a.Kind(), ok, a.Payload(), started)
	}
	if !r.s.deadline.Equal(at(time.Hour)) {
		t.Errorf("deadline %v, want the hook's", r.s.deadline)
	}
	r.manage(skinCand)
	// A buy store ignores the sell store's manage list: its own handler takes its own.
	if r.s.step != askManage {
		t.Fatalf("step %d, want the sell list ignored", r.s.step)
	}
	r.s.setStep(manage)
	for i, want := range []string{"\xb2", "\xb3"} {
		if a, ok := r.decide(at(2 * time.Second)); !ok || string(a.Payload()) != want {
			t.Fatalf("frame %d: %x %v, want %x", i, a.Payload(), ok, want)
		}
	}
	if listedAt != 1 {
		t.Errorf("the list went out %d times to the hook, want once", listedAt)
	}
	r.w.Self.StoreType = 3
	r.decide(at(3 * time.Second))
	if r.s.step != open || published == nil {
		t.Fatalf("step %d, published %v, want an open store on the board", r.s.step, published != nil)
	}
	// The workshop's idling ends the session: quit with the kind's packet, counted by the hook.
	idleNow = true
	if a, ok := r.decide(at(4 * time.Second)); !ok || a.Kind() != botclient.ActStoreQuit || string(a.Payload()) != "\xb1" {
		t.Fatalf("idle: %v %v %x, want the kind's quit", a.Kind(), ok, a.Payload())
	}
	// The server shows the store closed and the bot stands: the session ends.
	r.w.Self.StoreType = 0
	r.decide(at(5 * time.Second))
	if counted != 1 || ended != 1 || r.s.kind != Sell || r.s.Products() {
		t.Errorf("counted %d ended %d kind %d, want one each and the sell kind back", counted, ended, r.s.kind)
	}
	// A kind with no start hook opens nothing.
	r.s.Hooks().Start = nil
	r.s.kind = Manufacture
	if a, ok := r.decide(at(time.Hour)); ok || a.Kind() != 0 {
		t.Errorf("a manufacture session with no start hook: %v %v, want no decision", a.Kind(), ok)
	}
}

// TestProductsTitleAndList sends the products store's own title and list while its manage, quit and store types are
// the sell store's.
func TestProductsTitleAndList(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.s.SetProducts(true)
	r.s.Hooks().Packets = func(k Kind, products bool) Packets {
		if k != Sell || !products {
			t.Errorf("packets of %d products %v", k, products)
		}
		return Packets{Title: func() []byte { return []byte{1} }, List: func() []byte { return []byte{2} }}
	}
	p := r.s.packets()
	if p.Title() == nil || p.List() == nil || p.Manage == nil || p.Quit == nil || len(p.Open) != 2 {
		t.Errorf("packets %+v, want the products' title and list and the sell store's manage, quit and types", p)
	}
	if !r.s.Products() {
		t.Error("the session is not the products'")
	}
}

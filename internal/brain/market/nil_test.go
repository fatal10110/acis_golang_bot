package market

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// TestNilReceivers calls each exported method of Market on a nil receiver, with the zero
// value of every argument: none panics. The answers a caller reads are the off answers of
// docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var m *Market
	v := reflect.ValueOf(m)
	for i := range v.NumMethod() {
		fn, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, fn.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(fn.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Market panicked: %v", name, p)
				}
			}()
			fn.Call(args)
		}()
	}
	if m.Active() || m.Visiting() != 0 || m.Errand(nil) != nil || m.Hooks() != nil || m.Wants() != nil || m.Keeps(chainX) {
		t.Error("a nil Market is on")
	}
	if m.ScrollTracked(chainX) {
		t.Error("a nil Market tracks a scroll")
	}
	if a, ok := m.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Market = %v %v, want no match", a.Kind(), ok)
	}
	if recipe, product := m.ChainRecipe(); recipe != 0 || product != 0 || m.ChainKeeps(chainX) || m.ChainLacks(true) != nil || m.StoredOf(map[int32]bool{chainX: true}) != nil {
		t.Error("a nil Market has a chain")
	}
	if m.Price(lesser) != 0 || m.Prices() != nil || m.WorkshopOre() != nil || m.WorkshopWants() != nil || m.KnownWorkshops(t0) != nil {
		t.Error("a nil Market has prices or workshops")
	}
	if p, items := m.Listings(); p != nil || items != nil {
		t.Error("a nil Market has listings")
	}
	if b := m.Board(t0); b == nil || len(b.Listings()) != 0 {
		t.Errorf("Board of a nil Market = %v, want an empty board", b)
	}
}

// TestOff holds that a Market built with no world, no persona and no hooks is off in every
// handler: it decides nothing and sends nothing, so a feature that is not wired costs the
// kernel nothing.
func TestOff(t *testing.T) {
	off := New(Deps{})
	if a, ok := off.Rule(t0); ok || a.Kind() != 0 || off.Active() || off.Wants() != nil || off.Keeps(chainX) {
		t.Error("a Market with no world is on")
	}
	off.Sent(Action{}, t0)
	off.OrderSent(Action{}, t0)
	off.Event(botclient.PrivateStoreListSell{})
	off.Order(botclient.RecipeShopSellList{}, t0)
	off.Listing(botclient.PrivateStoreListSell{}, t0)
	off.ListingsTick(t0)
	off.ChainTick(t0)
	off.QueueChain(t0)
	off.Unlinked(t0)
	off.Arrived()
	off.End(t0, time.Minute)
	if off.Errand(func() time.Time { return t0 }) == nil {
		t.Error("an off Market has no errand")
	}
}

// TestErrand holds the errand's contract: the market's name, active while a visit runs,
// a town errand (#1491 fixed #1465) whose visit shows the awaited answer in flight; Drop ends
// a visit under way with the owner left alone no longer than a cooldown of 0, and is a no-op
// otherwise.
func TestErrand(t *testing.T) {
	r := newChainRig(t)
	e := r.m.Errand(func() time.Time { return at(5 * time.Second) })
	if e.Name() != "market" || e.Name() != ErrandName || e.Active() || !e.Town() || e.Visits() != nil {
		t.Fatalf("errand %q active %v town %v visits %v, want the idle market errand, a town one", e.Name(), e.Active(), e.Town(), e.Visits())
	}
	e.Drop()
	atWorkshop(t, r, 300)
	if !e.Active() || !r.m.Active() || r.m.Visiting() != crafter || len(e.Visits()) != 1 {
		t.Fatalf("active %v visiting %d visits %d, want the visit under way", e.Active(), r.m.Visiting(), len(e.Visits()))
	}
	e.Drop()
	if e.Active() || r.m.cooled.Held(crafter, at(5*time.Second)) {
		t.Fatal("Drop did not end the visit with a cooldown of 0")
	}
	var _ errand.Errand = e
}

// TestErrandInFlight shows the answer a visit awaits as a step in flight (Visit.InFlight, the
// party's townStep): the window after the second click, an order's 0xda, a sell store's list
// and a purchase's inventory update; none once answered or once the visit is over.
func TestErrandInFlight(t *testing.T) {
	inFlight := func(r *rig, now time.Time) bool {
		vs := r.m.Errand(nil).Visits()
		return len(vs) == 1 && vs[0].InFlight(now)
	}
	t.Run("a workshop", func(t *testing.T) {
		r := newChainRig(t)
		r.w.Apply(botclient.CharInfo{ObjectID: crafter, Name: "crafter", Pos: Point{X: 60}, StoreType: botclient.StoreTypeManufacture}, t0)
		r.rule(at(time.Second))
		if inFlight(r, at(time.Second)) {
			t.Fatal("a selection awaits no answer, yet the visit is in flight")
		}
		r.target(crafter, at(2*time.Second))
		r.rule(at(2 * time.Second))
		if !inFlight(r, at(2*time.Second)) || inFlight(r, at(2*time.Second+ReplyWait)) {
			t.Fatal("the window awaited after the click is not in flight for ReplyWait")
		}
		r.reply(at(3*time.Second), workshopWindow(300))
		if inFlight(r, at(3*time.Second)) {
			t.Fatal("the window came, yet the visit is in flight")
		}
		wantOrder(t, r, 3*time.Second, chainLow)
		if !inFlight(r, at(3500*time.Millisecond)) {
			t.Fatal("the order's answer is not in flight")
		}
		r.reply(at(3600*time.Millisecond), crafted(chainLow, madeA, carriedX)...)
		if inFlight(r, at(3700*time.Millisecond)) {
			t.Fatal("the order was answered, yet the visit is in flight")
		}
	})
	t.Run("a sell store", func(t *testing.T) {
		r := newRig(t, nil, adena(10000), potions(50))
		r.store(seller, 60, botclient.StoreTypeSell)
		r.rule(at(time.Second))
		r.target(seller, at(2*time.Second))
		r.rule(at(2 * time.Second))
		if !inFlight(r, at(2*time.Second)) {
			t.Fatal("the list awaited after the click is not in flight")
		}
		list := listOf(seller, 10000, greaterRow(1, 10, 400, 300))
		r.w.Apply(list, at(3*time.Second))
		r.m.Event(list)
		if inFlight(r, at(3*time.Second)) {
			t.Fatal("the list came, yet the visit is in flight")
		}
		if a, ok := r.rule(at(3 * time.Second)); !ok || a.Kind() != botclient.ActStoreBuy || !inFlight(r, at(4*time.Second)) {
			t.Fatalf("the purchase: %v %v in flight %v, want its answer awaited", a.Kind(), ok, inFlight(r, at(4*time.Second)))
		}
		r.m.Event(botclient.InventoryUpdate{})
		if inFlight(r, at(4*time.Second)) {
			t.Fatal("the purchase came, yet the visit is in flight")
		}
	})
	t.Run("over", func(t *testing.T) {
		r := newChainRig(t)
		atWorkshop(t, r, 300)
		r.m.End(at(5*time.Second), 0)
		if vs := r.m.Errand(nil).Visits(); vs != nil {
			t.Fatalf("Visits = %v after the visit ended, want none", vs)
		}
	})
}

// TestWorkshopExportsNoBoard: with no market board the workshop's reads answer as nothing tracked,
// and a find is noted nowhere.
func TestWorkshopExportsNoBoard(t *testing.T) {
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: 0x10000001}, t0)
	p := botclient.DefaultPersona()
	m := New(Deps{World: w, Persona: &p, Cfg: &botclient.BrainConfig{}})
	if m.ScrollTracked(chainX) {
		t.Error("a scroll is tracked with no board")
	}
	m.NoteFound(chainX, t0)
}

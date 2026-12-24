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
// never a town errand (the present brain's dead branch, #1465) and no NPC visits; Drop ends
// a visit under way with the owner left alone no longer than a cooldown of 0, and is a no-op
// otherwise.
func TestErrand(t *testing.T) {
	r := newChainRig(t)
	e := r.m.Errand(func() time.Time { return at(5 * time.Second) })
	if e.Name() != "market" || e.Name() != ErrandName || e.Active() || e.Town() || e.Visits() != nil {
		t.Fatalf("errand %q active %v town %v visits %v, want the idle market errand", e.Name(), e.Active(), e.Town(), e.Visits())
	}
	e.Drop()
	atWorkshop(t, r, 300)
	if !e.Active() || !r.m.Active() || r.m.Visiting() != crafter || e.Town() {
		t.Fatalf("active %v visiting %d, want the visit under way and still not a town errand", e.Active(), r.m.Visiting())
	}
	e.Drop()
	if e.Active() || r.m.cooled.Held(crafter, at(5*time.Second)) {
		t.Fatal("Drop did not end the visit with a cooldown of 0")
	}
	var _ errand.Errand = e
}

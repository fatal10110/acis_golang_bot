package store

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Store on a nil receiver, with the zero value of every argument:
// none panics. The answers a caller reads are the off answers of docs/new-brain.md section 1 ("A feature that is
// off").
func TestNilReceivers(t *testing.T) {
	var s *Store
	v := reflect.ValueOf(s)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Store panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if s.Hooks() != nil || s.Fact() != nil || s.Errand() != nil {
		t.Error("a nil Store holds hooks, a fact or an errand")
	}
	if s.Active() || s.Stands() || s.Products() || s.Counting() || s.HandedOff(skinID) || s.Loot(skinLoot) || s.Kind() != Sell {
		t.Error("a nil Store is on")
	}
	if a, ok := s.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Store = %v %v, want no decision", a.Kind(), ok)
	}
	if a, ok := s.Open(t0, Sell); ok || a.Kind() != 0 {
		t.Errorf("Open of a nil Store = %v %v, want no decision", a.Kind(), ok)
	}
	if p, ok := s.Price(skinID); ok || p != 0 || s.LootPrice(skinID, 10) != 0 || s.Sold() != 0 || s.ProductsSold() != 0 || s.Gain() != 0 {
		t.Error("a nil Store prices or has sold")
	}
	if p, ok := s.ListedPrice(skinObj); ok || p != 0 {
		t.Error("a nil Store lists a valuable")
	}
	// A Store built with no world is off too, and so are its handlers.
	var off Store
	if a, ok := off.Rule(t0); ok || a.Kind() != 0 || off.Active() {
		t.Error("a Store with no world is on")
	}
	off.Sent(botclient.Action{}, t0)
	off.ManageList(botclient.PrivateStoreManageListSell{})
	off.Threat(1)
	off.Died(botclient.Die{}, t0)
	off.Stop()
	off.EndSession()
}

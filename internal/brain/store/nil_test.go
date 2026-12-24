package store

import (
	"reflect"
	"testing"
	"time"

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
	if s.Active() || s.Stands() || s.Products() || s.Counting() || s.Loot(skinLoot) || s.Kind() != Sell {
		t.Error("a nil Store is on")
	}
	if a, ok := s.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Store = %v %v, want no decision", a.Kind(), ok)
	}
	if a, ok := s.Open(t0, Sell); ok || a.Kind() != 0 {
		t.Errorf("Open of a nil Store = %v %v, want no decision", a.Kind(), ok)
	}
	if p, ok := s.Price(skinID); ok || p != 0 || s.LootPrice(skinID, 10) != 0 || s.Markup(10) != 0 || s.Sold() != 0 || s.ProductsSold() != 0 || s.Gain() != 0 {
		t.Error("a nil Store prices or has sold")
	}
	if p, ok := s.ListedPrice(skinObj); ok || p != 0 {
		t.Error("a nil Store lists a valuable")
	}
	if s.MayPick(t0) || s.Bought() != 0 || s.Spent() != 0 || s.Fees() != 0 || s.Orders() != 0 {
		t.Error("a nil Store may pick a session or has totals")
	}
	s.Pick(Buy)
	if p, ok := s.ListedKey(1, 0); ok || p != 0 {
		t.Error("a nil Store lists a valuable by its key")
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

// TestNilSessions calls each exported method of Sessions on a nil receiver and on the sessions of a
// store that is off, with the zero value of every argument: none panics, and each answers as the
// feature off.
func TestNilSessions(t *testing.T) {
	var nilSessions *Sessions
	for name, ss := range map[string]*Sessions{"nil": nilSessions, "store off": NewSessions(&Store{}, SessionReads{}), "nil store": NewSessions(nil, SessionReads{})} {
		v := reflect.ValueOf(ss)
		for i := range v.NumMethod() {
			m, mname := v.Method(i), v.Type().Method(i).Name
			args := make([]reflect.Value, m.Type().NumIn())
			for j := range args {
				args[j] = reflect.Zero(m.Type().In(j))
			}
			func() {
				defer func() {
					if p := recover(); p != nil {
						t.Errorf("%s of the %s sessions panicked: %v", mname, name, p)
					}
				}()
				m.Call(args)
			}()
		}
		ss.Counted(Buy)
		ss.Counted(Manufacture)
		if a, ok := ss.Start(t0); ok || a.Kind() != 0 {
			t.Errorf("%s: Start = %v %v, want no decision", name, a.Kind(), ok)
		}
		if p := ss.Packets(Buy, false); p.Manage != nil || p.Title != nil || p.List != nil || p.Quit != nil || p.Open != nil {
			t.Errorf("%s: Packets of a buy store = %+v, want the sell store's own (none)", name, p)
		}
		if ss.Idle(t0) || ss.BuyWork() || ss.ProductWork() || ss.ManufactureWork() || ss.BuyListable(1) || ss.BuyNeeds() != nil || ss.FreeCrystals(1) != 0 {
			t.Errorf("%s: a session answers as on", name)
		}
		if d := t0.Add(time.Hour); !ss.Deadline(d).Equal(d) {
			t.Errorf("%s: Deadline moved the deadline", name)
		}
		var l Listing
		ss.Publish(&l)
		if l.CreateItem() != 0 || l.Kind() != botclient.StoreKindSell || l.Buy() != nil || l.Craft() != nil {
			t.Errorf("%s: Publish wrote a listing %+v", name, l)
		}
		if rows := ss.ValuableRows(nil, new(int64)); rows != nil {
			t.Errorf("%s: ValuableRows = %v, want none", name, rows)
		}
	}
}

package valuables

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// CreatureSay is botclient's, named here for the nil test.
type CreatureSay = botclient.CreatureSay

// t0 is the fixed start of every test's clock; no test waits on the wall clock.
var t0 = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

// TestNilReceivers calls every exported method of a nil Valuables with zero arguments: none
// panics, and each answers as a feature that is off.
func TestNilReceivers(t *testing.T) {
	var v *Valuables
	rv := reflect.ValueOf(v)
	for i := range rv.NumMethod() {
		m, name := rv.Method(i), rv.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil Valuables panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	if v.Hooks() != nil || v.Valuable(Item{}) || v.ValuableUnworn(Item{}) || v.Fees() != 0 || v.Left() != 0 || v.Ledger() != nil || v.Held() != nil {
		t.Error("a nil Valuables is on")
	}
	if a, ok := v.Rule(t0); ok || a.Kind() != 0 {
		t.Errorf("Rule of a nil Valuables = %v %v, want no match", a.Kind(), ok)
	}
	if a, ok := v.Whisper(t0, time.Time{}); ok || a.Kind() != 0 || v.WhisperSent(t0) || v.Heard(CreatureSay{}, t0) || v.Errand() != nil || v.AgreedDeal(1) || v.Settling() {
		t.Error("a nil Valuables whispers, trades or holds an errand")
	}
	if _, ok := v.Due(); ok || v.StoreHeld(t0) || v.OwnTradeRequest(t0) || v.TradeReady(t0) || v.Called() || v.Goods(1, nil) != nil || v.Unit(1, TradeOffer{}) != 0 {
		t.Error("a nil Valuables holds the store, waits on a request or offers goods")
	}
	var off Valuables
	off.Wire()
	off.Sync(t0)
	if off.Valuable(Item{}) || off.Ledger() != nil {
		t.Error("a Valuables with no world is on")
	}
}

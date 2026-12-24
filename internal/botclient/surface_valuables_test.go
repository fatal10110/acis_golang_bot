package botclient

import (
	"reflect"
	"testing"
	"time"
)

// TestValuablesSurface holds the names the new brain's valuables package reads to the kept
// code they stand for: the key, the entry, the round, the talk and the offer.
func TestValuablesSurface(t *testing.T) {
	tests := []struct {
		typ     reflect.Type
		methods []string
	}{
		{reflect.TypeFor[*Valuables](), []string{"CapDue", "CapEntries", "Carried", "Entries", "Entry", "HeldUnits", "LastStart", "Ledger", "MarkDeposited", "NewFind", "NoPrivate", "OpenRound", "EndRound", "Released", "ReleasedStored", "Round", "SetCapDue", "SetStored", "Sync", "Talk"}},
		{reflect.TypeFor[*ValuableEntry](), []string{"Ask", "Carried", "Released", "Rounds", "SetAsk", "SetRounds", "Stored"}},
		{reflect.TypeFor[*ValuableRound](), []string{"AdAt", "Ads", "Anchor", "Asked", "Back", "Extended", "First", "Invite", "Named", "Open", "SetAdAt", "SetAds", "SetAsked", "SetBack", "SetExtended", "SetFirst", "SetInvite", "SetNamed", "Start"}},
		{reflect.TypeFor[*WhisperTalk](), []string{"Allows", "Deals", "Ended", "Replies", "SetDeals", "SetReplies", "SetTo", "To"}},
		{reflect.TypeFor[ValuableKey](), []string{"Enchant", "Template"}},
		{reflect.TypeFor[ValuableInvite](), []string{"Partner", "Sent", "To", "WithSent"}},
		{reflect.TypeFor[WhisperDeal](), []string{"Key", "Partner"}},
		{reflect.TypeFor[WhisperPrice](), []string{"Agreed", "Counters", "Current"}},
		{reflect.TypeFor[TradeOffer](), []string{"Key", "Row"}},
	}
	for _, tt := range tests {
		for _, name := range tt.methods {
			if _, ok := tt.typ.MethodByName(name); !ok {
				t.Errorf("%s has no method %s", tt.typ, name)
			}
		}
	}
}

// TestValuablesSurfaceWrappers holds the constructors and the wrappers to what they wrap.
func TestValuablesSurfaceWrappers(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	k := NewValuableKey(7, 3)
	if k.Template() != 7 || k.Enchant() != 3 || k != (valuableKey{template: 7, enchant: 3}) {
		t.Errorf("NewValuableKey(7, 3) = %+v", k)
	}
	v := NewValuables()
	v.Sync(map[ValuableKey]CarriedUnits{k: NewCarriedUnits(2, []int32{5, 6})}, func(ValuableKey) int64 { return 900 }, now)
	e := v.Entry(k)
	if e == nil || e.Carried() != 2 || e.Ask() != 900 || !v.Carried() || v.HeldUnits() != 2 {
		t.Fatalf("entry %+v after a sync of two carried units at ask 900", e)
	}
	e.SetAsk(800)
	e.SetRounds(2)
	if rows := v.Ledger(); len(rows) != 1 || rows[0] != (LedgerEntry{Template: 7, Enchant: 3, Rounds: 2, Ask: 800}) {
		t.Errorf("ledger %+v, want the entry at ask 800, two rounds", rows)
	}
	if v.NoPrivate() == nil {
		t.Error("NoPrivate is nil")
	}
	v.OpenRound(Point{X: 1}, now)
	if r := v.Round(); !r.Open() || r.Anchor() != (Point{X: 1}) || v.LastStart() != now {
		t.Errorf("round %+v after OpenRound", r)
	}
	v.EndRound(now.Add(time.Minute))
	if v.Round().Open() || v.Talk().Ended() != now.Add(time.Minute) {
		t.Errorf("round %+v, talk ended %v after EndRound", v.Round(), v.Talk().Ended())
	}
	iv := NewValuableInvite(9, Point{X: 4}).WithSent(now)
	if iv.Partner() != 9 || iv.To() != (Point{X: 4}) || iv.Sent() != now {
		t.Errorf("invite %+v", iv)
	}
	if o := NewValuableOffer(TradeItem{ObjectID: 3}, k); o.Key() != k || o.Row().ObjectID != 3 {
		t.Errorf("offer %+v", o)
	}
	if got := PriceText(173000); got != "173k" {
		t.Errorf("PriceText(173000) = %q, want 173k", got)
	}
	if got := CeilDiv(7, 2); got != 4 {
		t.Errorf("CeilDiv(7, 2) = %d, want 4", got)
	}
}

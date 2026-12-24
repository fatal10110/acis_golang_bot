package trade

import (
	"bytes"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// valuablesRig is a trade open with the buyer over the potions and the stack, which the valuables'
// hooks offer as two rows at a unit price each (potions 40 a unit, the stack 7 a unit: 190 in all).
func valuablesRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, potions(), stack())
	h := r.tr.Hooks()
	h.ValuableGoods = func(partner int32, rows []TradeItem) []TradeOffer {
		if partner != buyer || len(rows) != 2 {
			t.Errorf("goods asked of partner %d over %d rows, want the buyer's two", partner, len(rows))
		}
		return []TradeOffer{botclient.NewTradeOffer(rowOf(potions())), botclient.NewTradeOffer(rowOf(stack()))}
	}
	h.ValuableUnit = func(partner int32, o TradeOffer) int64 {
		if partner != buyer {
			t.Errorf("unit asked of partner %d, want the buyer", partner)
		}
		if o.Row().ObjectID == potionObj {
			return 40
		}
		return 7
	}
	r.open(t0, rowOf(potions()), rowOf(stack()))
	return r
}

// TestValuablesSale runs a valuables round's trade: one add a turn, each after its echo; no confirm
// while the partner's adena is one short of the sum of the rows' prices; the confirm at the sum,
// which fixes the sale at it.
func TestValuablesSale(t *testing.T) {
	r := valuablesRig(t)
	for i, obj := range []TradeItem{rowOf(potions()), rowOf(stack())} {
		a, _ := r.send(t0)
		if a.Kind() != botclient.ActTradeAdd {
			t.Fatalf("turn %d: %v, want an add", i, a.Kind())
		}
		if want := botwire.EncodeAddTradeItem(obj.ObjectID, obj.Count); !bytes.Equal(a.Payload(), want) {
			t.Fatalf("add %d is %x, want row %d whole (%x)", i, a.Payload(), obj.ObjectID, want)
		}
		if a, ok := r.tr.Rule(t0); !ok || a.Kind() != 0 {
			t.Fatalf("add %d: the echo is awaited, got %v", i, a.Kind())
		}
		r.world.Apply(botclient.TradeOwnAdd{Item: obj}, t0)
	}
	if !r.world.Trade.Valuable() {
		t.Fatal("the trade is not a valuables trade")
	}
	r.world.Apply(botclient.TradeOtherAdd{Item: adenaRow(189)}, t0)
	if a, _ := r.send(t0); a.Kind() != 0 {
		t.Fatalf("one adena short of 190: %v, want a wait", a.Kind())
	}
	if got := r.world.Trade.Sale(); got != 0 {
		t.Errorf("sale %d before the confirm", got)
	}
	r.world.Apply(botclient.TradeOtherAdd{Item: adenaRow(1)}, t0)
	if a, _ := r.send(t0); a.Kind() != botclient.ActTradeConfirm {
		t.Fatalf("at the sum: %v, want the confirm", a.Kind())
	}
	if got := r.world.Trade.Sale(); got != 190 {
		t.Errorf("sale %d after the confirm, want the sum 190", got)
	}
}

// TestValuablesDue: the price of a valuables offer is 0 with an own row the bot did not pick, and
// with no unit price hook; a plain trade's sale stays 0.
func TestValuablesDue(t *testing.T) {
	r := valuablesRig(t)
	r.send(t0)
	r.world.Apply(botclient.TradeOwnAdd{Item: TradeItem{ObjectID: 0x30000999, TemplateID: swordID, Count: 1}}, t0)
	if got := r.tr.due(); got != 0 {
		t.Errorf("due %d with a row the bot did not pick, want 0", got)
	}
	r.world.Apply(botclient.TradeOtherAdd{Item: adenaRow(100000)}, t0)
	if r.tr.paid() {
		t.Error("paid with an own row the bot did not pick")
	}
	r2 := valuablesRig(t)
	r2.send(t0)
	r2.world.Apply(botclient.TradeOwnAdd{Item: rowOf(potions())}, t0)
	r2.tr.Hooks().ValuableUnit = nil
	if got := r2.tr.due(); got != 0 {
		t.Errorf("due %d with no unit price, want 0", got)
	}
}

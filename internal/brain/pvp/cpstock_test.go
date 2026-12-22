package pvp

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// cpRig is a bot stocking stock CP Potions (PvPPolicy.CPStock) with the supply
// meter on (Supply.Refill 25 percent, BuyLoad 45 percent), carrying items.
func cpRig(t *testing.T, stock int32, items ...botclient.Item) *rig {
	t.Helper()
	z := zones{etc: map[int32]datapack.EtcItem{itemCPPotion: {ID: itemCPPotion, Weight: 25}, itemGreaterCPPotion: {ID: itemGreaterCPPotion, Weight: 100}}}
	r := newRig(t, botclient.PvPPolicy{CPStock: stock, KeepCPPotions: true}, z, Hooks{})
	r.persona.Supply = botclient.SupplyPolicy{BuyLoad: 45, Refill: 25}
	r.p.meter = usemeter.New(usemeter.Deps{World: r.w, Persona: r.persona, Travel: r.cfg.Travel})
	r.w.Inventory.Items = make(map[int32]botclient.Item)
	for i, it := range items {
		it.ObjectID = int32(960 + i)
		r.w.Inventory.Items[it.ObjectID] = it
	}
	return r
}

func cpOf(id, count int32) botclient.Item { return botclient.Item{TemplateID: id, Count: count} }

// TestCPShort: the CP stock the supply list asks for (docs/pvp/cp-potions.md
// "Stock"): a Greater CP Potion counts as 4 CP Potions, nothing while
// Supply.Refill (25) percent of PvPPolicy.CPStock is carried, else the
// difference, clamped by the weight left under BuyLoad; CPLack is the same
// without the refill threshold.
func TestCPShort(t *testing.T) {
	tests := []struct {
		name       string
		stock      int32
		items      []botclient.Item
		load       int32 // carried weight, of a 1000 limit; 0 leaves the weight unknown
		want, lack int32
	}{
		{name: "CPStock 0 asks for none", stock: 0},
		{name: "none carried: all ten", stock: 10, want: 10, lack: 10},
		{name: "2 carried, under 25 percent: the 8 missing", stock: 10, items: []botclient.Item{cpOf(itemCPPotion, 2)}, want: 8, lack: 8},
		{name: "3 carried, at 30 percent: none, though 7 lack", stock: 10, items: []botclient.Item{cpOf(itemCPPotion, 3)}, lack: 7},
		{name: "a Greater one counts as 4: none", stock: 10, items: []botclient.Item{cpOf(itemGreaterCPPotion, 1)}, lack: 6},
		{name: "full in Greater and plain: none", stock: 10, items: []botclient.Item{cpOf(itemGreaterCPPotion, 2), cpOf(itemCPPotion, 2)}},
		{name: "over the stock: none", stock: 10, items: []botclient.Item{cpOf(itemGreaterCPPotion, 5)}},
		// 45 % of 1000 less 300 carried leaves 150: six at 25.
		{name: "clamped by the weight left", stock: 10, load: 300, want: 6, lack: 6},
		{name: "no weight left: none", stock: 10, load: 450},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := cpRig(t, tt.stock, tt.items...)
			if tt.load > 0 {
				r.w.Self.MaxLoad, r.w.Self.Load = 1000, tt.load
			}
			if got := r.p.CPShort(); got != tt.want {
				t.Errorf("CPShort = %d, want %d", got, tt.want)
			}
			if got := r.p.CPLack(); got != tt.lack {
				t.Errorf("CPLack = %d, want %d", got, tt.lack)
			}
		})
	}
}

// TestCPHeldAndUnits: the stock carried in CP Potions, every stack counted, and
// what a template counts for.
func TestCPHeldAndUnits(t *testing.T) {
	r := cpRig(t, 10, cpOf(itemCPPotion, 2), cpOf(itemCPPotion, 1), cpOf(itemGreaterCPPotion, 2), cpOf(1831, 9))
	if got := r.p.CPHeld(); got != 11 {
		t.Errorf("CPHeld = %d, want 11: 3 plain and 2 Greater at 4", got)
	}
	for id, want := range map[int32]int32{itemCPPotion: 1, itemGreaterCPPotion: 4, 1831: 0} {
		if got := CPUnits(id); got != want {
			t.Errorf("CPUnits(%d) = %d, want %d", id, got, want)
		}
	}
}

// TestCPShortMeterOff: with the supply meter off the refill threshold is not
// known and the stock asks for nothing; the lack ignores the weight.
func TestCPShortMeterOff(t *testing.T) {
	r := cpRig(t, 10)
	r.p.meter = nil
	if got := r.p.CPShort(); got != 0 {
		t.Errorf("CPShort with no meter = %d, want 0", got)
	}
	if got := r.p.CPLack(); got != 10 {
		t.Errorf("CPLack with no meter = %d, want the stock, 10", got)
	}
}

package workshop

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestInspect holds the workshop's state in the inspection: the book's pages and rooms, the
// store's figures, the learned target and the helm's recipe, which the book lacks, listed
// unlearned, the shield (its recipe above the craft level) left out; the lacks from the buy store's needs sorted by template; none for a bot that
// plays no workshop.
func TestInspect(t *testing.T) {
	r := newRig(t)
	r.w.Recipes.Dwarven = []int32{wsSwordRcp}
	h := r.ws.Hooks()
	h.Figures = func() Figures { return Figures{Sales: 900, Gain: 70, Fees: 60, Spent: 50, Bought: 40, Orders: 3} }
	h.BuyNeeds = func() map[int32]int64 { return map[int32]int64{wsGem: 3, wsOre: 2} }
	got, ok := r.ws.Inspect(t0)
	if !ok {
		t.Fatal("a workshop has no inspection")
	}
	if got.Dwarven != 1 || got.Common != 0 || got.Sales != 900 || got.Fees != 60 || got.Spent != 50 || got.Bought != 40 || got.Orders != 3 {
		t.Errorf("inspection %+v, want one dwarven recipe and the store's totals", got)
	}
	if got.Gain != 0 || got.Store != "" {
		t.Errorf("gain %d store %q with no store open, want none", got.Gain, got.Store)
	}
	if want := []botclient.MaterialCount{{TemplateID: wsOre, Count: 2}, {TemplateID: wsGem, Count: 3}}; !slices.Equal(got.Lacks, want) {
		t.Errorf("lacks %+v, want %+v", got.Lacks, want)
	}
	var learned, unlearned int
	for _, tg := range got.Targets {
		if tg.Learned {
			learned++
		} else {
			unlearned++
		}
	}
	if learned != 1 || unlearned != 1 || len(got.Targets) != 2 || got.Targets[0].Product != wsSword || got.Targets[1].Product != wsHelm {
		t.Errorf("targets %+v, want the sword learned and the helm not, the shield out of reach left out", got.Targets)
	}
	if got.Farms {
		t.Error("a workshop that knows a target's recipe farms")
	}
	r.w.Recipes.Dwarven = nil
	if got, _ := r.ws.Inspect(t0); !got.Farms || got.Dwarven != 0 {
		t.Errorf("inspection %+v of an empty book, want the farm path", got)
	}
	var off *Workshop
	if _, ok := off.Inspect(t0); ok {
		t.Error("a nil workshop has an inspection")
	}
}

// TestInspectStore holds the kind of the open store: manufacture, buy, products, else sell, and
// the gain counted only while one is open.
func TestInspectStore(t *testing.T) {
	tests := []struct {
		name     string
		active   bool
		kind     Kind
		products bool
		want     string
	}{
		{name: "none", want: ""},
		{name: "sell", active: true, kind: Sell, want: "sell"},
		{name: "products", active: true, kind: Sell, products: true, want: "products"},
		{name: "buy", active: true, kind: Buy, want: "buy"},
		{name: "manufacture", active: true, kind: Manufacture, want: "manufacture"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			h := r.ws.Hooks()
			h.Figures = func() Figures { return Figures{Gain: 70} }
			h.Active = func() bool { return tt.active }
			h.Kind = func() Kind { return tt.kind }
			h.Products = func() bool { return tt.products }
			got, _ := r.ws.Inspect(t0)
			if wantGain := int64(70); got.Store != tt.want || tt.active != (got.Gain == wantGain) {
				t.Fatalf("store %q gain %d, want %q with the gain only while open", got.Store, got.Gain, tt.want)
			}
		})
	}
}

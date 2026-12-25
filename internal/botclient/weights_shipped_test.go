package botclient

import (
	"os"
	"testing"
)

// TestShippedTravelWeights checks the travel map's weight table on the shipped
// datapack (#1560): one entry for every template the datapack read, the one
// weight its Infos carry, among them the recipe scroll that dropped live and
// that neither Items nor EtcItems hold.
func TestShippedTravelWeights(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	w := NewTravelMap(dp, DefaultSupplyConfig()).weights
	if len(w) != len(dp.Infos) {
		t.Errorf("weights hold %d templates, Infos %d", len(w), len(dp.Infos))
	}
	for id, info := range dp.Infos {
		if got, ok := w[id]; !ok || got != info.Weight {
			t.Errorf("weights[%d] = %d, %v; want %d", id, got, ok, info.Weight)
		}
	}
	if got := w[1786]; got != 30 {
		t.Errorf("weights[1786] (Recipe: Broad Sword) = %d, want 30", got)
	}
}

package botpanel

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestPartyOrderView: /api/parties shows a demand party's order (DH5) and
// leaves it out for another party.
func TestPartyOrderView(t *testing.T) {
	if partyOrderOf(nil) != nil {
		t.Fatal("an order for a party of none")
	}
	v := partyOrderOf(&botregistry.PartyHuntInfo{NPC: 20001, Level: 24, Spot: "necro", Items: []int32{1804}, Units: 1, Worth: 5000, Receiver: "Farm", NonHitters: []string{"Heal"}})
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"npc":20001,"level":24,"spot":"necro","items":[1804],"units":1,"worth_hour":5000,"receiver":"Farm","non_hitters":["Heal"]}`
	if string(b) != want {
		t.Fatalf("order %s, want %s", b, want)
	}
	if b, _ := json.Marshal(partyView{}); strings.Contains(string(b), `"order"`) {
		t.Fatalf("party view %s carries an order", b)
	}
}

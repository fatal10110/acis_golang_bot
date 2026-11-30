package botpanel

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestPartyBotTownName checks a party view's bot carries its town's name
// as town_name next to the town (#869), the name absent when unset.
func TestPartyBotTownName(t *testing.T) {
	giran := &botclient.Point{X: 83400, Y: 147900, Z: -3400}
	tests := []struct {
		name string
		bot  botregistry.PartyBot
		want string
		not  string
	}{
		{name: "named", bot: botregistry.PartyBot{Town: giran, TownName: "Giran"}, want: `"town_name":"Giran"`},
		{name: "unnamed", bot: botregistry.PartyBot{Town: giran}, not: "town_name"},
		{name: "no town", bot: botregistry.PartyBot{}, not: "town"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := json.Marshal(partyBotOf(tt.bot))
			if err != nil {
				t.Fatal(err)
			}
			got := string(b)
			if tt.want != "" && !strings.Contains(got, tt.want) {
				t.Errorf("view = %s, want it to contain %s", got, tt.want)
			}
			if tt.not != "" && strings.Contains(got, tt.not) {
				t.Errorf("view = %s, want no %s", got, tt.not)
			}
		})
	}
}

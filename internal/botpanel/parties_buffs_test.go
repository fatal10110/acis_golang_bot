package botpanel

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestPartyBuffsView checks the party view shows each bot's missing kit
// buffs as missing_buffs, absent when none is, and the party's lapsed
// buffs of the last hour as buffs_lapsed_hour (#949).
func TestPartyBuffsView(t *testing.T) {
	ps := botregistry.Parties{Parties: []botregistry.PartyInfo{{
		ID:          1,
		Leader:      botregistry.PartyBot{Account: "lead", MissingBuffs: []int32{1068, 1040}},
		Members:     []botregistry.PartyBot{{Account: "buffer"}},
		BuffsLapsed: 3,
	}}}
	b, err := json.Marshal(partiesOf(ps))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{`"missing_buffs":[1068,1040]`, `"buffs_lapsed_hour":3`} {
		if !strings.Contains(got, want) {
			t.Errorf("view = %s, want it to contain %s", got, want)
		}
	}
	if n := strings.Count(got, "missing_buffs"); n != 1 {
		t.Errorf("view = %s, want missing_buffs on the leader only", got)
	}
}

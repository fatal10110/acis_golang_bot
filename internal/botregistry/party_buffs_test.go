package botregistry

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestPartyBuffs: a party's bots get the kit buffs its buffers miss on
// them by character name, merged across buffers, sorted and without
// repeats, and the party the buffers' lapsed buffs of the last hour; a bot
// with no snapshot reports nothing (#949).
func TestPartyBuffs(t *testing.T) {
	snaps := map[string]botclient.Status{
		"lead": {BuffsLapsed: 1},
		"b1":   {BuffsMissing: map[string][]int32{"Lead": {1068, 1040}, "Fighter": {1040}}, BuffsLapsed: 2},
		"b2":   {BuffsMissing: map[string][]int32{"Lead": {1040, 1035}}},
	}
	info := PartyInfo{
		Leader:  PartyBot{Account: "lead", Character: "Lead"},
		Members: []PartyBot{{Account: "b1", Character: "Buffer"}, {Account: "b2", Character: "Other"}, {Account: "gone", Character: "Fighter"}},
	}
	partyBuffs(&info, func(a string) (botclient.Status, bool) { v, ok := snaps[a]; return v, ok })
	if want := []int32{1035, 1040, 1068}; !slices.Equal(info.Leader.MissingBuffs, want) {
		t.Errorf("leader missing %v, want %v", info.Leader.MissingBuffs, want)
	}
	if got := info.Members[2].MissingBuffs; !slices.Equal(got, []int32{1040}) {
		t.Errorf("fighter missing %v, want [1040]", got)
	}
	if got := info.Members[0].MissingBuffs; got != nil {
		t.Errorf("buffer missing %v, want none", got)
	}
	if info.BuffsLapsed != 3 {
		t.Errorf("lapsed %d, want 3", info.BuffsLapsed)
	}
}

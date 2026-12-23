package botclient

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestPartySpotsSurface holds the exported names to the unexported ones they
// stand for, and the wrappers to what they wrap.
func TestPartySpotsSurface(t *testing.T) {
	if PartyStrandHold != partyStrandHold || PartyEndSettle != partyEndSettle || NoTripUnpaid != noTripUnpaid || NoTripNone != noTripNone {
		t.Error("an exported name differs from the one it stands for")
	}
	f := DefaultKillFalloff()
	for _, tt := range []struct{ top, mob int }{{10, 10}, {20, 10}, {40, 5}} {
		if got, want := f.Share(tt.top, tt.mob), f.share(tt.top, tt.mob); got != want {
			t.Errorf("Share(%d, %d) = %v, want %v", tt.top, tt.mob, got, want)
		}
	}
	cl := datapack.Class{Skills: []datapack.SkillGrant{{ID: 7, MinLevel: 5, Level: 1}, {ID: 7, MinLevel: 10, Level: 2}}}
	for lvl, want := range map[int]int{4: 0, 5: 1, 12: 2} {
		if got := GrantedLevel(cl, 7, lvl); got != want {
			t.Errorf("GrantedLevel at level %d = %d, want %d", lvl, got, want)
		}
	}
	sk := datapack.Skill{Type: "HEAL_STATIC", Power: 50, MPConsume: 5}
	got, gotOK := HealOf(sk)
	want, wantOK := healOf(sk)
	if got != want || gotOK != wantOK || !gotOK {
		t.Errorf("HealOf = %+v %v, want %+v %v", got, gotOK, want, wantOK)
	}
}

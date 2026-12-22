package combat

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestUndeadSpots: a solo bot whose kit hunts undead prefers the spots at least
// half undead by spawn count; a bot in a party, or one that hunts none, has no
// preference.
func TestUndeadSpots(t *testing.T) {
	spots := []datapack.Spot{
		{Monsters: []datapack.Mob{{NPCID: 20002, Count: 3}, {NPCID: 20001, Count: 3}}},
		{Monsters: []datapack.Mob{{NPCID: 20002, Count: 1}, {NPCID: 20001, Count: 3}}},
		{Monsters: []datapack.Mob{{NPCID: 20002, Count: 4}}},
	}
	cands := []int{0, 1, 2}
	tests := []struct {
		name   string
		hunts  bool
		party  bool
		want   map[int]bool
		wantNo bool
	}{
		{name: "solo undead hunter", hunts: true, want: map[int]bool{0: true, 2: true}},
		{name: "in a party", hunts: true, party: true, wantNo: true},
		{name: "hunts none", wantNo: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, Point{}, nil, travelMap(), Hooks{})
			r.build = kitWith(botclient.ClassKit{UndeadSpots: tt.hunts})
			if tt.party {
				r.w.Apply(botclient.PartySmallWindowAll{LeaderID: 0x30000001, Members: []botclient.PartyMember{{ObjectID: 0x30000001, Name: "Lead"}}}, t0)
			}
			got := r.c.UndeadSpots(spots, cands)
			if tt.wantNo != (got == nil) {
				t.Fatalf("UndeadSpots = %v, want nil %v", got, tt.wantNo)
			}
			if len(got) != len(tt.want) {
				t.Errorf("UndeadSpots = %v, want %v", got, tt.want)
			}
			for i := range tt.want {
				if !got[i] {
					t.Errorf("spot %d is not undead in %v", i, got)
				}
			}
		})
	}
}

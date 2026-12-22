package buffs

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestKitRebuffPartyMembers holds a Party buff of the kit with a second patient:
// the bot casts it, on itself, while a member in sight within partyBuffReach
// lacks the effect; none for a member past the reach or out of sight, and none
// while a member in reach is one combat may not support (a flagged one).
func TestKitRebuffPartyMembers(t *testing.T) {
	const needy, flagged = int32(0x10000003), int32(0x10000004)
	// mate puts member id in the party and, when x is not 0, in sight at x.
	mate := func(r *rig, id int32, x int32, pvp int32) {
		r.w.Party.Members[id] = &botclient.PartyMate{PartyMember: botclient.PartyMember{ObjectID: id, Name: "mate", Level: 40, HP: 100, MaxHP: 100}}
		if x != 0 {
			r.w.Apply(botclient.CharInfo{ObjectID: id, Name: "mate", Pos: Point{X: x}, PvPFlag: pvp}, t0)
		}
	}
	tests := []struct {
		name  string
		setup func(r *rig)
		want  int32
	}{
		{"a member in reach", func(r *rig) { mate(r, needy, 1000, 0) }, skillParty},
		{"a member past the reach", func(r *rig) { mate(r, needy, 1001, 0) }, 0},
		{"a member out of sight", func(r *rig) { mate(r, needy, 0, 0) }, 0},
		{"a flagged member in reach", func(r *rig) { mate(r, needy, 500, 0); mate(r, flagged, 600, 1) }, 0},
		{"a flagged member past the reach", func(r *rig) { mate(r, needy, 500, 0); mate(r, flagged, 1500, 1) }, skillParty},
		{"a member that holds the buff", func(r *rig) {
			mate(r, needy, 500, 0)
			r.w.Party.Members[needy].Buffs = botclient.Buffs{skillParty: at(20 * time.Minute)}
			r.w.Party.Members[needy].BuffLevels = map[int32]int32{skillParty: 1}
		}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buff := botclient.Buff{Skill: skillParty, Party: true}
			r := newRig(t, botclient.ClassKit{Buffs: []botclient.Buff{buff}}, nil, skillParty)
			// The bot holds the buff itself, so only a member can make it due.
			r.w.Buffs = botclient.Buffs{skillParty: at(20 * time.Minute)}
			r.w.BuffLevels = map[int32]int32{skillParty: 1}
			r.w.Party.Members = map[int32]*botclient.PartyMate{}
			tt.setup(r)
			skill, on := cast(r.f.KitRebuff(r.kit.Buffs, t0))
			if skill != tt.want || tt.want != 0 && on != selfID {
				t.Errorf("KitRebuff casts %d on %d, want %d on the bot", skill, on, tt.want)
			}
		})
	}
}

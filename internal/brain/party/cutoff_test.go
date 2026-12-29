package party

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSpecCutOffMember is #1678's member: on ground from which no gatekeeper
// and no spot is reachable, its walk to its leader ends unreachable and it
// takes /unstuck, once, held through the cast as the leader moves on; with a
// gatekeeper in its ground it keeps waiting for its leader.
func TestSpecCutOffMember(t *testing.T) {
	const gk = int32(30080)
	gates := func(x int32) *botclient.TravelMap {
		dp := &datapack.Datapack{
			NPCs:      map[int32]datapack.NPC{gk: {ID: gk, Type: "Gatekeeper"}},
			Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "gate", Spawns: []datapack.Spawn{{NPCID: gk, Positions: []datapack.Position{{X: x, Y: 2000}}}}}}},
			Teleports: travel.TeleportTable{int(gk): {{Kind: travel.KindStandard, PriceID: 57, PriceCount: 1000, Location: location.Location{X: int(x) + 100, Y: 2000}}}},
		}
		return botclient.NewTravelMap(dp, botclient.SupplyConfig{})
	}
	// The bot stands at home, west of splitNav's wall; its leader east of it.
	lead := Point{X: 10000, Y: 2000}
	for _, tc := range []struct {
		name string
		gate int32
		want botclient.ActionKind
	}{
		{"cut off", 12000, botclient.ActUserCommand},
		{"a gatekeeper in its ground", 3000, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFrig(t, frigOpts{nav: true, split: true, travel: gates(tc.gate)})
			f.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
			f.join(lead)
			var got []botclient.ActionKind
			for d := time.Second; d <= 20*time.Second; d += time.Second {
				a, _ := f.p.Follow(at(d))
				if a.Kind() == botclient.ActUserCommand {
					got = append(got, a.Kind())
					f.w.Apply(botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: 2099, Level: 1, HitTime: 5 * time.Minute}, at(d))
				}
			}
			if (len(got) == 1) != (tc.want != 0) || len(got) > 1 {
				t.Fatalf("asked %d times, want %v", len(got), tc.want)
			}
			if tc.want == 0 {
				return
			}
			// The leader moves on: the new slot's walk waits the cast out.
			f.w.Apply(botclient.StopMove{ObjectID: leaderID, Pos: Point{X: 11000, Y: 3000}}, at(30*time.Second))
			for d := 30 * time.Second; d <= time.Minute; d += time.Second {
				if a, ok := f.p.Follow(at(d)); !ok || a.Kind() == botclient.ActMove || a.Kind() == botclient.ActUserCommand {
					t.Fatalf("%v: %v %v, want the hold", d, a.Kind(), ok)
				}
			}
		})
	}
}

package party

import (
	"encoding/binary"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/geo/block"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/travel"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestSpecMemberLeavesByWater: a member on cut off ground whose walk to its
// leader ended unreachable recalls, and once the recall took it nowhere walks
// off by water (#1684); the walk under way keeps the turn when the leader
// moves on, so no walk to it takes the member back onto that ground.
func TestSpecMemberLeavesByWater(t *testing.T) {
	// A wall parts the ground, its gap under the water.
	end := block.RegionBlocksY*block.CellsY - 1
	terrain := (&geotest.Terrain{}).Raise(512, 0, 515, 199, geotest.Wall).Raise(512, 240, 515, end, geotest.Wall)
	water := nav.NewWater([]nav.WaterBox{{X1: 7700, Y1: 2000, X2: 8700, Y2: 5000, MinZ: -50, MaxZ: 50}})
	n, err := buildTestNavWater(terrain, navWindow(0, 0, 3, 1), water)
	if err != nil {
		t.Fatal(err)
	}
	const gk = int32(30080)
	dp := &datapack.Datapack{
		NPCs:      map[int32]datapack.NPC{gk: {ID: gk, Type: "Gatekeeper"}},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Name: "gate", Spawns: []datapack.Spawn{{NPCID: gk, Positions: []datapack.Position{{X: 3000, Y: 3500}}}}}}},
		Teleports: travel.TeleportTable{int(gk): {{Kind: travel.KindStandard, PriceID: 57, PriceCount: 1000, Location: location.Location{X: 3100, Y: 3500}}}},
	}
	f := newFrig(t, frigOpts{nav: true, on: n, travel: botclient.NewTravelMap(dp, botclient.SupplyConfig{})})
	f.cfg.Spots = botclient.NewSpotRegistry(nil, 1)
	beside, lead := Point{X: 8800, Y: 3500}, Point{X: 3000, Y: 3500}
	f.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: beside, Fast: true}, t0)
	f.join(lead)
	var asked bool
	now := t0
	follow := func() (botclient.Action, bool) {
		a, ok := f.p.Follow(now)
		if a.Kind() != botclient.ActHold {
			f.wk.Sent(a, now)
		}
		return a, ok
	}
	// Without a swim speed no walk reaches the leader: the member recalls.
	for i := 0; i < 20 && !asked; i++ {
		now = now.Add(time.Second)
		a, _ := follow()
		asked = a.Kind() == botclient.ActUserCommand
	}
	if !asked {
		t.Fatal("no /unstuck")
	}
	cast := botclient.MagicSkillUse{CasterID: selfID, TargetID: selfID, SkillID: 2099, Level: 1, HitTime: 5 * time.Minute}
	f.wk.Observe(cast, now)
	f.w.Apply(cast, now)
	f.w.Self.SwimSpeed = 50
	now = now.Add(6 * time.Minute)
	a, ok := follow()
	if !ok || a.Kind() != botclient.ActMove || !f.wk.Leaving() {
		t.Fatalf("after the recall %v %v, want the walk off by water", a.Kind(), ok)
	}
	// The record of a member left behind counts the walk off (#1720).
	f.p.trackBehind("Leader", now)
	f.p.trackBehind("Leader", now.Add(5*time.Second))
	if got := f.p.away.cutFor; got != 5*time.Second {
		t.Fatalf("cut off for %v, want 5s", got)
	}
	// The party gets a new leader whose place the member does not know: a
	// follow slot anew, which alone would hold the member where it is.
	row := func(id int32, name string) botclient.PartyMember {
		return botclient.PartyMember{ObjectID: id, Name: name, HP: 100, MaxHP: 100, MP: 100, MaxMP: 100, Level: 20}
	}
	ev := botclient.PartySmallWindowAll{LeaderID: mateID2, Loot: byTurn, Members: []botclient.PartyMember{row(leaderID, "Lead"), row(mateID2, "Next")}}
	f.w.Apply(ev, now)
	f.death.Event(ev, now)
	var moves int
	for i := 0; i < 80 && f.wk.Leaving(); i++ {
		if a.Kind() == botclient.ActMove {
			p := a.Payload()
			i32 := func(off int) int32 { return int32(binary.LittleEndian.Uint32(p[off:])) }
			to := Point{X: i32(1), Y: i32(5), Z: i32(9)}
			if to.X >= beside.X {
				t.Fatalf("move to %v heads back onto the cut off ground", to)
			}
			moves++
			ev := botclient.MoveToLocation{ObjectID: selfID, Origin: Point{X: i32(13), Y: i32(17), Z: i32(21)}, Dest: to}
			f.wk.Observe(ev, now)
			f.w.Apply(ev, now)
			now = f.w.Self.Arrival()
		}
		now = now.Add(time.Second)
		a, _ = follow()
	}
	if moves == 0 || f.wk.Leaving() {
		t.Fatalf("%d moves, leaving %v: want the walk off finished", moves, f.wk.Leaving())
	}
}

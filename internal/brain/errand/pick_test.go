package errand

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// fakeParty is the party's answers to a visitor.
type fakeParty struct {
	leash Leash
	// walkable is the test of the spawns the bot may walk to, any when nil.
	walkable func(Point) bool
}

func (p fakeParty) TownLeash(time.Time) Leash { return p.leash }

func (p fakeParty) SpawnWalk(time.Time) func(Point) bool {
	if p.walkable == nil {
		return func(Point) bool { return true }
	}
	return p.walkable
}

// spawnMap is a travel map whose NPC spawns are spawns.
func spawnMap(spawns map[int32][]Point) *botclient.TravelMap {
	var list []datapack.Spawn
	for id, ps := range spawns {
		// The map keeps a spawn with one position only.
		for _, p := range ps {
			list = append(list, datapack.Spawn{NPCID: id, Positions: []datapack.Position{{X: p.X, Y: p.Y, Z: p.Z}}})
		}
	}
	dp := &datapack.Datapack{
		Restarts:  &restart.Table{},
		Spawnlist: &datapack.Spawnlist{Makers: []*datapack.Maker{{Spawns: list}}},
	}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
}

// TestPick chooses a visit: the nearest NPC in sight, else the nearest spawn
// within reach, and the cases of a member of a party, a bot told to follow
// and a leader that left its town. It ports pickVisit's rules.
func TestPick(t *testing.T) {
	const (
		other    = int32(30600)
		far      = int32(30700)
		reach    = int32(3000)
		otherObj = int32(0x20000002)
	)
	spawns := map[int32][]Point{guideNPC: {{X: 2000}}, other: {{X: 1000, Y: 50}}, far: {{X: 9000}}}
	tests := []struct {
		name      string
		travel    bool
		inSight   map[int32]Point // object id -> position, as guideNPC or other by id
		playerLed bool
		following bool
		party     Party
		npcs      []int32
		want      Visit
		wantOK    bool
	}{
		{
			name: "nearest spawn within reach", travel: true, npcs: []int32{guideNPC, other},
			want: Visit{npcID: other, at: Point{X: 1000, Y: 50}}, wantOK: true,
		},
		{name: "a spawn beyond reach is none", travel: true, npcs: []int32{far}},
		{
			name: "a farther spawn within reach", travel: true, npcs: []int32{guideNPC, far},
			want: Visit{npcID: guideNPC, at: Point{X: 2000}}, wantOK: true,
		},
		{name: "no travel map: no walk out of sight", npcs: []int32{guideNPC, other}},
		{
			name: "in sight beats a nearer spawn", travel: true, inSight: map[int32]Point{guide: {X: 2500}}, npcs: []int32{guideNPC, other},
			want: Visit{npcID: guideNPC, at: Point{X: 2500}, obj: guide}, wantOK: true,
		},
		{
			name: "the nearer of two in sight", inSight: map[int32]Point{guide: {X: 2500}, otherObj: {X: 400}}, npcs: []int32{guideNPC, other},
			want: Visit{npcID: other, at: Point{X: 400}, obj: otherObj}, wantOK: true,
		},
		{name: "a player's party member stays with it", travel: true, playerLed: true, npcs: []int32{other}},
		{
			name: "a player's party member in its leader's town walks to that town's", travel: true, playerLed: true,
			party: fakeParty{leash: LeashTown}, npcs: []int32{other}, want: Visit{npcID: other, at: Point{X: 1000, Y: 50}}, wantOK: true,
		},
		{
			name: "in its leader's town, not to a spawn outside it", travel: true, playerLed: true,
			party: fakeParty{leash: LeashTown, walkable: func(p Point) bool { return p.X != 1000 }}, npcs: []int32{other},
		},
		{
			name: "its leader left the town: none, even in sight", travel: true, playerLed: true, inSight: map[int32]Point{guide: {X: 100}},
			party: fakeParty{leash: LeashLeft}, npcs: []int32{guideNPC},
		},
		{name: "told to follow: no walk out of sight", travel: true, following: true, npcs: []int32{other}},
		{
			name: "told to follow: in sight still", travel: true, following: true, inSight: map[int32]Point{guide: {X: 100}}, npcs: []int32{guideNPC},
			want: Visit{npcID: guideNPC, at: Point{X: 100}, obj: guide}, wantOK: true,
		},
		{
			name: "a party with no leash and no player lead walks", travel: true, party: fakeParty{leash: LeashNone}, npcs: []int32{other},
			want: Visit{npcID: other, at: Point{X: 1000, Y: 50}}, wantOK: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var travel *botclient.TravelMap
			if tt.travel {
				travel = spawnMap(spawns)
			}
			r := newRig(t, nil, Point{}, travel)
			for obj, p := range tt.inSight {
				id := guideNPC
				if obj == otherObj {
					id = other
				}
				r.world.Apply(botclient.NPCInfo{ObjectID: obj, NPCID: id, Pos: p}, t0)
			}
			if tt.playerLed {
				r.world.Party.LeaderID = 99
			}
			c := r.visitor.c
			c.Party = tt.party
			if tt.following {
				c.Following = func() bool { return true }
			}
			v := NewVisitor(c)
			got, ok := v.Pick(tt.npcs, reach, t0)
			if ok != tt.wantOK || got != tt.want {
				t.Errorf("Pick = %+v, %v, want %+v, %v", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

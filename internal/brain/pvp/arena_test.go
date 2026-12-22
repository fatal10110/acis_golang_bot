package pvp

import (
	"time"

	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestArena: the bot and a player are in the same arena by the travel map's
// arena polygons, and the arena's edge is the distance to its nearest side.
func TestArena(t *testing.T) {
	two := zones{arenas: []datapack.Zone{box(-2000, 2000, -2000, 2000), box(4000, 6000, -2000, 2000)}}
	r := newRig(t, botclient.PvPPolicy{}, two, Hooks{})
	r.player(foeID, foeName, Point{X: 30}, 0, 0)
	r.player(thirdID, "third", Point{X: 5000}, 0, 0)
	r.player(thirdID+1, "fourth", Point{X: 3000}, 0, 0)
	r.mob(mobID, Point{X: 30})
	if !r.p.InArena(t0) || !r.p.SameArena(foeID, t0) {
		t.Error("the bot and a player of its arena are not in the same one")
	}
	if r.p.SameArena(thirdID, t0) || r.p.SameArena(thirdID+1, t0) {
		t.Error("a player of another arena or of none is in the bot's")
	}
	if r.p.SameArena(mobID, t0) || r.p.SameArena(thirdID+9, t0) {
		t.Error("a monster or a creature out of sight is in the bot's arena")
	}
	if got := r.p.arenaAt(Point{X: 1900}); got.Arena != 1 || got.Edge != 100 {
		t.Errorf("arenaAt = %+v, want arena 1 at 100 from its edge", got)
	}
	if got := r.p.arenaAt(Point{X: 5000, Y: 1000}); got.Arena != 2 || got.Edge != 1000 {
		t.Errorf("arenaAt = %+v, want arena 2 at 1000 from its edge", got)
	}
	if got := r.p.arenaAt(Point{X: 3000}); got.Arena != 0 {
		t.Errorf("arenaAt outside = %+v, want none", got)
	}
	r.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 3000}, Fast: true}, at(1))
	if r.p.InArena(at(1)) || r.p.SameArena(foeID, at(1)) {
		t.Error("a bot outside every arena is in one")
	}
	none := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	none.player(foeID, foeName, Point{X: 30}, 0, 0)
	if none.p.InArena(t0) || none.p.SameArena(foeID, t0) {
		t.Error("a travel map with no arena has one")
	}
}

// TestMoveOK: inside an arena a step ends at least arenaEdge inside, or
// further in than it started; outside one, and in a duel, the duel ground's
// say holds.
func TestMoveOK(t *testing.T) {
	for _, tt := range []struct {
		name     string
		from, to Point
		want     bool
	}{
		{"deep inside", Point{}, Point{X: 500}, true},
		{"onto the edge band", Point{}, Point{X: 1900}, false},
		{"out of the arena", Point{}, Point{X: 2500}, false},
		{"along the edge band, no further in", Point{X: 1900}, Point{X: 1900, Y: 100}, false},
		{"deeper in from the band", Point{X: 1950}, Point{X: 1900}, true},
		{"closer to the edge from the band", Point{X: 1900}, Point{X: 1950}, false},
		{"out of the band to the middle", Point{X: 1900}, Point{X: 1000}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, botclient.PvPPolicy{}, arena, Hooks{})
			if got := r.p.MoveOK(tt.from, tt.to, t0); got != tt.want {
				t.Errorf("MoveOK = %v, want %v", got, tt.want)
			}
		})
	}
	ground := false
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{DuelGround: func(Point, Point, time.Time) bool { return ground }})
	if r.p.MoveOK(Point{}, Point{X: 40}, t0) {
		t.Error("a step the duel ground refuses is ok")
	}
	ground = true
	if !r.p.MoveOK(Point{}, Point{X: 40}, t0) {
		t.Error("a step the duel ground allows is not ok")
	}
	if !newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{}).p.MoveOK(Point{}, Point{X: 40}, t0) {
		t.Error("a step is refused with no duel ground")
	}
}

// TestSegmentDist: the distance to a segment is to its nearest point.
func TestSegmentDist(t *testing.T) {
	for _, tt := range []struct {
		x, y, ax, ay, bx, by, want float64
	}{
		{5, 5, 0, 0, 10, 0, 5},
		{-3, 4, 0, 0, 10, 0, 5},
		{13, 4, 0, 0, 10, 0, 5},
		{3, 4, 7, 7, 7, 7, 5},
	} {
		if got := segmentDist(tt.x, tt.y, tt.ax, tt.ay, tt.bx, tt.by); got != tt.want {
			t.Errorf("segmentDist(%v, %v) = %v, want %v", tt.x, tt.y, got, tt.want)
		}
	}
}

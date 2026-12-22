package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/network/clientpackets"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// groundRig is a bot at the origin in the duel of the tests, fighting foe at
// foe, wired as the entry wires it (the package's hooks, combat's step check); it
// returns the rig and the time the fight starts.
func groundRig(t *testing.T, z zones, foe Point) (*rig, time.Time) {
	t.Helper()
	r := newRig(t, botclient.PvPPolicy{}, z, Hooks{})
	r.p.Wire()
	r.c.Hooks().MoveOK = r.p.MoveOK
	r.player(foeID, foeName, foe, 0, 0)
	return r, r.duelFighting()
}

// TestDuelGround: a duellist's step keeps duelEdge (100) off peace, town, Derby
// and arena ground and off a siege zone it does not stand in, and within 1800 of
// its opponent (docs/pvp/finding.md "Duel ground"); a spot already within
// duelEdge of it is left by any step that leads further out; outside a duel
// nothing is held.
func TestDuelGround(t *testing.T) {
	town := zones{towns: []datapack.Zone{box(-500, 500, -500, -120)}}
	derby := zones{derby: []datapack.Zone{box(-500, 500, -500, -120)}}
	tests := []struct {
		name     string
		zones    zones
		foe      Point
		noDuel   bool
		noTravel bool
		from, to Point
		want     bool
	}{
		{name: "a step toward a town that ends 90 off it", zones: town, foe: Point{X: 60}, to: Point{Y: -30}},
		{name: "a step that ends 110 off it", zones: town, foe: Point{X: 60}, to: Point{Y: -10}, want: true},
		{name: "a step along the town's edge", zones: town, foe: Point{X: 60}, to: Point{X: 40, Y: 20}, want: true},
		{name: "a step across the town and out of its margin", zones: town, foe: Point{X: 60}, from: Point{Y: 400}, to: Point{Y: -600}},
		{name: "outside a duel nothing is held", zones: town, noDuel: true, to: Point{Y: -300}, want: true},
		{name: "no travel map forbids nothing", zones: town, foe: Point{X: 60}, noTravel: true, to: Point{Y: -300}, want: true},
		{name: "within 100 of a peace zone, a step that leads out", zones: zones{peace: []datapack.Zone{box(50, 500, -500, 500)}}, foe: Point{Y: 300}, from: Point{X: -20}, to: Point{X: -60}, want: true},
		{name: "within 100 of a peace zone, a step that leads in", zones: zones{peace: []datapack.Zone{box(50, 500, -500, 500)}}, foe: Point{Y: 300}, from: Point{X: -20}, to: Point{X: 10}},
		{name: "a step toward a Derby track that ends 90 off it", zones: derby, foe: Point{X: 60}, to: Point{Y: -30}},
		{name: "a step that ends 110 off a Derby track", zones: derby, foe: Point{X: 60}, to: Point{Y: -10}, want: true},
		{name: "a step toward an arena", zones: zones{arenas: []datapack.Zone{box(500, 1000, -1000, 1000)}}, foe: Point{Y: 300}, to: Point{X: 440}},
		{name: "a foreign siege zone", zones: zones{sieges: []datapack.Zone{box(100, 500, -100, 100)}}, foe: Point{Y: 300}, to: Point{X: 40}},
		{name: "the siege the bot stands in is its ground", zones: zones{sieges: []datapack.Zone{box(-100, 500, -100, 100)}}, foe: Point{Y: 300}, to: Point{X: 40}, want: true},
		{name: "a step that ends past the leash of the opponent", zones: town, foe: Point{X: -1830}, to: Point{X: 10}},
		{name: "a step that ends within the leash", zones: town, foe: Point{X: -1830}, to: Point{X: -40}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, fight := groundRig(t, tt.zones, tt.foe)
			if tt.noDuel {
				r, fight = newRig(t, botclient.PvPPolicy{}, tt.zones, Hooks{}), t0
				r.p.Wire()
			}
			if tt.noTravel {
				r.cfg.Travel = nil
			}
			if got := r.p.DuelGround(tt.from, tt.to, fight); got != tt.want {
				t.Errorf("DuelGround(%v, %v) = %v, want %v", tt.from, tt.to, got, tt.want)
			}
			if got := r.p.MoveOK(tt.from, tt.to, fight); got != tt.want {
				t.Errorf("MoveOK(%v, %v) = %v, want %v: the combat hook must read the ground", tt.from, tt.to, got, tt.want)
			}
		})
	}
}

// TestDuelClear: a duellist's step keeps out of every aggressive monster's aggro
// range plus 300 (docs/pvp/finding.md "Clear of monsters"), or, from a spot
// inside one, ends further out; a summon, a dead monster, an unattackable one and
// a passive one hold nothing.
func TestDuelClear(t *testing.T) {
	// A monster 500 east with an aggro range of 100: a disc of 400 around it.
	z := zones{npcs: map[int32]datapack.NPC{20001: {AggroRange: 100}, 12077: {AggroRange: 100}, 20002: {}}}
	tests := []struct {
		name     string
		setup    func(r *rig)
		from, to Point
		want     bool
	}{
		{name: "a step that crosses the disc", setup: func(r *rig) { r.mob(mobID, Point{X: 500}) }, to: Point{X: 900}},
		{name: "a step that skirts it", setup: func(r *rig) { r.mob(mobID, Point{X: 500}) }, to: Point{Y: -300}, want: true},
		{name: "a step that ends 50 inside the disc", setup: func(r *rig) { r.mob(mobID, Point{X: 500}) }, to: Point{X: 150}},
		{name: "from inside the disc, a step further out", setup: func(r *rig) { r.mob(mobID, Point{X: 500}) }, from: Point{X: 300}, to: Point{X: 250}, want: true},
		{name: "from inside the disc, a step deeper in", setup: func(r *rig) { r.mob(mobID, Point{X: 500}) }, from: Point{X: 300}, to: Point{X: 350}},
		{name: "a summon", setup: func(r *rig) { r.summon(summonID, "owner", Point{X: 500}, 0, 0) }, to: Point{X: 900}, want: true},
		{name: "a passive monster", setup: func(r *rig) {
			r.feed(botclient.NPCInfo{ObjectID: mobID, NPCID: 20002, Attackable: true, Pos: Point{X: 500}, CollisionRadius: 9}, t0)
		}, to: Point{X: 900}, want: true},
		{name: "a monster the bot cannot attack", setup: func(r *rig) {
			r.feed(botclient.NPCInfo{ObjectID: mobID, NPCID: 20001, Pos: Point{X: 500}, CollisionRadius: 9}, t0)
		}, to: Point{X: 900}, want: true},
		{name: "a dead monster", setup: func(r *rig) {
			r.mob(mobID, Point{X: 500})
			r.feed(botclient.Die{ObjectID: mobID}, t0)
		}, to: Point{X: 900}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, fight := groundRig(t, z, Point{Y: 100})
			tt.setup(r)
			if got := r.p.DuelGround(tt.from, tt.to, fight); got != tt.want {
				t.Errorf("DuelGround(%v, %v) = %v, want %v", tt.from, tt.to, got, tt.want)
			}
		})
	}
	r, fight := groundRig(t, z, Point{Y: 100})
	r.mob(mobID, Point{X: 500})
	r.summon(summonID, "owner", Point{X: 700}, 0, 0)
	ds := r.p.AggroDiscs(fight)
	if len(ds) != 1 || ds[0].At != (Point{X: 500}) || ds[0].R != 400 {
		t.Errorf("AggroDiscs = %+v, want the one disc of the monster: aggro 100 and 300 clear", ds)
	}
}

// TestDuelHeld: the server's follow toward the duel opponent is held while the
// bot stands within 100 of forbidden ground or the straight segment to the
// opponent comes within 100 of it; the swing and the steps that would walk for it
// are held then (combat's hooks), and the ones the opponent is in reach of are
// not.
func TestDuelHeld(t *testing.T) {
	across := zones{peace: []datapack.Zone{box(-500, 500, 270, 1000)}}
	tests := []struct {
		name  string
		zones zones
		foe   Point
		id    int32
		want  bool
	}{
		{name: "the opponent 30 inside a peace zone", zones: across, foe: Point{Y: 300}, id: foeID, want: true},
		{name: "back 200 out of it", zones: across, foe: Point{Y: 70}, id: foeID},
		{name: "another object than the opponent", zones: across, foe: Point{Y: 300}, id: thirdID},
		{name: "the bot within 100 of a town", zones: zones{towns: []datapack.Zone{box(-500, 500, -150, -60)}}, foe: Point{Y: 70}, id: foeID, want: true},
		{name: "no forbidden ground", foe: Point{Y: 300}, id: foeID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, fight := groundRig(t, tt.zones, tt.foe)
			r.player(thirdID, "third", Point{Y: 90}, 0, 0)
			if got := r.p.DuelHeld(tt.id, fight); got != tt.want {
				t.Errorf("DuelHeld = %v, want %v", got, tt.want)
			}
			// The bot's reach is the melee reach (in 40 and more of the
			// radii): the swing is held only while the opponent is out of it.
			if got, want := r.p.SwingHeld(tt.id, fight), tt.want && !r.p.MeleeInRange(tt.id, fight); got != want {
				t.Errorf("SwingHeld = %v, want %v", got, want)
			}
		})
	}
	r := newRig(t, botclient.PvPPolicy{}, across, Hooks{})
	r.p.Wire()
	r.player(foeID, foeName, Point{Y: 300}, 0, 0)
	if r.p.DuelHeld(foeID, t0) {
		t.Error("the follow is held outside a duel")
	}
}

// TestDuelGroundStop: the bot drops its intention on the opponent for the
// duel's ground when it stands within 100 of forbidden ground, or the opponent is
// out of reach and the straight segment to it or to the end of its walk, or the
// bot's own leg's destination, comes within 100 of it; never without the guards'
// intention on it.
func TestDuelGroundStop(t *testing.T) {
	peace := zones{peace: []datapack.Zone{box(50, 500, -500, 500)}}
	arena := zones{arenas: []datapack.Zone{box(500, 1000, -1000, 1000)}}
	town := zones{towns: []datapack.Zone{box(60, 500, 100, 200)}}
	across := zones{peace: []datapack.Zone{box(-500, 500, 270, 1000)}}
	tests := []struct {
		name   string
		zones  zones
		foe    Point
		move   *botclient.MoveToLocation
		intent bool
		want   bool
	}{
		{name: "the bot within 100 of a peace zone", zones: peace, foe: Point{Y: 300}, intent: true, want: true},
		{name: "the same without the intention", zones: peace, foe: Point{Y: 300}},
		{name: "the opponent in reach of a bot within 100 of the zone", zones: peace, foe: Point{X: -40}, intent: true, want: true},
		{name: "the opponent in reach, the ground clear", zones: arena, foe: Point{X: 30}, intent: true},
		{
			name: "its own leg ending 60 from an arena", zones: arena, foe: Point{Y: 300}, intent: true, want: true,
			move: &botclient.MoveToLocation{ObjectID: selfID, Origin: Point{}, Dest: Point{X: 440}},
		},
		{
			name: "its own leg ending clear of it", zones: arena, foe: Point{Y: 300}, intent: true,
			move: &botclient.MoveToLocation{ObjectID: selfID, Origin: Point{}, Dest: Point{X: 100}},
		},
		{
			name: "the opponent walking toward a town's margin", zones: town, foe: Point{X: -300, Y: 300}, intent: true, want: true,
			move: &botclient.MoveToLocation{ObjectID: foeID, Origin: Point{X: -300, Y: 300}, Dest: Point{Y: 300}},
		},
		{
			name: "the opponent walking clear of it", zones: town, foe: Point{X: -300, Y: 300}, intent: true,
			move: &botclient.MoveToLocation{ObjectID: foeID, Origin: Point{X: -300, Y: 300}, Dest: Point{X: -200, Y: 300}},
		},
		{name: "no ground at all", foe: Point{Y: 300}, intent: true},
		{name: "the bot clear and still, the opponent out of reach 30 inside a peace zone's margin", zones: across, foe: Point{Y: 300}, intent: true, want: true},
		{name: "the same, the opponent back 200 out of it", zones: across, foe: Point{Y: 70}, intent: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, fight := groundRig(t, tt.zones, tt.foe)
			if tt.move != nil {
				r.feed(*tt.move, fight)
			}
			if got := r.p.DuelGroundStop(foeID, tt.intent, fight); got != tt.want {
				t.Errorf("DuelGroundStop = %v, want %v", got, tt.want)
			}
			if got := r.p.DuelGroundStop(thirdID, tt.intent, fight); got {
				t.Error("DuelGroundStop for an object that is not the opponent")
			}
		})
	}
}

// TestDuelGroundDisengage: the guard rule stops the attack on the opponent
// while the bot stands within 100 of a peace zone, with the disengage move that
// leads out, and does not once the bot is clear (the rule reads the guards' own
// intention); the move is the guards' send, paced by the frame pacer.
func TestDuelGroundDisengage(t *testing.T) {
	r, fight := groundRig(t, zones{peace: []datapack.Zone{box(50, 500, -500, 500)}}, Point{Y: 300})
	if _, ok := r.p.GuardRule(fight); ok {
		t.Fatal("the guard stops with no intention on the opponent")
	}
	r.p.GuardSent(send(botclient.ActAttack, foeID, 0), fight)
	a, ok := r.p.GuardRule(fight)
	if !ok || a.Kind() != botclient.ActMove {
		t.Fatalf("the guard answered %v %v, want the disengage move", a.Kind(), ok)
	}
	mv, err := clientpackets.DecodeMoveBackwardToLocation(a.Payload())
	if err != nil {
		t.Fatalf("the move's payload: %v", err)
	}
	if d := (Point{X: mv.TargetX, Y: mv.TargetY, Z: mv.TargetZ}); r.p.groundDist(d, d) <= r.p.groundDist(Point{}, Point{}) {
		t.Errorf("move to %v leads no further out of the zone", d)
	}
	r.p.GuardSent(a, fight)
	if _, ok := r.p.GuardRule(fight); ok {
		t.Error("the guard stops again after its move dropped the intention")
	}
}

// TestDuelClearFollow: the server's follow toward the opponent is held, and the
// intention on it dropped, while the straight segment to it, or to the end of its
// walk, crosses an aggressive monster's clearance (docs/pvp/finding.md "The
// server's follow", present TestPvPDuelClearFollow #606); a passive monster holds
// nothing.
func TestDuelClearFollow(t *testing.T) {
	// The monster 395 east of the segment from the bot at (0, 0) to a foe at
	// (0, 300): its disc (400) crosses the segment, not either end (422 off).
	z := zones{npcs: map[int32]datapack.NPC{20001: {AggroRange: 100}, 20002: {}}}
	mob := Point{X: 395, Y: 150}
	tests := []struct {
		name    string
		foe     Point
		passive bool
		move    *botclient.MoveToLocation
		want    bool
	}{
		{name: "the opponent out of reach across the disc", foe: Point{Y: 300}, want: true},
		{name: "back clear of it: the segment ends 403 off", foe: Point{Y: 70}},
		{name: "a passive monster there", foe: Point{Y: 300}, passive: true},
		{
			name: "a walking opponent whose walk ends across the disc", foe: Point{X: -300, Y: 300}, want: true,
			move: &botclient.MoveToLocation{ObjectID: foeID, Origin: Point{X: -300, Y: 300}, Dest: Point{Y: 300}},
		},
		{
			name: "a walking opponent whose walk stays clear of it", foe: Point{X: -300, Y: 300},
			move: &botclient.MoveToLocation{ObjectID: foeID, Origin: Point{X: -300, Y: 300}, Dest: Point{X: -300, Y: 100}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, fight := groundRig(t, z, tt.foe)
			if tt.passive {
				r.feed(botclient.NPCInfo{ObjectID: mobID, NPCID: 20002, Attackable: true, Pos: mob, CollisionRadius: 9}, t0)
			} else {
				r.mob(mobID, mob)
			}
			if tt.move != nil {
				r.feed(*tt.move, fight)
			}
			if got := r.p.DuelGroundStop(foeID, true, fight); got != tt.want {
				t.Errorf("DuelGroundStop = %v, want %v", got, tt.want)
			}
			// A standing opponent is the follow's own segment: DuelHeld reads it.
			if tt.move == nil {
				if got := r.p.DuelHeld(foeID, fight); got != tt.want {
					t.Errorf("DuelHeld = %v, want %v", got, tt.want)
				}
			}
		})
	}
}

// TestDuelGroundStands: the stand points of the pole and the kite keep to the
// duel's ground (present TestPvPDuelFightGround and TestPvPKite): the pole's
// first point 100 off a town is skipped, the first one clear of it taken, and
// none is left when forbidden ground (a town, an arena, a siege zone) closes
// every heading; the kite's first point clear of a town is taken.
func TestDuelGroundStands(t *testing.T) {
	t.Run("a pole stand point near a town is skipped, the first clear taken", func(t *testing.T) {
		r, fight := groundRig(t, zones{towns: []datapack.Zone{box(-500, 500, -500, -120)}}, Point{X: 60})
		r.wield(1, poleItem, rhand)
		r.player(thirdID, "x", Point{X: 50, Y: 75}, 0, 0)
		a := r.p.PoleReposition(foeID, fight)
		if a.Kind() != botclient.ActMove {
			t.Fatalf("reposition = %v, want a move", a.Kind())
		}
		if d := r.p.stand.at; r.p.groundDist(d, Point{}) < duelEdge {
			t.Errorf("stand point %v within %d of the town", d, duelEdge)
		}
	})
	t.Run("no stand point on duel ground: the hold", func(t *testing.T) {
		r, fight := groundRig(t, zones{
			towns:  []datapack.Zone{box(-500, 500, -500, -120)},
			arenas: []datapack.Zone{box(-500, 500, 120, 500)},
			sieges: []datapack.Zone{box(100, 500, -100, 100)},
		}, Point{X: 60})
		r.wield(1, poleItem, rhand)
		r.player(thirdID, "x", Point{X: 50, Y: 75}, 0, 0)
		if a := r.p.PoleReposition(foeID, fight); a.Kind() == botclient.ActMove {
			t.Errorf("reposition to a stand point on forbidden ground: %v", r.p.stand.at)
		}
	})
	t.Run("the kite's first point clear of a town", func(t *testing.T) {
		r, fight := groundRig(t, zones{towns: []datapack.Zone{box(-300, 300, -1000, -250)}}, Point{Y: 300})
		pt, ok := r.p.kitePoint(Point{}, Point{Y: 300}, 584, fight)
		if !ok || pt.Y < -150 {
			t.Errorf("kitePoint = %v %v, want a point 100 or more off the town (Y of -150 and over)", pt, ok)
		}
		if pt == (Point{Y: 300 - 584}) {
			t.Errorf("kitePoint took the straight-away point %v in the town", pt)
		}
	})
}

package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestWaterClicks checks the clicks the server walks straight, an attack on
// a monster and a pick-up of an item, against the lake over open ground
// (#884): a click whose line ends in water, or swims longer than one breath
// on the way, never goes out. A monster in the lake has no dry stand point
// and is blacklisted, an item there is given up; a line that swims less
// than a breath to the far shore goes out as before.
func TestWaterClicks(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	shore, near, lake, far := Point{X: 3500, Y: 500}, Point{X: 3700, Y: 500}, Point{X: 5500, Y: 500}, Point{X: 6500, Y: 500}
	edge, wade, deep := Point{X: 4950, Y: 500}, Point{X: 5200, Y: 500}, Point{X: 5700, Y: 500}
	for _, tc := range []struct {
		name string
		from Point
		at   Point
		swim int32
		// attack and pickUp are whether the click goes out.
		attack, pickUp bool
		// lost is whether the target is given up: the monster
		// blacklisted, the item dropped from the queue.
		lost bool
	}{
		{name: "dry", from: shore, at: near, swim: 50, attack: true, pickUp: true},
		{name: "in the lake", from: shore, at: lake, swim: 50, lost: true},
		{name: "in the lake, cannot swim", from: shore, at: lake, swim: 0, lost: true},
		{name: "across the lake within a breath", from: shore, at: far, swim: 50, attack: true},
		{name: "across the lake, cannot swim", from: shore, at: far, swim: 0},
		{name: "across the lake past a breath", from: shore, at: far, swim: 20},
		{name: "off the shore", from: edge, at: wade, swim: 50, lost: true},
		{name: "off the shore, cannot swim", from: edge, at: wade, swim: 0, lost: true},
		{name: "swimming, deeper in", from: lake, at: deep, swim: 50, lost: true},
	} {
		t.Run("attack "+tc.name, func(t *testing.T) {
			b, _, _ := newNavBrain(t, n, Persona{BlacklistFor: time.Minute}, tc.from)
			b.world.Self.SwimSpeed = tc.swim
			b.world.Apply(NPCInfo{ObjectID: engageMob, NPCID: 20001, Attackable: true, Pos: tc.at}, t0)
			b.world.Target = engageMob
			now := t0.Add(time.Second)
			a := b.fight(engageMob, now)
			if attack := a.kind == actAttack; attack != tc.attack {
				t.Fatalf("fight = kind %v walk %v (%s), attack %v, want %v", a.kind, a.walk, b.walk.reason, attack, tc.attack)
			}
			if lost := now.Before(b.blacklist[engageMob]); tc.lost && !lost {
				t.Errorf("monster not blacklisted, want it given up")
			}
		})
		t.Run("pick-up "+tc.name, func(t *testing.T) {
			b, _, _ := newNavBrain(t, n, Persona{Loot: defaultLootPolicy()}, tc.from)
			b.world.Self.SwimSpeed = tc.swim
			delete(b.world.Objects, npcID)
			b.world.Ground = map[int32]GroundItem{engageItem: {ObjectID: engageItem, TemplateID: 57, Pos: tc.at, Count: 1}}
			b.loot.items = []int32{engageItem}
			a, ok := b.ruleLoot(t0.Add(time.Second))
			if pick := ok && a.kind == actPickup; pick != tc.pickUp {
				t.Fatalf("ruleLoot = kind %v walk %v ok %v (%s), pick-up %v, want %v", a.kind, a.walk, ok, b.walk.reason, pick, tc.pickUp)
			}
			if lost := len(b.loot.items) == 0; tc.lost && !lost {
				t.Errorf("item still queued, want it given up")
			}
		})
	}
}

// TestWaterPickUpSeaFloor is the pick-up on a hierarchy built without the
// lake, so its floor is ground of the shore's SCC: the SCC rule lets the
// walk out there, as it does on the owner's data for a wet cell whose
// membership the hierarchy cannot tell, and only the water check keeps the
// bot from being walked onto an item in the lake, or across it past a
// breath (#884).
func TestWaterPickUpSeaFloor(t *testing.T) {
	dry, err := buildTestNav(geotest.Scenes(), navWindow(0, 0, 1, 0))
	if err != nil {
		t.Fatal(err)
	}
	n := &Nav{Engine: dry.Engine, Hier: dry.Hier, Water: nav.NewWater([]nav.WaterBox{swimLake})}
	shore := Point{X: 3500, Y: 500}
	for _, tc := range []struct {
		name string
		item Point
		swim int32
		want bool
	}{
		{"dry", Point{X: 3700, Y: 500}, 50, true},
		{"off the shore", Point{X: 5200, Y: 500}, 50, false},
		{"in the lake", Point{X: 5500, Y: 500}, 50, false},
		{"across within a breath", Point{X: 6500, Y: 500}, 50, true},
		{"across past a breath", Point{X: 6500, Y: 500}, 20, false},
		{"across, cannot swim", Point{X: 6500, Y: 500}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, _ := newNavBrain(t, n, Persona{}, shore)
			b.world.Self.SwimSpeed = tc.swim
			if got := b.walker().pickUpOpen(shore, tc.item); got != tc.want {
				t.Errorf("pickUpOpen(%+v) = %v, want %v", tc.item, got, tc.want)
			}
		})
	}
}

// TestWaterChase is the second way in (#884): the attack went out on dry
// ground and the server chases the monster, which then steps into the lake
// or past a breath across it. The next decision while the bot still moves
// ends the chase: a walk to a dry stand point, or a move to where the bot
// stands with the monster given up; a monster still on dry ground is chased
// on with no packet.
func TestWaterChase(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	shore, near := Point{X: 3500, Y: 500}, Point{X: 3700, Y: 500}
	for _, tc := range []struct {
		name string
		to   Point
		swim int32
		// move is whether a move goes out; lost whether the monster is
		// blacklisted.
		move, lost bool
	}{
		{name: "dry", to: near, swim: 50},
		{name: "into the lake", to: Point{X: 5500, Y: 500}, swim: 50, move: true, lost: true},
		{name: "off the shore", to: Point{X: 5200, Y: 500}, swim: 50, move: true, lost: true},
		{name: "across the lake past a breath", to: Point{X: 6500, Y: 500}, swim: 20, move: true, lost: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, _, _ := newNavBrain(t, n, Persona{BlacklistFor: time.Minute}, shore)
			b.world.Self.SwimSpeed = tc.swim
			b.world.Apply(NPCInfo{ObjectID: engageMob, NPCID: 20001, Attackable: true, Pos: near}, t0)
			b.world.Target = engageMob
			if a := b.fight(engageMob, t0); a.kind != actAttack {
				t.Fatalf("first fight = kind %v, want the attack", a.kind)
			}
			b.engaged = engageMob
			b.world.Apply(MoveToLocation{ObjectID: b.world.Self.ObjectID, Origin: shore, Dest: Point{X: 3680, Y: 500}}, t0)
			b.world.Apply(StopMove{ObjectID: engageMob, Pos: tc.to}, t0)
			now := t0.Add(100 * time.Millisecond)
			if !b.world.Self.Moving(now) {
				t.Fatal("bot not moving, want it chasing")
			}
			a := b.fight(engageMob, now)
			if move := a.kind == actMove; move != tc.move || !tc.move && a.kind != 0 {
				t.Fatalf("chase fight = kind %v walk %v (%s), want move %v", a.kind, a.walk, b.walk.reason, tc.move)
			}
			if lost := now.Before(b.blacklist[engageMob]); lost != tc.lost {
				t.Errorf("blacklisted %v, want %v", lost, tc.lost)
			}
		})
	}
}

// TestWaterChaseStand is the chase ending in a walk to a dry stand point
// (#884): the monster stops just inside the lake, within melee reach of the
// shore. The walk replaces the attack (engaged drops with the move sent), so
// the decisions while its segment is in flight take the engageWalk path
// before the attack and send nothing: the segment is not stopped, and the
// monster is not given up.
func TestWaterChaseStand(t *testing.T) {
	n, err := buildTestNavWater(geotest.Scenes(), navWindow(0, 0, 1, 0), nav.NewWater([]nav.WaterBox{swimLake}))
	if err != nil {
		t.Fatal(err)
	}
	shore, near, wet := Point{X: 3500, Y: 500}, Point{X: 3700, Y: 500}, Point{X: 5010, Y: 500}
	b, _, _ := newNavBrain(t, n, Persona{BlacklistFor: time.Minute}, shore)
	b.world.Self.SwimSpeed = 50
	self := b.world.Self.ObjectID
	b.world.Apply(NPCInfo{ObjectID: engageMob, NPCID: 20001, Attackable: true, Pos: near}, t0)
	b.world.Target = engageMob
	a := b.fight(engageMob, t0)
	if sent, err := b.send(a, t0); a.kind != actAttack || !sent || err != nil {
		t.Fatalf("first fight = kind %v sent %v %v, want the attack sent", a.kind, sent, err)
	}
	// The server chases; the monster steps just into the lake.
	b.world.Apply(MoveToLocation{ObjectID: self, Origin: shore, Dest: Point{X: 3680, Y: 500}}, t0)
	b.world.Apply(StopMove{ObjectID: engageMob, Pos: wet}, t0)
	now := t0.Add(100 * time.Millisecond)
	a = b.fight(engageMob, now)
	if a.kind != actMove || b.engage.stand == (Point{}) || int(b.engage.stand.X) >= swimLake.X1 {
		t.Fatalf("chase fight = kind %v walk %v (%s), stand %+v, want the walk to a dry stand point", a.kind, a.walk, b.walk.reason, b.engage.stand)
	}
	if sent, err := b.send(a, now); !sent || err != nil {
		t.Fatalf("stand walk not sent: %v %v", sent, err)
	}
	if b.engaged != 0 {
		t.Fatalf("engaged %d after the stand walk, want the attack dropped", b.engaged)
	}
	pos := b.world.Self.Position(now)
	b.world.Apply(MoveToLocation{ObjectID: self, Origin: pos, Dest: b.engage.stand}, now)
	for _, d := range []time.Duration{100 * time.Millisecond, time.Second} {
		at := now.Add(d)
		if !b.world.Self.Moving(at) {
			t.Fatalf("bot not moving at +%v, want the stand walk in flight", d)
		}
		if a := b.fight(engageMob, at); a.kind != 0 {
			t.Fatalf("fight at +%v during the stand walk = kind %v walk %v (%s), want nothing", d, a.kind, a.walk, b.walk.reason)
		}
	}
	if now.Before(b.blacklist[engageMob]) {
		t.Error("monster blacklisted, want it fought from the stand point")
	}
}

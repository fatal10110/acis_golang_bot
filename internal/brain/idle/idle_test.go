package idle

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const selfID = int32(0x10000001)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer { panic("idle: a test sets no timer") }

// rig is an idle as the kernel builds it: a world at t0 with the bot standing
// at from, a walker on n (nil for no geodata), the one sit/stand toggle and
// the persona p, with the anchor where the bot stands.
type rig struct {
	w     *botclient.World
	p     *botclient.Persona
	n     *botclient.Nav
	stand *kit.SitStand
	i     *Idle
}

func newRig(t testing.TB, n *botclient.Nav, p botclient.Persona, from botclient.Point, hooks Hooks, withCombat bool) *rig {
	t.Helper()
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID, Name: "bot7"}, t0)
	w.Apply(botclient.UserInfo{ObjectID: selfID, Name: "bot7", RunSpeed: 100, WalkSpeed: 50, Running: true, HP: 100, MaxHP: 100}, t0)
	w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: from, Fast: true}, t0)
	if n != nil {
		w.SetGround(n.Engine)
		w.SetWater(n.Water)
	}
	r := &rig{w: w, p: &p, n: n, stand: &kit.SitStand{}}
	wk := r.walker()
	var c *combat.Combat
	if withCombat {
		c = combat.New(combat.Deps{World: w, Persona: r.p, Walker: wk, Stand: r.stand})
	}
	r.i = New(Deps{World: w, Persona: r.p, Rand: rand.New(rand.NewPCG(1, 2)), Walker: wk, Stand: r.stand, Combat: c, Hooks: hooks})
	r.i.Start(t0)
	return r
}

func (r *rig) walker() *walk.Walker {
	return walk.New(r.w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), r.n, walk.Hooks{Stand: r.stand.Action})
}

// TestDriftOpen draws idle drifts on the synthetic scenes (#617). Within its
// radius a bot strolls in the open: never under the bridge's deck (a roof over
// the ground) and never round the U's wall to the ground behind it, each drift
// one straight checked segment. A bot under a roof routes out to the open, and
// a bot beyond the radius back toward its centre.
func TestDriftOpen(t *testing.T) {
	n := testNav(t)
	// A roofed hut next to the pocket: a wall ring at columns 1650-1681 and
	// rows 270-301, a door gap at rows 284-287 of its west wall, a roof over
	// its floor.
	hutNav, err := buildTestNav(geotest.Scenes().
		Raise(1650, 270, 1681, 271, geotest.Wall).Raise(1650, 300, 1681, 301, geotest.Wall).
		Raise(1650, 270, 1651, 283, geotest.Wall).Raise(1650, 288, 1651, 301, geotest.Wall).
		Raise(1680, 270, 1681, 301, geotest.Wall).
		AddDeck(1652, 272, 1679, 299, geotest.Deck), navWindow(6, 1, 6, 1))
	if err != nil {
		t.Fatal(err)
	}
	hut := geotest.Point{CellX: 1675, CellY: 295, Z: geotest.Ground}
	deckX0, deckX1 := int32(geotest.CellWorldX(1290)-8), int32(geotest.CellWorldX(1330)+7)
	deckY0, deckY1 := int32(geotest.CellWorldY(286)-8), int32(geotest.CellWorldY(289)+7)
	behindU := int32(geotest.CellWorldX(543) + 7)
	tests := []struct {
		name   string
		nav    *botclient.Nav
		from   botclient.Point
		anchor botclient.Point
		radius int32
		// straight: every drift is one segment the walker's check passes.
		straight bool
		// covered: from is under a roof.
		covered bool
		ok      func(dest botclient.Point) bool
	}{
		{
			name: "deck overhead", from: scenePoint(geotest.BridgeWestGround, 18, -7), radius: 160, straight: true,
			ok: func(d botclient.Point) bool { return d.X < deckX0 || d.X > deckX1 || d.Y < deckY0 || d.Y > deckY1 },
		},
		{
			name: "wall between", from: scenePoint(geotest.UInside, 0, 0), radius: 400, straight: true,
			ok: func(d botclient.Point) bool { return d.X <= behindU },
		},
		{
			// The far corner, no straight segment out through the door: the
			// drift routes out to the open.
			name: "under a roof", nav: hutNav, from: scenePoint(hut, 0, 0), radius: 400, covered: true,
			ok: func(botclient.Point) bool { return true },
		},
		{
			name: "beyond the radius", from: scenePoint(geotest.UInside, 0, 0), anchor: scenePoint(geotest.UBehind, 0, 0), radius: 64,
			ok: func(d botclient.Point) bool {
				c := scenePoint(geotest.UBehind, 0, 0)
				r := int64(64 + walk.Slop)
				return horizontal2(d, c) <= r*r
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tn := tc.nav
			if tn == nil {
				tn = n
			}
			r := newRig(t, tn, botclient.Persona{IdleChance: 1, IdleRadius: tc.radius}, tc.from, Hooks{}, false)
			if tc.anchor != (botclient.Point{}) {
				r.i.Warped(facts.OwnWarp{Pos: tc.anchor, Fast: true})
			}
			w := r.i.walker
			if got := w.Open(tc.from); got == tc.covered {
				t.Fatalf("from %+v: open %v, want %v", tc.from, got, !tc.covered)
			}
			var drifts int
			for k := range 200 {
				dest, ok := r.i.Drift(tc.from, float64(k))
				if !ok {
					continue
				}
				drifts++
				if !tc.ok(dest) {
					t.Fatalf("drift %d to %+v", k, dest)
				}
				if !w.Open(dest) {
					t.Fatalf("drift %d to %+v, under a layer over the ground", k, dest)
				}
				if tc.straight && !w.SegmentOK(tc.from, dest) {
					t.Fatalf("drift %d to %+v, not one straight segment from %+v", k, dest, tc.from)
				}
			}
			if drifts < 20 {
				t.Errorf("%d drifts in 200 draws, want about half", drifts)
			}
		})
	}
}

// TestDriftInSCC draws idle drifts by a ledge: each walks to a point of the
// bot's SCC, never up onto the plateau it cannot climb.
func TestDriftInSCC(t *testing.T) {
	n := testNav(t)
	from := scenePoint(geotest.LedgeLow, 0, 0)
	r := newRig(t, n, botclient.Persona{IdleChance: 1, IdleRadius: 400}, from, Hooks{}, false)
	var drifts int
	for k := range 60 {
		dest, ok := r.i.Drift(from, float64(k))
		if !ok {
			continue
		}
		drifts++
		if r.i.walker.InSCC(from, dest) != dest || dest.Z != geotest.Ground {
			t.Fatalf("drift %d to %+v, want ground of the bot's SCC", k, dest)
		}
	}
	if drifts < 10 {
		t.Errorf("%d drifts in 60 draws, want about half", drifts)
	}
}

// TestDriftCenter: the drift stays within the radius of the anchor (the start's,
// then the bot's own teleport's), or of the town the hook gives while a bot
// lives in town, and the anchor when it gives none.
func TestDriftCenter(t *testing.T) {
	start := botclient.Point{X: 1000, Y: 1000}
	landed := botclient.Point{X: -5000, Y: 3000}
	town := botclient.Point{X: 20000, Y: -20000}
	const radius = 200
	for _, tt := range []struct {
		name  string
		hooks Hooks
		warp  *botclient.Point
		spot  *botclient.Point
		want  botclient.Point
	}{
		{name: "the start", want: start},
		{name: "at a spot", spot: &landed, want: landed},
		{name: "after a teleport", warp: &landed, want: landed},
		{name: "a town", hooks: Hooks{Town: func(botclient.Point) (botclient.Point, bool) { return town, true }}, want: town},
		{name: "no town found", hooks: Hooks{Town: func(botclient.Point) (botclient.Point, bool) { return botclient.Point{}, false }}, want: start},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, botclient.Persona{IdleChance: 1, IdleRadius: radius}, start, tt.hooks, false)
			if tt.warp != nil {
				r.i.Warped(facts.OwnWarp{Pos: *tt.warp})
			}
			if tt.spot != nil {
				r.i.Anchor(*tt.spot)
			}
			for k := range 50 {
				to, ok := r.i.Drift(start, float64(k))
				if !ok {
					t.Fatalf("no drift on open ground")
				}
				if d := horizontal2(to, tt.want); d > radius*radius+radius {
					t.Fatalf("drift to %+v, %d from the centre %+v", to, d, tt.want)
				}
			}
		})
	}
}

// TestRule: an idle bot with a chance of one strolls, emotes or sits, never
// turns without combat, and stands up when sitting; with no chance, or in a
// fight, it does nothing.
func TestRule(t *testing.T) {
	start := botclient.Point{X: 1000, Y: 1000}
	n := testNav(t)
	open := scenePoint(geotest.UInside, 0, 0)
	t.Run("a mix of moves", func(t *testing.T) {
		r := newRig(t, n, botclient.Persona{IdleChance: 1, IdleRadius: 250, Emotes: []int32{2}}, open, Hooks{}, false)
		kinds := map[botclient.ActionKind]int{}
		for k := range 300 {
			// A fresh walker per draw: the drift under way is its own case.
			r.i.walker = r.walker()
			a, ok := r.i.Rule(at(time.Duration(k) * time.Second))
			if !ok {
				t.Fatalf("draw %d did not match with a chance of one", k)
			}
			kinds[a.Kind()]++
			switch a.Kind() {
			case botclient.ActEmote:
				if want := botwire.EncodeRequestSocialAction(2); string(a.Payload()) != string(want) {
					t.Fatalf("emote payload %x, want %x", a.Payload(), want)
				}
			case botclient.ActMove, botclient.ActSitStand, botclient.ActHold:
			default:
				t.Fatalf("kind %d", a.Kind())
			}
		}
		for _, k := range []botclient.ActionKind{botclient.ActMove, botclient.ActEmote, botclient.ActSitStand, botclient.ActHold} {
			if kinds[k] == 0 {
				t.Errorf("no action of kind %d in 300 draws: %v", k, kinds)
			}
		}
	})
	t.Run("a turn steps through combat", func(t *testing.T) {
		r := newRig(t, n, botclient.Persona{IdleChance: 1, IdleRadius: 250}, open, Hooks{}, true)
		holds := 0
		for k := range 300 {
			r.i.walker = r.walker()
			if a, _ := r.i.Rule(at(time.Duration(k) * time.Second)); a.Kind() == botclient.ActHold {
				holds++
			}
		}
		if holds != 0 {
			t.Errorf("%d draws sent nothing on open ground, want a step for each turn", holds)
		}
	})
	t.Run("no emotes", func(t *testing.T) {
		r := newRig(t, nil, botclient.Persona{IdleChance: 1, IdleRadius: 250}, start, Hooks{}, false)
		for k := range 200 {
			r.i.walker = r.walker()
			if a, _ := r.i.Rule(at(time.Duration(k) * time.Second)); a.Kind() == botclient.ActEmote {
				t.Fatal("an emote with none to play")
			}
		}
	})
	t.Run("stands up", func(t *testing.T) {
		r := newRig(t, nil, botclient.Persona{IdleChance: 1, IdleRadius: 250}, start, Hooks{}, false)
		r.w.Self.Sitting = true
		if a, ok := r.i.Rule(t0); !ok || a.Kind() != botclient.ActSitStand {
			t.Errorf("Rule sitting = %d %t, want the toggle", a.Kind(), ok)
		}
		r.stand.Sent(t0)
		if a, ok := r.i.Rule(at(time.Second)); !ok || a.Kind() != botclient.ActHold {
			t.Errorf("Rule while the toggle settles = %d %t, want it matched and holding", a.Kind(), ok)
		}
	})
	t.Run("no chance", func(t *testing.T) {
		r := newRig(t, nil, botclient.Persona{}, start, Hooks{}, false)
		for k := range 50 {
			if _, ok := r.i.Rule(at(time.Duration(k) * time.Second)); ok {
				t.Fatal("matched with no chance")
			}
		}
	})
	t.Run("in a fight", func(t *testing.T) {
		r := newRig(t, nil, botclient.Persona{IdleChance: 1, IdleRadius: 250}, start, Hooks{}, false)
		r.w.Self.InCombat = true
		if _, ok := r.i.Rule(t0); ok {
			t.Error("matched in a fight")
		}
	})
	t.Run("the drift under way goes on", func(t *testing.T) {
		r := newRig(t, n, botclient.Persona{IdleChance: 1, IdleRadius: 250}, open, Hooks{}, false)
		var started bool
		for range 50 {
			r.i.walker = r.walker()
			if a, ok := r.i.Rule(t0); ok && a.Kind() == botclient.ActMove {
				started = true
				break
			}
		}
		if !started {
			t.Fatal("no drift started in 50 draws")
		}
		// With a chance of zero only the drift under way can match: its
		// segment is not done a moment later.
		r.p.IdleChance = 0
		if _, ok := r.i.Rule(at(time.Millisecond)); !ok {
			t.Error("the drift under way did not go on")
		}
		r.i.walker = r.walker()
		if _, ok := r.i.Rule(at(time.Millisecond)); ok {
			t.Error("a fresh walker matched with no chance")
		}
	})
}

// TestNilReceivers calls each exported method on a nil receiver: it answers as
// an idle that is off.
func TestNilReceivers(t *testing.T) {
	var i *Idle
	if a, ok := i.Rule(t0); ok || a.Kind() != botclient.ActHold {
		t.Errorf("a nil Idle matched: %v %t", a.Kind(), ok)
	}
	if to, ok := i.Drift(botclient.Point{}, 0); ok || to != (botclient.Point{}) {
		t.Errorf("a nil Idle drifted to %+v", to)
	}
	if i.Hooks() != nil {
		t.Error("a nil Idle has hooks")
	}
	i.Start(t0)
	i.Warped(facts.OwnWarp{})
	i.Anchor(botclient.Point{})
}

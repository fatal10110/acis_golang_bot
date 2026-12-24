package newbie

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// TestStart holds when a visit is due and which guide it is at: the persona's
// window and the level asked at, then the nearest guide in sight, which beats
// any spawn, else the nearest spawn within reach. It ports startNewbie's loop,
// which has none of the gates a party puts on errand.Visitor.Pick.
func TestStart(t *testing.T) {
	type sight struct{ obj, npc, x int32 }
	tests := []struct {
		name     string
		level    int32
		sight    []sight
		spawns   map[int32]Point
		setup    func(r *rig)
		wantNPC  int32
		wantNone bool
	}{
		{name: "below the window", level: 7, sight: []sight{{objA, guideA, 100}}, wantNone: true},
		{name: "above the window", level: 25, sight: []sight{{objA, guideA, 100}}, wantNone: true},
		{name: "first level of the window", level: 8, sight: []sight{{objA, guideA, 100}}, wantNPC: guideA},
		{name: "last level of the window", level: 24, sight: []sight{{objA, guideA, 100}}, wantNPC: guideA},
		{
			name: "MaxLevel 0 never asks", level: 10, sight: []sight{{objA, guideA, 100}}, wantNone: true,
			setup: func(r *rig) { r.n.d.Persona.Newbie.MaxLevel = 0 },
		},
		{
			name: "asked at this level", level: 10, sight: []sight{{objA, guideA, 100}}, wantNone: true,
			setup: func(r *rig) { r.n.doneLevel = 10 },
		},
		{
			name: "asked at another level", level: 10, sight: []sight{{objA, guideA, 100}}, wantNPC: guideA,
			setup: func(r *rig) { r.n.doneLevel = 9 },
		},
		{name: "the nearest guide in sight", level: 10, sight: []sight{{objA, guideA, 200}, {objB, guideB, 100}}, wantNPC: guideB},
		{
			name: "a shunned guide is left alone", level: 10, sight: []sight{{objA, guideA, 100}, {objB, guideB, 200}}, wantNPC: guideB,
			setup: func(r *rig) { r.n.shunned.Set(guideA, t0.Add(time.Minute)) },
		},
		{
			name: "every guide shunned", level: 10, sight: []sight{{objA, guideA, 100}, {objB, guideB, 200}}, wantNone: true,
			setup: func(r *rig) {
				r.n.shunned.Set(guideA, t0.Add(time.Minute))
				r.n.shunned.Set(guideB, t0.Add(time.Minute))
			},
		},
		{
			name: "a shun that ran out", level: 10, sight: []sight{{objA, guideA, 100}}, wantNPC: guideA,
			setup: func(r *rig) { r.n.shunned.Set(guideA, t0) },
		},
		{name: "a villager is no guide", level: 10, sight: []sight{{objA, villag, 100}}, wantNone: true},
		{
			name: "a guide in sight beats a nearer spawn", level: 10, sight: []sight{{objA, guideA, 2000}},
			spawns: map[int32]Point{guideB: {X: 100}}, wantNPC: guideA,
		},
		{name: "the nearest spawn within reach", level: 10, spawns: map[int32]Point{guideA: {X: 2000}, guideB: {X: 1000}}, wantNPC: guideB},
		{name: "a spawn beyond reach", level: 10, spawns: map[int32]Point{guideA: {X: 4000}}, wantNone: true},
		{name: "a villager's spawn", level: 10, spawns: map[int32]Point{villag: {X: 100}}, wantNone: true},
		{name: "no travel map", level: 10, wantNone: true},
		{
			name: "a member of a party walks out of sight all the same", level: 10, spawns: map[int32]Point{guideA: {X: 2000}}, wantNPC: guideA,
			setup: func(r *rig) { r.world.Party.LeaderID = selfID + 1 },
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var travel *botclient.TravelMap
			if tc.spawns != nil {
				travel = spawnMap(tc.spawns)
			}
			r := newRig(t, tc.level, travel)
			for _, s := range tc.sight {
				r.guideAt(s.obj, s.npc, s.x)
			}
			if tc.setup != nil {
				tc.setup(r)
			}
			started := r.n.start(t0)
			if started != !tc.wantNone || r.n.Active() != started {
				t.Fatalf("start = %v, active %v, want a visit %v", started, r.n.Active(), !tc.wantNone)
			}
			if got := r.n.v.NPCID(); got != tc.wantNPC {
				t.Errorf("visit to %d, want %d", got, tc.wantNPC)
			}
		})
	}
}

// TestRule plays one visit: the click, the talk, the buff link on the page, and
// the level it is not asked again at.
func TestRule(t *testing.T) {
	r := newRig(t, 8, nil)
	r.guideAt(objA, guideA, 100)
	a, ok := r.rule(t0)
	if !ok || a.Kind() != botclient.ActSelect || a.Object() != objA {
		t.Fatalf("first frame = %v of %d, %v, want a selection of the guide", a.Kind(), a.Object(), ok)
	}
	r.world.Apply(botclient.MyTargetSelected{ObjectID: objA}, t0)
	if a, ok = r.rule(t0); !ok || a.Kind() != botclient.ActTalk || a.Object() != objA {
		t.Fatalf("second frame = %v of %d, %v, want a talk to the guide", a.Kind(), a.Object(), ok)
	}
	if a, ok = r.rule(t0.Add(time.Second)); !ok || a.Kind() != 0 {
		t.Fatalf("while the page is awaited: %v %v, want a held decision with no frame", a.Kind(), ok)
	}
	// Another NPC's page opens nothing.
	r.n.Page(page(objB, true), t0)
	if r.n.v.Opened() {
		t.Fatal("another NPC's page opened the visit")
	}
	r.world.Apply(page(objA, true), t0)
	r.n.Page(page(objA, true), t0)
	a, ok = r.rule(t0.Add(2 * time.Second))
	if !ok || a.Kind() != botclient.ActBypass || a.Object() != objA || string(a.Payload()) == "" {
		t.Fatalf("on the page: %v of %d, %v, want the buff bypass to the guide", a.Kind(), a.Object(), ok)
	}
	if r.n.Active() || r.n.doneLevel != 8 {
		t.Errorf("after the buff link: active %v, doneLevel %d, want the visit over for level 8", r.n.Active(), r.n.doneLevel)
	}
	if a, ok = r.rule(t0.Add(time.Hour)); ok {
		t.Errorf("asked again at the same level: %v", a.Kind())
	}
	r.world.Self.Level = 9
	if a, ok = r.rule(t0.Add(time.Hour)); !ok || a.Kind() != botclient.ActTalk {
		t.Errorf("next level: %v %v, want the guide talked to at once (still targeted)", a.Kind(), ok)
	}
}

// TestRuleGivesUp holds the two ways a visit ends without the buff: a page with
// no buff link, and a guide that is not at its spawn. Each shuns the guide for
// the errand's shun time and records the give-up.
func TestRuleGivesUp(t *testing.T) {
	t.Run("a page with no buff link", func(t *testing.T) {
		r := newRig(t, 8, nil)
		r.guideAt(objA, guideA, 100)
		r.rule(t0)
		r.world.Apply(botclient.MyTargetSelected{ObjectID: objA}, t0)
		r.rule(t0)
		r.world.Apply(page(objA, false), t0)
		r.n.Page(page(objA, false), t0)
		at := t0.Add(2 * time.Second)
		if a, ok := r.rule(at); ok || a.Kind() != 0 {
			t.Fatalf("on a page with no link: %v %v, want no frame", a.Kind(), ok)
		}
		if r.n.Active() || !r.n.shunned.Held(guideA, at.Add(errand.ShunFor-time.Second)) || r.n.shunned.Held(guideA, at.Add(errand.ShunFor)) {
			t.Errorf("active %v, held %v: want the visit over and the guide shunned for %v", r.n.Active(), r.n.shunned, errand.ShunFor)
		}
		if _, ok := r.rule(at.Add(time.Minute)); ok {
			t.Error("a shunned guide was visited")
		}
		if _, ok := r.rule(at.Add(errand.ShunFor)); !ok {
			t.Error("the guide was left alone after the shun ran out")
		}
	})
	t.Run("not at its spawn", func(t *testing.T) {
		r := newRig(t, 8, spawnMap(map[int32]Point{guideA: {X: 2000}}))
		// The bot is at the spawn, long after it appeared, and no guide is in sight.
		r.world.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 2000}, Fast: true}, t0)
		at := t0.Add(time.Minute)
		if a, ok := r.rule(at); ok || a.Kind() != 0 {
			t.Fatalf("at an empty spawn: %v %v, want no frame", a.Kind(), ok)
		}
		if r.n.Active() || !r.n.shunned.Held(guideA, at) {
			t.Errorf("active %v: want the visit over and the guide shunned", r.n.Active())
		}
	})
}

// TestHoldsInCombat holds that a bot in combat has no rule and no visit starts.
func TestHoldsInCombat(t *testing.T) {
	r := newRig(t, 8, nil)
	r.guideAt(objA, guideA, 100)
	r.world.Self.InCombat = true
	if a, ok := r.rule(t0); ok || a.Kind() != 0 || r.n.Active() {
		t.Fatalf("in combat: %v %v active %v, want no rule and no visit", a.Kind(), ok, r.n.Active())
	}
}

// TestSent holds the sent hook: a bypass to another object does not end the
// visit, a packet with no visit does nothing, and the level asked at is the
// level at the send.
func TestSent(t *testing.T) {
	r := newRig(t, 8, nil)
	r.n.Sent(errand.BypassTo(objA, "x"), t0)
	if r.n.doneLevel != 0 {
		t.Fatal("a bypass with no visit recorded a level")
	}
	r.guideAt(objA, guideA, 100)
	r.rule(t0)
	if !r.n.Active() || r.n.v.Obj() != objA {
		t.Fatal("no visit under way")
	}
	r.n.Sent(errand.BypassTo(objB, "x"), t0)
	if !r.n.Active() {
		t.Error("a bypass to another object ended the visit")
	}
	r.world.Self.Level = 9
	r.n.Sent(errand.BypassTo(objA, supportMagicBypass), t0)
	if r.n.Active() || r.n.doneLevel != 9 {
		t.Errorf("after the buff link: active %v, doneLevel %d, want it over, 9", r.n.Active(), r.n.doneLevel)
	}
}

// TestErrand holds the visit as an errand: named newbie, a town errand while it
// runs (#1519), its visit while it runs, and Drop, which ends it with no shun and
// keeps the level.
func TestErrand(t *testing.T) {
	r := newRig(t, 8, nil)
	e := r.n.Errand()
	if e.Name() != "newbie" || e.Town() || e.Active() || len(e.Visits()) != 0 {
		t.Fatalf("no visit: %q town %v active %v visits %d", e.Name(), e.Town(), e.Active(), len(e.Visits()))
	}
	e.Drop()
	r.guideAt(objA, guideA, 100)
	r.rule(t0)
	if !e.Active() || len(e.Visits()) != 1 || e.Visits()[0].NPCID() != guideA {
		t.Fatalf("a visit: active %v visits %d", e.Active(), len(e.Visits()))
	}
	if f := errand.Fact([]errand.Errand{e}); !f.Active || f.Name != "newbie" || !f.Town || len(f.Visits) != 1 {
		t.Errorf("fact %+v, want the visit counted as a town errand", f)
	}
	if !errand.RunsBelow(e) {
		t.Error("the visit's rule runs below follow, and the errand says so")
	}
	r.n.doneLevel = 5
	e.Drop()
	if e.Active() || r.n.Active() || r.n.doneLevel != 5 || r.n.shunned.Held(guideA, t0) {
		t.Errorf("after Drop: active %v, doneLevel %d, shunned %v, want it over, kept, none", r.n.Active(), r.n.doneLevel, r.n.shunned.Held(guideA, t0))
	}
}

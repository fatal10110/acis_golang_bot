package farming

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestRule checks the farm errand at the spot: attackers before fresh targets,
// the selected target attacked, the nearest fresh target otherwise, and a
// monster another player fights taken all the same (kill stealing is allowed,
// #138).
func TestRule(t *testing.T) {
	now := at(time.Minute)
	tests := []struct {
		name   string
		setup  func(r *rig)
		want   botclient.ActionKind
		wantID int32
		wantOK bool
	}{
		{name: "nearest fresh monster", want: botclient.ActSelect, wantID: mobA, wantOK: true},
		{
			name:  "another player's monster: the nearest all the same",
			setup: func(r *rig) { r.outsiderFights(mobA, now.Add(-time.Second)) },
			want:  botclient.ActSelect, wantID: mobA, wantOK: true,
		},
		{
			name:  "an attacker before fresh targets",
			setup: func(r *rig) { r.hit(mobB, now) },
			want:  botclient.ActSelect, wantID: mobB, wantOK: true,
		},
		{
			name:  "selected target attacked",
			setup: func(r *rig) { r.w.Target = mobB },
			want:  botclient.ActAttack, wantID: mobB, wantOK: true,
		},
		{
			name:  "selected target another player fights: attacked",
			setup: func(r *rig) { r.w.Target = mobA; r.outsiderFights(mobA, now.Add(-time.Second)) },
			want:  botclient.ActAttack, wantID: mobA, wantOK: true,
		},
		{
			name: "beyond the leash: none",
			setup: func(r *rig) {
				delete(r.w.Objects, mobA)
				delete(r.w.Objects, mobB)
				r.w.Apply(botclient.NPCInfo{ObjectID: far, NPCID: 20003, Attackable: true, Pos: Point{X: 1600}}, now)
			},
		},
		{
			name: "a flagged player's summon is no farm target",
			setup: func(r *rig) {
				delete(r.w.Objects, mobA)
				delete(r.w.Objects, mobB)
				r.w.Apply(botclient.NPCInfo{ObjectID: far, NPCID: 12077, Attackable: true, Summon: true, Pos: Point{X: 200}}, now)
			},
		},
		{
			name:  "sitting stands up first",
			setup: func(r *rig) { r.w.Self.Sitting = true },
			want:  botclient.ActSitStand, wantOK: true,
		},
		{name: "in combat: the fight rule's", setup: func(r *rig) { r.w.Self.InCombat = true }},
		{name: "not at the spot yet", setup: func(r *rig) { r.place.farm.Arrived = false }},
		{name: "no spot held", setup: func(r *rig) { r.place.farm.Held = false }},
		{name: "farming beside a spot", setup: func(r *rig) { r.place.farm.Held, r.place.farm.Beside = false, true }, want: botclient.ActSelect, wantID: mobA, wantOK: true},
		{name: "combat off", setup: func(r *rig) { r.c = nil; r.rebuild() }},
		{name: "spots off", setup: func(r *rig) { r.place.farm = spotsOff().Farm() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			if tt.setup != nil {
				tt.setup(r)
			}
			a, ok := r.f.Rule(now)
			if ok != tt.wantOK || (ok && a.Kind() != tt.want) {
				t.Fatalf("Rule = %v (%d), want %v (%d)", ok, a.Kind(), tt.wantOK, tt.want)
			}
			if a.Object() != tt.wantID {
				t.Fatalf("action on %#x, want %#x", a.Object(), tt.wantID)
			}
		})
	}
}

// TestTargetTerritory: a monster past the leash is a farm target inside the
// spot's territory and its height band, and none outside it.
func TestTargetTerritory(t *testing.T) {
	now := at(time.Minute)
	square := &datapack.Territory{MinZ: -100, MaxZ: 100, Nodes: []datapack.Point{{X: -3000, Y: -3000}, {X: 3000, Y: -3000}, {X: 3000, Y: 3000}, {X: -3000, Y: 3000}}}
	for _, tt := range []struct {
		name      string
		territory *datapack.Territory
		z         int32
		want      int32
	}{
		{"inside the territory", square, 0, far},
		{"above its height band", square, 500, 0},
		{"no territory: the leash holds", nil, 0, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.place.spot.Territory = tt.territory
			delete(r.w.Objects, mobA)
			delete(r.w.Objects, mobB)
			r.w.Apply(botclient.NPCInfo{ObjectID: far, NPCID: 20003, Attackable: true, Pos: Point{X: 2500, Z: tt.z}}, now)
			if got := r.f.Target(now); got != tt.want {
				t.Fatalf("Target = %#x, want %#x", got, tt.want)
			}
		})
	}
}

// TestTargetTies: two monsters at one distance, the lower id; the spot
// without a registry entry gives no target.
func TestTargetTies(t *testing.T) {
	r := newRig(t)
	now := at(time.Minute)
	delete(r.w.Objects, mobA)
	delete(r.w.Objects, mobB)
	r.w.Apply(botclient.NPCInfo{ObjectID: mobB, NPCID: npcB, Attackable: true, Pos: Point{X: 300}}, now)
	r.w.Apply(botclient.NPCInfo{ObjectID: mobA, NPCID: npcA, Attackable: true, Pos: Point{Y: 300}}, now)
	if got := r.f.Target(now); got != mobA {
		t.Errorf("Target = %#x, want the lower id %#x", got, mobA)
	}
	r.place.spot = nil
	if got := r.f.Target(now); got != 0 {
		t.Errorf("Target with no spot = %#x, want none", got)
	}
}

// TestGathering: a leader waiting for a bot member behind picks no new target,
// and its wait is no idle stretch; a target it has selected is still attacked.
func TestGathering(t *testing.T) {
	r := newRig(t)
	r.gathering = true
	if got := r.f.Target(at(time.Minute)); got != 0 {
		t.Fatalf("Target while gathering = %#x, want none", got)
	}
	r.f.idleSince = at(time.Second)
	if a, ok := r.f.Rule(at(time.Minute)); ok || a.Kind() != botclient.ActHold {
		t.Fatalf("Rule while gathering = %v %v, want no match", a.Kind(), ok)
	}
	if !r.f.idleSince.IsZero() {
		t.Error("the wait of a gathering leader counts as idle")
	}
	r.w.Target = mobB
	if got := r.f.Target(at(time.Minute)); got != mobB {
		t.Errorf("Target while gathering with its own = %#x, want %#x", got, mobB)
	}
}

// TestIdleOut: no farm target for Persona.Spots.Idle moves the bot on, avoiding
// the spot for AvoidFor, with the turn held; a pause longer than idleGap starts
// the stretch again, a farm target ends it, and no Idle never moves on.
func TestIdleOut(t *testing.T) {
	empty := func(r *rig) {
		delete(r.w.Objects, mobA)
		delete(r.w.Objects, mobB)
	}
	t.Run("moves on after Idle", func(t *testing.T) {
		r := newRig(t)
		empty(r)
		for _, d := range []time.Duration{0, 20 * time.Second, 40 * time.Second, 59 * time.Second} {
			if a, ok := r.f.Rule(at(d)); ok || a.Kind() != botclient.ActHold {
				t.Fatalf("Rule at %v = %v, want no match", d, ok)
			}
		}
		if len(r.place.moved) != 0 {
			t.Fatalf("moved on early: %v", r.place.moved)
		}
		a, ok := r.f.Rule(at(time.Minute))
		if !ok || a.Kind() != botclient.ActHold || len(r.place.moved) != 1 || r.place.moved[0] != 10*time.Minute {
			t.Fatalf("Rule after Idle = %v %v, moved %v, want the turn held and the spot avoided for AvoidFor", a.Kind(), ok, r.place.moved)
		}
	})
	t.Run("a long pause starts over", func(t *testing.T) {
		r := newRig(t)
		empty(r)
		r.f.Rule(at(0))
		r.f.Rule(at(10 * time.Second))
		if _, ok := r.f.Rule(at(10*time.Second + idleGap + time.Second)); ok || len(r.place.moved) != 0 {
			t.Fatal("moved on across a pause that held the turn")
		}
		if r.f.idleSince != at(10*time.Second+idleGap+time.Second) {
			t.Errorf("the stretch began at %v, want the decision after the pause", r.f.idleSince)
		}
	})
	t.Run("a farm target ends the stretch", func(t *testing.T) {
		r := newRig(t)
		r.f.idleSince, r.f.idleSeen = at(0), at(time.Second)
		if _, ok := r.f.Rule(at(2 * time.Second)); !ok || !r.f.idleSince.IsZero() {
			t.Fatalf("a farm target left the idle stretch at %v", r.f.idleSince)
		}
	})
	t.Run("no Idle: never", func(t *testing.T) {
		r := newRig(t)
		empty(r)
		r.persona.Spots.Idle = 0
		for _, d := range []time.Duration{0, 10 * time.Minute, time.Hour} {
			r.f.Rule(at(d))
		}
		if len(r.place.moved) != 0 {
			t.Fatalf("moved on with no Idle: %v", r.place.moved)
		}
	})
}

// TestLeftArrived: Left forgets the stretch and its last decision, Arrived only
// the stretch (the present brain's leaveSpot and arrival).
func TestLeftArrived(t *testing.T) {
	r := newRig(t)
	r.f.idleSince, r.f.idleSeen = at(time.Second), at(2*time.Second)
	r.f.Arrived()
	if !r.f.idleSince.IsZero() || r.f.idleSeen != at(2*time.Second) {
		t.Errorf("after Arrived: since %v seen %v, want only the stretch cleared", r.f.idleSince, r.f.idleSeen)
	}
	r.f.idleSince = at(time.Second)
	r.f.Left()
	if !r.f.idleSince.IsZero() || !r.f.idleSeen.IsZero() {
		t.Errorf("after Left: since %v seen %v, want both cleared", r.f.idleSince, r.f.idleSeen)
	}
}

// TestDuelHoldsTheTurn: from a challenge until idle no monster fight starts: the
// rule holds the turn and picks no target.
func TestDuelHoldsTheTurn(t *testing.T) {
	r := newRig(t)
	r.p.Keep(botclient.ExDuelAskStart{Requester: "other"}, at(time.Second))
	if r.p.Duel(at(time.Second)).Phase == 0 {
		t.Fatal("the challenge opens no duel in this pvp")
	}
	if a, ok := r.f.Rule(at(2 * time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Fatalf("Rule in a duel = %v %v, want the turn held", a.Kind(), ok)
	}
}

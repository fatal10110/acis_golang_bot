package botclient

import (
	"bytes"
	"testing"
	"time"
)

// TestWorldServitorWalk applies the servitor's walks, plain MoveToLocations
// (move/controller.go MaybeStartFriendlyFollow, #959), to a world with the
// bot at the origin and a monster it selected at X 600: a walk to the bot
// is the follow and drops the target, one to the bot's target nearer it
// than the bot is the chase and takes it, any other keeps it; events in,
// the servitor's target, swing and place out.
func TestWorldServitorWalk(t *testing.T) {
	walk := func(dest Point) MoveToLocation {
		return MoveToLocation{ObjectID: ownServitor, Origin: Point{X: 100}, Dest: dest}
	}
	strike := Attack{AttackerID: ownServitor, Pos: Point{X: 560}, Hits: []AttackHit{{TargetID: npcID, Damage: 80}}}
	tests := []struct {
		name           string
		target         int32 // the bot's selection
		events         []Event
		wantTarget     int32
		wantStruck     int32
		wantAt2s, want Point // its place at t0+2s and once the walk ends
	}{
		{
			name: "the chase to the bot's target takes it", target: npcID,
			events: []Event{walk(Point{X: 600})}, wantTarget: npcID,
			wantAt2s: Point{X: 300}, want: Point{X: 600},
		},
		{
			name: "the chase to the target it swung at keeps the swing", target: npcID,
			events: []Event{strike, walk(Point{X: 600})}, wantTarget: npcID, wantStruck: npcID,
			wantAt2s: Point{X: 300}, want: Point{X: 600},
		},
		{
			name: "the walk back to the bot drops a target lost with no Die", target: npcID,
			events:   []Event{strike, walk(Point{X: -40})},
			wantAt2s: Point{X: -40}, want: Point{X: -40},
		},
		{
			name: "the follow onto the bot's walk drops the target", target: npcID,
			events: []Event{
				strike,
				MoveToLocation{ObjectID: selfID, Origin: Point{}, Dest: Point{X: -900}},
				walk(Point{X: -300}),
			},
			wantAt2s: Point{X: -100}, want: Point{X: -300},
		},
		{
			name: "a walk to the target next to the bot, nearer the target, is the chase", target: npcID,
			events: []Event{
				NPCInfo{ObjectID: npcID, NPCID: 20001, Attackable: true, Pos: Point{X: 40}},
				walk(Point{X: 40}),
			},
			wantTarget: npcID, wantAt2s: Point{X: 40}, want: Point{X: 40},
		},
		{
			name: "a walk to the bot next to the target, nearer the bot, is the follow", target: npcID,
			events: []Event{
				NPCInfo{ObjectID: npcID, NPCID: 20001, Attackable: true, Pos: Point{X: 40}},
				strike,
				walk(Point{X: 5}),
			},
			wantAt2s: Point{X: 5}, want: Point{X: 5},
		},
		{
			name: "a walk elsewhere keeps the target", target: npcID,
			events: []Event{strike, walk(Point{X: 100, Y: 500})}, wantTarget: npcID, wantStruck: npcID,
			wantAt2s: Point{X: 100, Y: 200}, want: Point{X: 100, Y: 500},
		},
		{
			name:     "a walk to an unselected monster takes nothing",
			events:   []Event{walk(Point{X: 600})},
			wantAt2s: Point{X: 300}, want: Point{X: 600},
		},
		{
			name: "a PetStatusUpdate on the way carries the walk on from its place", target: npcID,
			events: []Event{
				walk(Point{X: 600}),
				PetStatusUpdate{SummonType: SummonServitor, ObjectID: ownServitor, Pos: Point{X: 120}, Level: 40},
			},
			wantTarget: npcID, wantAt2s: Point{X: 320}, want: Point{X: 600},
		},
		{
			name: "its swing stops the walk", target: npcID,
			events:     []Event{walk(Point{X: 600}), strike},
			wantTarget: npcID, wantStruck: npcID, wantAt2s: Point{X: 560}, want: Point{X: 560},
		},
		{
			name: "its StopMove stands it where the server stopped it", target: npcID,
			events:     []Event{walk(Point{X: 600}), StopMove{ObjectID: ownServitor, Pos: Point{X: 250}}},
			wantTarget: npcID, wantAt2s: Point{X: 250}, want: Point{X: 250},
		},
		{
			name: "its ValidateLocation carries the walk on from the corrected place", target: npcID,
			events:     []Event{walk(Point{X: 600}), ValidateLocation{ObjectID: ownServitor, Pos: Point{X: 120}}},
			wantTarget: npcID, wantAt2s: Point{X: 320}, want: Point{X: 600},
		},
		{
			name:     "another's StopMove leaves it",
			events:   []Event{StopMove{ObjectID: npcID, Pos: Point{X: 300}}},
			wantAt2s: Point{X: 50, Y: 50}, want: Point{X: 50, Y: 50},
		},
		{
			name:   "another's walk leaves it",
			events: []Event{MoveToLocation{ObjectID: npcID, Origin: Point{X: 600}, Dest: Point{X: 100}}},
			// PetInfo put it at X 50, Y 50.
			wantAt2s: Point{X: 50, Y: 50}, want: Point{X: 50, Y: 50},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, _ := NewWorld(Self{ObjectID: selfID}, t0)
			w.Apply(NPCInfo{ObjectID: npcID, NPCID: 20001, Attackable: true, Pos: Point{X: 600}}, t0)
			w.Target = tt.target
			pet := testServitorInfo
			pet.MoveSpeed = 100
			w.Apply(pet, t0)
			for _, ev := range tt.events {
				w.Apply(ev, t0)
			}
			s := w.Servitor
			if s.Target != tt.wantTarget || s.Struck != tt.wantStruck {
				t.Errorf("target %d, struck %d; want %d, %d", s.Target, s.Struck, tt.wantTarget, tt.wantStruck)
			}
			if got := s.Position(at(2 * time.Second)); got != tt.wantAt2s {
				t.Errorf("place at 2s %v, want %v", got, tt.wantAt2s)
			}
			if got := s.Position(at(time.Hour)); got != tt.want {
				t.Errorf("place after the walk %v, want %v", got, tt.want)
			}
		})
	}
}

// TestServitorOrderAnswerWalks checks the servitor's walks answer the
// orders (#959): its chase to the bot's target answers the attack order
// (22), so it does not go out again while the servitor walks, and its walk
// back to the bot drops a target the server gave up without a Die, so the
// next order and the guard go out. Events and the clock in, the order out.
func TestServitorOrderAnswerWalks(t *testing.T) {
	strike := Attack{AttackerID: ownServitor, Pos: Point{X: 20}, Hits: []AttackHit{{TargetID: npcID}}}
	chase := MoveToLocation{ObjectID: ownServitor, Origin: Point{X: 50, Y: 50}, Dest: Point{X: 30}}
	back := MoveToLocation{ObjectID: ownServitor, Origin: Point{X: 20}, Dest: Point{}}
	tests := []struct {
		name  string
		later []Event // applied at t0+1s, after the order at t0
		want  bool
	}{
		{name: "no repeat once the servitor chases it", later: []Event{chase}},
		{name: "repeat once it walks back to the bot", later: []Event{chase, strike, back}, want: true},
		{name: "no repeat once a walk back is followed by a new chase", later: []Event{strike, back, chase}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := servitorBrain(t, ClassKit{Rotation: []Step{{Skill: skillWindStrike}}})
			a, ok := b.servitorOrder(npcID, t0)
			if !ok {
				t.Fatal("no first order")
			}
			sendNow(t, b, a, t0)
			if err := b.handle(tt.later, at(time.Second)); err != nil {
				t.Fatal(err)
			}
			a = b.fight(b.world.Target, at(servitorOrderRetry))
			if got := bytes.Equal(a.payload, servitorAttackFrame); got != tt.want {
				t.Fatalf("fight sends %v % x, want the attack order %v", a.kind, a.payload, tt.want)
			}
		})
	}

	t.Run("the guard runs once it walks back from a target lost with no Die", func(t *testing.T) {
		b := servitorBrain(t, ClassKit{Rotation: []Step{{Skill: skillWindStrike}}})
		b.world.Target, b.world.Self.InCombat = 0, false
		for _, ev := range []Event{
			strike,
			Attack{AttackerID: npcID, Hits: []AttackHit{{TargetID: ownServitor, Damage: 9}}},
			back,
		} {
			b.world.Apply(ev, at(time.Second))
		}
		a, ok := b.ruleServitor(at(time.Second))
		if !ok || a.object != npcID || a.kind == actServitorStop {
			t.Fatalf("ruleServitor = %v %v on %d, want the selection of %d", a.kind, ok, a.object, npcID)
		}
	})
}

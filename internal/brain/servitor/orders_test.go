package servitor

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// ordered is a rig with the servitor out, idle next to the bot, the bot
// targeting the monster.
func ordered(t *testing.T) *rig {
	t.Helper()
	r := newRig(t, botclient.ClassKit{}, true, windStrike)
	r.out(ownInfo())
	r.w.Target = npcID
	return r
}

func strike(target int32) botclient.Attack {
	return botclient.Attack{AttackerID: ownServitor, Hits: []botclient.AttackHit{{TargetID: target}}}
}

// refuse is the server's refusal of an order at now.
func (r *rig) refuse(now time.Time) {
	r.s.Message(botclient.SystemMessage{ID: msgPetRefusingOrder}, now)
}

// TestOrder checks when the fight step's order goes to the servitor onto the
// bot's target: events and the clock in, the order out (or none).
func TestOrder(t *testing.T) {
	tests := []struct {
		name string
		// setup runs at t0; first sends one 22 onto npcID at t0 before the
		// later events.
		setup func(r *rig)
		first bool
		later func(r *rig, now time.Time) // runs at t0+1s
		at    time.Duration
		want  bool
	}{
		{name: "idle servitor, monster target", want: true},
		{name: "no servitor", setup: func(r *rig) { r.w.Servitor = nil }},
		{name: "dead servitor", setup: func(r *rig) { r.w.Apply(botclient.Die{ObjectID: ownServitor}, t0) }},
		{name: "servitor on it already", setup: func(r *rig) { r.w.Apply(strike(npcID), t0) }},
		{name: "never onto a player", setup: func(r *rig) { r.w.Target = pcID }},
		{
			name: "never onto a player's summon",
			setup: func(r *rig) {
				r.w.Apply(botclient.NPCInfo{ObjectID: npcID, NPCID: 12077, Attackable: true, Summon: true}, t0)
			},
		},
		{name: "no repeat inside orderRetry", first: true, at: orderRetry - time.Millisecond},
		{name: "repeat after it with no answer", first: true, at: orderRetry, want: true},
		{
			name: "no repeat once the servitor walks to it", first: true, at: orderRetry,
			later: func(r *rig, now time.Time) {
				r.w.Apply(botclient.MoveToPawn{ObjectID: ownServitor, TargetID: npcID, Distance: 36}, now)
			},
		},
		{
			name: "no repeat once it swings at it", first: true, at: orderRetry,
			later: func(r *rig, now time.Time) { r.w.Apply(strike(npcID), now) },
		},
		{
			name: "repeat once it walks back to the bot", first: true, at: orderRetry, want: true,
			later: func(r *rig, now time.Time) {
				r.w.Apply(strike(npcID), now)
				r.w.Apply(botclient.MoveToPawn{ObjectID: ownServitor, TargetID: selfID}, now)
			},
		},
		{name: "the refusal holds it", first: true, at: orderRetry, later: func(r *rig, now time.Time) { r.refuse(now) }},
		{
			name: "the hold ends", first: true, at: time.Second + orderRetry, want: true,
			later: func(r *rig, now time.Time) { r.refuse(now) },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := ordered(t)
			if tt.setup != nil {
				tt.setup(r)
			}
			if tt.first {
				a, ok := r.s.Order(npcID, t0)
				if !ok || a.Object() != npcID || a.Kind() != botclient.ActServitorAttack {
					t.Fatalf("first order %v on %d (%v), want the attack order onto the monster", ok, a.Object(), a.Kind())
				}
				r.send(a, t0)
			}
			if tt.later != nil {
				tt.later(r, at(time.Second))
			}
			a, ok := r.s.Order(npcID, at(tt.at))
			if got := is(a, ok, attackFrame); got != tt.want {
				t.Fatalf("Order = %v (%v), want the attack order %v", ok, a.Kind(), tt.want)
			}
		})
	}
}

// TestLeading checks a kit with ServitorLead holds its first attack on a fresh
// target after the servitor's order, for Persona.ServitorLead or until the
// servitor's first swing at it, and no order is no wait.
func TestLeading(t *testing.T) {
	tests := []struct {
		name    string
		order   bool
		swing   bool // the servitor swings at the target at t0+0.5s
		refused bool // the server refuses the order (1864) at t0+0.5s
		at      time.Duration
		want    bool
	}{
		{name: "the lead holds the opener", order: true, at: time.Second, want: true},
		{name: "the lead ends", order: true, at: 1500 * time.Millisecond},
		{name: "the servitor's first swing ends it", order: true, swing: true, at: time.Second},
		{name: "a refusal ends it", order: true, refused: true, at: time.Second},
		{name: "no order, no wait", at: time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := ordered(t)
			if tt.order {
				a, ok := r.s.Order(npcID, t0)
				if !is(a, ok, attackFrame) {
					t.Fatalf("first action %v, want the attack order", a.Kind())
				}
				r.send(a, t0)
			}
			if tt.swing {
				r.w.Apply(strike(npcID), at(500*time.Millisecond))
			}
			if tt.refused {
				r.refuse(at(500 * time.Millisecond))
			}
			if got := r.s.Leading(npcID, at(tt.at)); got != tt.want {
				t.Fatalf("Leading at %v = %v, want %v", tt.at, got, tt.want)
			}
		})
	}
}

// TestGuard checks the servitor rule's guard: with the servitor idle, a monster
// hitting the bot or the servitor is selected and the servitor ordered onto it;
// never a player, nor with the servitor busy, dead or absent.
func TestGuard(t *testing.T) {
	hitServitor := func(attacker int32) botclient.Attack {
		return botclient.Attack{AttackerID: attacker, Hits: []botclient.AttackHit{{TargetID: ownServitor, Damage: 9}}}
	}
	hitBot := botclient.Attack{AttackerID: npcID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 9}}}
	tests := []struct {
		name   string
		setup  func(r *rig) // runs before the events
		events []botclient.Event
		want   bool // the guard selects npcID, then orders 22
	}{
		{name: "a monster hits the servitor", events: []botclient.Event{hitServitor(npcID)}, want: true},
		{name: "a monster hits the bot", events: []botclient.Event{hitBot}, want: true},
		{name: "nothing hits"},
		{name: "a player hits the servitor", events: []botclient.Event{hitServitor(pcID)}},
		{name: "the servitor fights already", events: []botclient.Event{hitServitor(npcID), strike(npcID)}},
		{name: "dead servitor", events: []botclient.Event{hitServitor(npcID), botclient.Die{ObjectID: ownServitor}}},
		{
			name:   "no servitor",
			events: []botclient.Event{hitServitor(npcID), botclient.PetDelete{SummonType: botclient.SummonServitor, ObjectID: ownServitor}},
		},
		{
			name: "the bot fights a player", events: []botclient.Event{hitBot},
			setup: func(r *rig) {
				r.w.Target = pcID
				var a Action
				a.SetKind(botclient.ActAttack)
				a.SetObject(pcID)
				r.c.AttackSent(a, at(time.Second))
				if !r.c.MayFight(pcID, at(time.Second)) || r.c.OpenedOn() != pcID {
					t.Fatal("the bot may not fight the player, or opened on none")
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := ordered(t)
			r.w.Target, r.w.Self.InCombat = 0, false
			if tt.setup != nil {
				tt.setup(r)
			}
			for _, ev := range tt.events {
				r.w.Apply(ev, at(time.Second))
			}
			now := at(time.Second)
			a, ok := r.s.RuleServitor(now)
			if !tt.want {
				if ok || a.Kind() != botclient.ActHold {
					t.Fatalf("guard %v (%v), want none", ok, a.Kind())
				}
				return
			}
			if !ok || a.Kind() != botclient.ActSelect || a.Object() != npcID {
				t.Fatalf("guard %v (%v on %d), want the monster selected", ok, a.Kind(), a.Object())
			}
			r.send(a, now)
			r.w.Apply(botclient.MyTargetSelected{ObjectID: npcID}, now)
			if a, ok = r.s.RuleServitor(now); !is(a, ok, attackFrame) {
				t.Fatalf("guard %v (%v), want the attack order", ok, a.Kind())
			}
			r.send(a, now)
			if a, ok = r.s.RuleServitor(at(2 * time.Second)); ok || a.Kind() != botclient.ActHold {
				t.Fatalf("guard %v (%v) while the order awaits its answer, want none", ok, a.Kind())
			}
		})
	}
}

// TestGuardWaitsForTheCast: a selection waits for the cast in flight.
func TestGuardWaitsForTheCast(t *testing.T) {
	r := ordered(t)
	r.w.Target = 0
	r.w.Apply(botclient.Attack{AttackerID: npcID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 9}}}, at(time.Second))
	a, ok := r.s.RuleServitor(at(time.Second))
	if !ok || a.Kind() != botclient.ActSelect {
		t.Fatalf("guard %v (%v), want the select", ok, a.Kind())
	}
	r.c.CastSent(castOf(windStrike, npcID), at(time.Second))
	if a, ok = r.s.RuleServitor(at(time.Second + 100*time.Millisecond)); ok {
		t.Fatalf("guard %v (%v) while a cast is pending, want none", ok, a.Kind())
	}
}

// castOf is the cast of skill on id as the brain sends it.
func castOf(skill, id int32) Action {
	var a Action
	a.SetKind(botclient.ActCast)
	a.SetPayload(castFrame(skill))
	a.SetObject(id)
	a.SetSkill(skill)
	return a
}

// TestStop checks the stop order: once per give-up on a flee or a target the
// bot drops, held by a refusal, none without a servitor on a target.
func TestStop(t *testing.T) {
	tests := []struct {
		name   string
		events []botclient.Event
		drop   bool // the monster leaves sight
		give   func(r *rig, now time.Time) (Action, bool)
		want   bool
	}{
		{name: "flee", events: []botclient.Event{strike(npcID)}, give: flee, want: true},
		{name: "dropped target", events: []botclient.Event{strike(npcID)}, drop: true, give: rule, want: true},
		{name: "kept target", events: []botclient.Event{strike(npcID)}, give: rule},
		{name: "flee, servitor idle", give: flee},
		{name: "flee, dead servitor", events: []botclient.Event{strike(npcID), botclient.Die{ObjectID: ownServitor}}, give: flee},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := ordered(t)
			now := at(time.Second)
			for _, ev := range tt.events {
				r.w.Apply(ev, now)
			}
			if tt.drop {
				delete(r.w.Objects, npcID)
			}
			a, ok := tt.give(r, now)
			if got := is(a, ok, stopFrame); got != tt.want {
				t.Fatalf("%v, want the stop order %v", a.Kind(), tt.want)
			}
			if !tt.want {
				return
			}
			if a.Object() != npcID {
				t.Errorf("the stop names %d, want the target the servitor holds", a.Object())
			}
			r.send(a, now)
			if a, ok := tt.give(r, at(5*time.Second)); is(a, ok, stopFrame) {
				t.Fatal("a second stop order for the same give-up")
			}
		})
	}
}

func flee(r *rig, now time.Time) (Action, bool) { return r.s.Stop(now) }
func rule(r *rig, now time.Time) (Action, bool) { return r.s.RuleServitor(now) }

// TestStopHeldByARefusal: a refusal holds the stop for orderRetry, and the stop
// may go out again after the hold.
func TestStopHeldByARefusal(t *testing.T) {
	r := ordered(t)
	now := at(time.Second)
	r.w.Apply(strike(npcID), now)
	r.refuse(now)
	if a, ok := r.s.Stop(now); ok {
		t.Fatalf("a stop %v under the hold", a.Kind())
	}
	if a, ok := r.s.Stop(now.Add(orderRetry)); !is(a, ok, stopFrame) {
		t.Fatalf("no stop after the hold: %v %v", ok, a.Kind())
	}
}

// TestReorderAfterStop checks a stop drops the servitor's target at once: after
// a flee from the monster it fought (23) and no servitor frame since, or only a
// swing the server sent before it took the stop, a new fight on that monster
// orders the servitor again (22).
func TestReorderAfterStop(t *testing.T) {
	r := ordered(t)
	now := at(time.Second)
	r.w.Apply(strike(npcID), now)
	a, ok := r.s.Stop(now)
	if !is(a, ok, stopFrame) {
		t.Fatalf("flee %v, want the stop order", a.Kind())
	}
	r.send(a, now)
	if r.w.Servitor.Target != 0 {
		t.Fatal("the stop left the servitor's target")
	}
	if a, ok := r.s.Order(npcID, at(3*time.Second)); !is(a, ok, attackFrame) {
		t.Fatalf("Order %v, want the attack order", a.Kind())
	}
	// A late swing, broadcast before the server took the stop.
	r.w.Apply(strike(npcID), now)
	if a, ok := r.s.Order(npcID, at(3*time.Second)); !is(a, ok, attackFrame) {
		t.Fatalf("Order after a late swing %v, want the attack order", a.Kind())
	}
}

// TestRuleServitorCombatOff: with combat off nothing may be fought, so the rule
// recalls a servitor from its target and never guards.
func TestRuleServitorCombatOff(t *testing.T) {
	r := newRig(t, botclient.ClassKit{}, false)
	r.out(ownInfo())
	r.w.Apply(botclient.Attack{AttackerID: npcID, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 9}}}, at(time.Second))
	if a, ok := r.s.RuleServitor(at(time.Second)); ok {
		t.Fatalf("the guard %v with combat off", a.Kind())
	}
	// A servitor holding a monster is recalled, once.
	r.w.Servitor.Target = npcID
	a, ok := r.s.RuleServitor(at(2 * time.Second))
	if !is(a, ok, stopFrame) {
		t.Fatalf("RuleServitor %v, want the stop order for a servitor on a monster with combat off", a.Kind())
	}
	r.send(a, at(2*time.Second))
	r.w.Servitor.Target = npcID
	if a, ok := r.s.RuleServitor(at(3 * time.Second)); ok {
		t.Errorf("a second %v for the same give-up", a.Kind())
	}
}

package botclient

import (
	"testing"
	"time"
)

// hz58 is the bot of #772 from the home run: a level 1 Orc Mystic (class
// 49) wearing 425, 461 and Training Gloves 2368 (novice1's stats), death
// penalty 15, 1,020 adena, by Orc Village. The spots are wolfSpot's,
// around the origin it stands at instead.
func newHz58(t *testing.T) *Brain {
	t.Helper()
	b := newEarnBrain(t, novice1, 15, nil, wolfSpot("wolves 3", 1000, 3), wolfSpot("wolves 2", 3000, 2), wolfSpot("wolves 5", 2000, 5))
	b.world.Self.ClassID = 49
	b.persona.Role = RoleDamage
	worn := []Item{adenaStack(1020)}
	for i, id := range []int32{425, 461, 2368} {
		worn = append(worn, Item{ObjectID: 0x7100 + int32(i), TemplateID: id, Count: 1, Equipped: true})
	}
	b.world.Apply(ItemList{Items: worn}, t0)
	b.cfg.Travel.gatekeepers = nil
	return b
}

// earnKill is the events of the bot landing a hit on mob, then mob dying.
func earnKill(b *Brain, mob int32) []Event {
	self := b.world.Self.ObjectID
	return []Event{
		NPCInfo{ObjectID: mob, NPCID: toadNPC + 1, Attackable: true, Pos: Point{X: 3000}},
		Attack{AttackerID: self, Hits: []AttackHit{{TargetID: mob, Damage: 10}}},
		Die{ObjectID: mob},
	}
}

// TestEarnGiveUp checks the earning mode's give-up (#772): hz58, in the
// earning mode from its first decision, with no kill of its own within
// SpotPolicy.EarnGiveUp gives its spot back, reports itself stuck and
// claims none after; a kill restarts the window, so a bot whose earning
// lands kills earns on as before. A missed hit, a monster it never hit
// and a window of 0 give no kill and no give-up respectively.
func TestEarnGiveUp(t *testing.T) {
	giveUp := defaultSpotPolicy().EarnGiveUp
	tests := []struct {
		name   string
		window time.Duration // SpotPolicy.EarnGiveUp; the default when 0
		events map[time.Duration][]Event
		at     time.Duration // the decision checked
		stuck  bool
	}{
		{name: "hz58: no kill in the window: stuck", at: giveUp + time.Second, stuck: true},
		{name: "inside the window: earning", at: giveUp - time.Second},
		{
			name: "a kill restarts the window: earning", at: giveUp + time.Second,
			events: map[time.Duration][]Event{20 * time.Minute: nil},
		},
		{
			name: "no kill in the window after the last: stuck", at: 20*time.Minute + giveUp + time.Second, stuck: true,
			events: map[time.Duration][]Event{20 * time.Minute: nil},
		},
		{
			name: "a missed hit is no kill: stuck", at: giveUp + time.Second, stuck: true,
			events: map[time.Duration][]Event{20 * time.Minute: {
				NPCInfo{ObjectID: mob, NPCID: toadNPC + 1, Attackable: true, Pos: Point{X: 3000}},
				Attack{AttackerID: 0, Hits: []AttackHit{{TargetID: mob, Flags: HitMiss}}},
				Die{ObjectID: mob},
			}},
		},
		{
			name: "a monster another killed is no kill: stuck", at: giveUp + time.Second, stuck: true,
			events: map[time.Duration][]Event{20 * time.Minute: {
				NPCInfo{ObjectID: mob, NPCID: toadNPC + 1, Attackable: true, Pos: Point{X: 3000}},
				Attack{AttackerID: pcID, Hits: []AttackHit{{TargetID: mob, Damage: 10}}},
				Die{ObjectID: mob},
			}},
		},
		{name: "window 0: never gives up", window: -1, at: 3 * time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newHz58(t)
			switch {
			case tt.window < 0:
				b.persona.Spots.EarnGiveUp = 0
			case tt.window > 0:
				b.persona.Spots.EarnGiveUp = tt.window
			}
			linkBrain(b, standing{})
			b.decide(at(time.Second))
			if v := &b.spot; !v.held || !v.earning {
				t.Fatalf("first decision: spot held %v earning %v, want an earning spot", v.held, v.earning)
			}
			for d, evs := range tt.events {
				if evs == nil {
					evs = earnKill(b, mob)
				}
				for i, ev := range evs {
					if a, ok := ev.(Attack); ok && a.AttackerID == 0 {
						a.AttackerID = b.world.Self.ObjectID
						evs[i] = a
					}
				}
				if err := b.handle(evs, at(d)); err != nil {
					t.Fatal(err)
				}
			}
			now := at(tt.at)
			b.decide(now)
			b.publishStatus(now, true)
			v, st := &b.spot, b.Status()
			if !tt.stuck {
				if !v.held || !v.earning || v.earn.stuck || st.Stuck != "" {
					t.Fatalf("spot held %v earning %v stuck %v (Status.Stuck %q), want earning on", v.held, v.earning, v.earn.stuck, st.Stuck)
				}
				return
			}
			if v.farming() || !v.earn.stuck || st.Stuck != stuckEarning || st.Spot != "" || st.Earning {
				t.Fatalf("spot held %v beside %v stuck %v, Status Stuck %q Spot %q Earning %v; want stuck in town", v.held, v.beside, v.earn.stuck, st.Stuck, st.Spot, st.Earning)
			}
			later := now.Add(3 * spotRetry)
			b.decide(later)
			if v.farming() || !v.earn.stuck {
				t.Fatalf("after %v: spot held %v beside %v stuck %v, want none claimed", 3*spotRetry, v.held, v.beside, v.earn.stuck)
			}
		})
	}
}

// TestEarnStuckEnds checks a stuck bot (earnGaveUp) is released by a change
// of its death penalty: a Scroll: Recovery read lowers it and the earning
// mode takes the bot again with a fresh window; the penalty lifted ends the
// mode and the bot picks as any other (claimStarter for hz58).
func TestEarnStuckEnds(t *testing.T) {
	tests := []struct {
		name    string
		penalty int32
		earning bool
	}{
		{name: "a Scroll: Recovery read: earning again", penalty: 14, earning: true},
		{name: "the penalty lifted: a starter spot", penalty: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newHz58(t)
			linkBrain(b, standing{})
			b.decide(at(time.Second))
			now := at(b.persona.Spots.EarnGiveUp + time.Second)
			b.decide(now)
			if !b.spot.earn.stuck {
				t.Fatal("not stuck after the window")
			}
			msg := SystemMessage{ID: msgDeathPenaltyLevelAdded, Number: tt.penalty}
			if tt.penalty == 0 {
				msg = SystemMessage{ID: msgDeathPenaltyLifted}
			}
			b.world.Apply(msg, now)
			now = now.Add(time.Second)
			b.decide(now)
			b.publishStatus(now, true)
			v := &b.spot
			if v.earn.stuck || b.Status().Stuck != "" || !v.held || v.earning != tt.earning {
				t.Fatalf("stuck %v (Status.Stuck %q), spot held %v earning %v; want released, earning %v", v.earn.stuck, b.Status().Stuck, v.held, v.earning, tt.earning)
			}
			if tt.earning && !v.earn.since.Equal(now) {
				t.Fatalf("window since %v, want a fresh one at %v", v.earn.since, now)
			}
		})
	}
}

// TestEarnHoldsInTown checks a stuck bot walks to the town nearest it and
// holds there: its give-up decision walks toward the town, and once the
// walk ended it sends nothing more from rule spot.
func TestEarnHoldsInTown(t *testing.T) {
	b := newHz58(t)
	town := Point{X: 5000}
	b.cfg.Travel.gatekeepers = []gatekeeper{{npcID: 30006, at: town}}
	b.decide(at(time.Second))
	now := at(b.persona.Spots.EarnGiveUp + time.Second)
	b.world.Self.move = stopAt(Point{X: 1000})
	a, ok := b.ruleSpot(now)
	if !ok || !b.spot.earn.stuck || b.walk.dest != town {
		t.Fatalf("ruleSpot = %v (action %d), stuck %v, walk to %v; want a walk to %v", ok, a.kind, b.spot.earn.stuck, b.walk.dest, town)
	}
	b.world.Self.move = stopAt(town)
	now = now.Add(time.Minute)
	if a, ok := b.ruleSpot(now); ok {
		t.Fatalf("at the town: ruleSpot = action %d, want none", a.kind)
	}
	if a, ok := b.ruleSpot(now.Add(spotRetry)); ok || !b.spot.earn.home {
		t.Fatalf("held: ruleSpot = %v (action %d), home %v; want none, home", ok, a.kind, b.spot.earn.home)
	}
}

// TestEarnHeldIdle checks that a held bot's idle drift stays in town
// (#772, review r1): the anchor ruleIdle drifts around last stood at the
// spot given up, so without the walk's end moving it, the drift would walk
// the bot back among the monsters. Every drift decide picks after the hold
// lands within IdleRadius of the town.
func TestEarnHeldIdle(t *testing.T) {
	b := newHz58(t)
	town := Point{X: 5000}
	b.cfg.Travel.gatekeepers = []gatekeeper{{npcID: 30006, at: town}}
	b.decide(at(time.Second))
	now := at(b.persona.Spots.EarnGiveUp + time.Second)
	b.world.Self.move = stopAt(Point{X: 1000})
	if _, ok := b.ruleSpot(now); !ok || !b.spot.earn.stuck {
		t.Fatalf("ruleSpot = %v, stuck %v; want the give-up's walk to town", ok, b.spot.earn.stuck)
	}
	b.world.Self.move = stopAt(town)
	now = now.Add(time.Minute)
	b.decide(now)
	if !b.spot.earn.home || b.anchor != town {
		t.Fatalf("at the town: home %v, anchor %v; want home, anchor %v", b.spot.earn.home, b.anchor, town)
	}
	b.persona.IdleChance = 1
	r := int64(b.persona.IdleRadius)
	drifts := 0
	for range 50 {
		now = now.Add(spotRetry)
		b.decide(now)
		if w := &b.walk; w.purpose == walkIdle && w.status == walkWalking {
			drifts++
			if horizontal2(w.dest, town) > r*r {
				t.Fatalf("idle drift to %v, more than %d from the town %v", w.dest, r, town)
			}
		}
	}
	if drifts == 0 {
		t.Fatal("no idle drift in 50 decisions; want some")
	}
}

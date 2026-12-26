package loot

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The ids of a pile: pileID+i for the i-th filler stack.
const pileID int32 = 1000

// stack is a stack of 7000 adena, object id, lying at (x, y, z).
func stack(id, x, y, z int32) botclient.GroundItem {
	return botclient.GroundItem{ObjectID: id, TemplateID: adenaID, Pos: botclient.Point{X: x, Y: y, Z: z}, Stackable: true, Count: 7000}
}

// heap has the bot see first, then n filler stacks 200 units off, and returns
// when their grace is over.
func heap(r *rig, n int32, first ...botclient.GroundItem) time.Time {
	r.t.Helper()
	for _, it := range first {
		r.see(it, t0)
	}
	for i := range n {
		r.see(stack(pileID+i, 0, 200, 0), t0)
	}
	return t0.Add(lootGrace)
}

// taken is the server's answer to the click on item id from the bot: the
// pickup.
func taken(r *rig, id int32, now time.Time) {
	r.t.Helper()
	r.loot().Failed(now)
	r.feed(botclient.GetItem{PickerID: selfID, ObjectID: id}, now)
}

func TestPileOrder(t *testing.T) {
	// The oldest stacks by grace and object id: one 25 units off, one right
	// there on a floor 500 up, one under the bot's feet.
	far, up, near := stack(1, 25, 0, 0), stack(2, 0, 0, 500), stack(3, 5, 0, 0)
	tests := []struct {
		name string
		n    int32
		want int32
	}{
		{name: "under a pile the oldest goes first", n: pileOver - 4, want: far.ObjectID},
		{name: "in a pile the nearest, floors counted", n: pileOver - 3, want: near.ObjectID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			now := heap(r, tt.n, far, up, near)
			if got := r.pick(now); got != tt.want {
				t.Fatalf("clicked %d, want %d", got, tt.want)
			}
		})
	}
}

func TestPileOwnDropFirst(t *testing.T) {
	r := newRig(t, nil)
	now := heap(r, pileOver, stack(1, 5, 0, 0))
	const wolf = 77
	r.fight(wolf, now)
	r.kill(wolf, stack(2, 25, 0, 0), now)
	r.w.Apply(botclient.DeleteObject{ObjectID: wolf}, now)
	if got := r.pick(now.Add(lootFoughtFor)); got != 2 {
		t.Fatalf("clicked %d, want the own drop", got)
	}
}

// A head the bot clicked, or walks to, keeps its place while a nearer stack
// comes due.
func TestPileHeadStays(t *testing.T) {
	shore := botclient.Point{X: 3500, Y: 500}
	for _, tt := range []struct {
		name string
		x    int32
		want botclient.ActionKind
	}{
		{name: "clicked", x: 3525, want: botclient.ActPickup},
		{name: "walked to", x: 5010, want: botclient.ActMove},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) { p.Loot.Radius = 3000 })
			r.onNav(testNavLake(t), shore)
			r.w.Self.SwimSpeed = 50
			for i := range int32(pileOver) {
				r.see(stack(pileID+i, tt.x, 500, 0), t0)
			}
			r.see(stack(1, 3502, 500, 0), t0.Add(time.Second))
			now := t0.Add(lootGrace)
			a, ok := r.loot().Rule(now)
			if !ok || a.Kind() != tt.want {
				t.Fatalf("rule = %v kind %v, want %v", ok, a.Kind(), tt.want)
			}
			r.loot().Sent(a, now)
			head := r.l.q.items[0]
			r.loot().Rule(now.Add(2 * time.Second))
			if got := r.l.q.items[0]; got != head {
				t.Fatalf("head moved from %d to %d", head, got)
			}
		})
	}
}

// A visit goes on to the last stack of its pile; after pileRest with none in
// reach it is over, and fewer than pileOver open no other.
func TestPileTail(t *testing.T) {
	for _, tt := range []struct {
		name string
		gap  time.Duration
		want int32
	}{
		{name: "the next of the visit", gap: time.Second, want: 2},
		{name: "after the visit lapsed", gap: pileRest, want: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			now := heap(r, pileOver)
			r.loot().Queued(now)
			for i := range int32(pileOver) {
				r.feed(botclient.DeleteObject{ObjectID: pileID + i}, now)
			}
			// The older one is the farther.
			r.see(stack(1, 25, 0, 0), now)
			r.see(stack(2, 5, 0, 0), now)
			if got := r.pick(now.Add(lootGrace - time.Second + tt.gap)); got != tt.want {
				t.Fatalf("clicked %d, want %d", got, tt.want)
			}
			// The line of a lapsed visit ends where its pile was last in reach.
			if want := `why="no pile in reach" minutes=0`; tt.gap >= pileRest && !strings.Contains(r.log.String(), want) {
				t.Fatalf("log lacks %s: %s", want, r.log.String())
			}
		})
	}
}

// A wanted item keeps its place ahead of nearer stacks, and in the queue when
// the bot leaves it behind; so do a party mate's drop and the bot's own.
func TestPileKeeps(t *testing.T) {
	const wolf, mate = 77, 88
	r := newRig(t, nil)
	r.hooks.DemandWants = func(id int32) bool { return id == potion }
	r.w.Party = botclient.Party{LeaderID: selfID, Members: map[int32]*botclient.PartyMate{mate: {}}}
	r.kill(mate, stack(2, 25, 0, 0), t0)
	now := heap(r, pileOver, lies(1, potion, 25))
	r.fight(wolf, now)
	r.kill(wolf, stack(3, 25, 0, 0), now)
	r.w.Apply(botclient.DeleteObject{ObjectID: wolf}, now)
	if got := r.pick(now); got != 1 {
		t.Fatalf("clicked %d, want the wanted item", got)
	}
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 5000}, Fast: true}, now)
	r.loot().Queued(now.Add(lootRetry))
	for _, id := range []int32{1, 2, 3} {
		if !slices.Contains(r.l.q.items, id) {
			t.Errorf("item %d left the queue %v", id, r.l.q.items)
		}
	}
	if len(r.l.q.items) != 3 {
		t.Errorf("queue %d long, want the three", len(r.l.q.items))
	}
}

// Only the others' adena makes a pile: not the bot's drops, a mate's, or other
// items.
func TestPileIsOthersAdena(t *testing.T) {
	for _, tt := range []struct {
		name string
		see  func(r *rig, id int32)
	}{
		{name: "own drops", see: func(r *rig, id int32) {
			r.fight(77, t0)
			r.kill(77, stack(id, 0, 200, 0), t0)
		}},
		{name: "a mate's drops", see: func(r *rig, id int32) {
			r.w.Party = botclient.Party{LeaderID: selfID, Members: map[int32]*botclient.PartyMate{88: {}}}
			r.kill(88, stack(id, 0, 200, 0), t0)
		}},
		{name: "other items", see: func(r *rig, id int32) { r.see(lies(id, potion, 20), t0) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) { p.Loot.Ground = botclient.GroundAny })
			for i := range int32(pileOver) {
				tt.see(r, pileID+i)
			}
			r.loot().Queued(t0.Add(lootGrace))
			if !r.l.visit.since.IsZero() {
				t.Fatal("a visit opened")
			}
		})
	}
}

// Stacks there is no way to are given up pileTries a decision, the one behind
// them clicked in the same decision.
func TestPileGivesUpOn(t *testing.T) {
	for _, tt := range []struct {
		name    string
		blocked int32
		pile    int32
		first   int32
	}{
		{name: "one with no stand point", blocked: 1, pile: pileOver, first: pileID},
		{name: "as many as a decision tries", blocked: pileTries, pile: pileOver, first: 0},
		{name: "no pile", blocked: 1, pile: 2, first: 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			shore := botclient.Point{X: 3500, Y: 500}
			r := newRig(t, func(p *botclient.Persona) { p.Loot.Radius = 3000 })
			r.onNav(testNavLake(t), shore)
			// In the lake, nearer than the pile on land.
			for i := range tt.blocked {
				r.see(stack(1+i, 5500, 500, 0), t0)
			}
			for i := range tt.pile {
				r.see(stack(pileID+i, 1400, 500, 0), t0)
			}
			now := t0.Add(lootGrace)
			if got := r.pick(now); got != tt.first {
				t.Fatalf("first decision clicked %d, want %d", got, tt.first)
			}
			if got := r.pick(now.Add(lootRetry)); got != pileID {
				t.Fatalf("second decision clicked %d, want %d", got, pileID)
			}
			r.loot().End(now.Add(lootRetry))
			if want := fmt.Sprintf("given_up=%d", tt.blocked); tt.pile >= pileOver && !strings.Contains(r.log.String(), want) {
				t.Fatalf("log lacks %s: %s", want, r.log.String())
			}
		})
	}
}

// A stack behind an aggressive monster above the bot is given up the same way.
func TestPileGivesUpBehindAMonster(t *testing.T) {
	r := newRig(t, nil)
	r.w.Apply(botclient.NPCInfo{ObjectID: 77, NPCID: ogreNPC, Attackable: true, Pos: botclient.Point{Y: 700}}, t0)
	now := heap(r, 0, stack(1, 0, 500, 0))
	for i := range int32(pileOver) {
		r.see(stack(pileID+i, 600, 0, 0), t0)
	}
	if got := r.pick(now); got != pileID {
		t.Fatalf("clicked %d, want the stack clear of the monster", got)
	}
}

// A visit comes back to a stack it left for a monster, once pileHeld is over
// and the way is clear; outside a visit the stack stays left.
func TestPileMonsterMovesOn(t *testing.T) {
	for _, tt := range []struct {
		name string
		n    int32
		want int32
	}{
		{name: "in a visit", n: pileOver, want: 1},
		{name: "outside a visit", n: 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.w.Apply(botclient.NPCInfo{ObjectID: 77, NPCID: ogreNPC, Attackable: true, Pos: botclient.Point{Y: 700}}, t0)
			now := heap(r, 0, stack(1, 0, 500, 0))
			for i := range tt.n {
				r.see(stack(pileID+i, 600, 0, 0), t0)
			}
			// Outside a visit the decision ends with the stack given up.
			for d := time.Duration(0); d <= lootRetry; d += lootRetry {
				if got := r.pick(now.Add(d)); got != 0 {
					taken(r, got, now.Add(d))
					break
				}
			}
			r.w.Apply(botclient.DeleteObject{ObjectID: 77}, now)
			if got := r.pick(now.Add(pileHeld - time.Second)); got == 1 {
				t.Fatal("looked again before pileHeld was over")
			} else if got != 0 {
				taken(r, got, now.Add(pileHeld-time.Second))
			}
			got := r.pick(now.Add(pileHeld + lootRetry))
			if tt.want != 0 && got != tt.want || tt.want == 0 && got == 1 {
				t.Fatalf("clicked %d once the monster left, want %d", got, tt.want)
			}
		})
	}
}

// An own drop gone while queued behind the head is passed over: not clicked,
// though without item weights (no travel map) nothing else holds it back.
func TestPileDropGone(t *testing.T) {
	const wolf = 77
	r := newRig(t, nil)
	r.cfg.Travel = nil
	now := heap(r, pileOver, stack(1, 5, 0, 0))
	// The pile is queued first, so the drop queues behind its head.
	r.loot().Queued(now)
	r.fight(wolf, now)
	r.kill(wolf, stack(2, 25, 0, 0), now)
	r.w.Apply(botclient.DeleteObject{ObjectID: wolf}, now)
	r.feed(botclient.DeleteObject{ObjectID: 2}, now)
	if got := r.pick(now.Add(lootFoughtFor)); got != 1 {
		t.Fatalf("clicked %d, want the nearest stack", got)
	}
}

// A visit ends after pileFor: the others' adena is left for pileRest, the bot's
// own pickups not lifting that, and its own drops are still taken.
func TestPileTimeIsUp(t *testing.T) {
	r := newRig(t, nil)
	now := heap(r, pileOver, stack(1, 5, 0, 0))
	if got := r.pick(now); got != 1 {
		t.Fatalf("clicked %d, want 1", got)
	}
	taken(r, 1, now)
	// The visit goes on: a look every few minutes keeps it open.
	for d := 5 * time.Minute; d < pileFor; d += 5 * time.Minute {
		if !r.loot().Queued(now.Add(d)) {
			t.Fatalf("nothing queued after %v", d)
		}
	}
	over := now.Add(pileFor)
	if got := r.pick(over); got != 0 {
		t.Fatalf("clicked %d once the time was up", got)
	}
	if want := `why="its time is up" minutes=30 clicks=1 picked=1 adena=7000`; !strings.Contains(r.log.String(), want) {
		t.Fatalf("log lacks %s: %s", want, r.log.String())
	}
	const wolf = 77
	r.fight(wolf, over)
	r.kill(wolf, stack(2, 10, 0, 0), over)
	r.w.Apply(botclient.DeleteObject{ObjectID: wolf}, over)
	// What the party gives back in the rest is left too; what is no adena is
	// not.
	r.loot().Requeue(pileID+1, false)
	waiting := r.l.q.ground[pileID]
	later := over.Add(lootFoughtFor)
	if got := r.pick(later); got != 2 {
		t.Fatalf("clicked %d while resting, want the own drop", got)
	}
	taken(r, 2, later)
	if got := r.l.q.ground[pileID]; got != waiting {
		t.Fatalf("the pile's record moved from %v to %v in the rest", waiting, got)
	}
	r.w.Party = botclient.Party{LeaderID: selfID, Members: map[int32]*botclient.PartyMate{88: {}}}
	r.kill(88, stack(3, 10, 0, 0), later)
	later = later.Add(lootGrace)
	if got := r.pick(later); got != 3 {
		t.Fatalf("clicked %d while resting, want the mate's drop", got)
	}
	taken(r, 3, later)
	r.see(lies(4, potion, 20), later)
	later = later.Add(lootGrace)
	if got := r.pick(later); got != 4 {
		t.Fatalf("clicked %d while resting, want the potion", got)
	}
	taken(r, 4, later)
	if got := r.pick(over.Add(pileRest - time.Second)); got != 0 {
		t.Fatalf("clicked %d before the rest was over", got)
	}
	if got := r.pick(over.Add(pileRest)); got < pileID {
		t.Fatalf("clicked %d after the rest, want the pile", got)
	}
}

// In a visit a stack left out of the loot radius goes back to the ground
// record, and is queued again once it is in reach.
func TestPileLeftBehind(t *testing.T) {
	r := newRig(t, nil)
	now := heap(r, pileOver)
	if got := r.pick(now); got < pileID {
		t.Fatalf("clicked %d, want the pile", got)
	}
	away := botclient.Point{X: 5000}
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: away, Fast: true}, now)
	r.see(stack(1, 5000, 0, 0), now)
	now = now.Add(lootGrace)
	if got := r.pick(now); got != 1 {
		t.Fatalf("clicked %d, want the stack in reach", got)
	}
	taken(r, 1, now)
	if got := r.pick(now.Add(time.Second)); got != 0 {
		t.Fatalf("clicked %d, left behind", got)
	}
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, now)
	if got := r.pick(now.Add(2 * time.Second)); got < pileID {
		t.Fatalf("clicked %d, want the pile again", got)
	}
	r.loot().End(now.Add(time.Minute))
	if want := `why="session end"`; !strings.Contains(r.log.String(), want) {
		t.Fatalf("log lacks %s: %s", want, r.log.String())
	}
}

// Stacks left behind make no pile: fewer than pileOver in reach open no visit.
func TestPileOutOfReach(t *testing.T) {
	r := newRig(t, nil)
	now := heap(r, pileOver-1)
	r.loot().Queued(now)
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 5000}, Fast: true}, now)
	r.see(stack(1, 5000, 0, 0), now)
	r.loot().Queued(now.Add(lootGrace))
	if !r.l.visit.since.IsZero() || len(r.l.q.items) != pileOver {
		t.Fatalf("visit since %v with %d queued, want none", r.l.visit.since, len(r.l.q.items))
	}
}

// The visit's line counts the others' adena the bot clicked and got: not its
// own drop, nor another item.
func TestPileLine(t *testing.T) {
	const wolf = 77
	r := newRig(t, nil)
	r.hooks.DemandWants = func(id int32) bool { return id == potion }
	now := heap(r, pileOver, lies(1, potion, 20))
	r.fight(wolf, now)
	r.kill(wolf, stack(2, 10, 0, 0), now)
	r.w.Apply(botclient.DeleteObject{ObjectID: wolf}, now)
	now = now.Add(lootFoughtFor)
	for _, id := range []int32{1, 2, pileID} {
		if got := r.pick(now); got != id {
			t.Fatalf("clicked %d, want %d", got, id)
		}
		taken(r, id, now)
		now = now.Add(time.Second)
	}
	// One more, refused: clicked and not got.
	if got := r.pick(now); got != pileID+1 {
		t.Fatalf("clicked %d, want %d", got, pileID+1)
	}
	r.loot().End(now)
	if want := `why="session end" minutes=0 clicks=2 picked=1 adena=7000`; !strings.Contains(r.log.String(), want) {
		t.Fatalf("log lacks %s: %s", want, r.log.String())
	}
}

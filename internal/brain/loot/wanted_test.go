package loot

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// clicks plays the rule from at(from) every half second for d and returns the
// items it clicked, in the order of the clicks, with the time of each.
func (r *rig) clicks(from, d time.Duration) (ids []int32, when []time.Duration) {
	r.t.Helper()
	for off := time.Duration(0); off <= d; off += 500 * time.Millisecond {
		if id := r.pick(at(from + off)); id != 0 {
			ids, when = append(ids, id), append(when, off)
		}
	}
	return ids, when
}

// TestWantedScrollIsClickedFirst holds the order of a corpse's drops: with ten
// stacks of adena and a recipe scroll among them, queued by a kill the bot
// fought, the scroll is clicked first whatever its place in the drop, and the
// stacks follow oldest first, each picked up as the server answers.
func TestWantedScrollIsClickedFirst(t *testing.T) {
	const scroll = int32(0x30000100)
	for _, place := range []int{0, 4, 9} {
		r := newRig(t, nil)
		r.fight(mobID, at(0))
		var stacks []int32
		for i := range 10 {
			it := lies(int32(0x30000200+i), adena, 20)
			if i == place {
				it = lies(scroll, recipeTpl, 20)
			} else {
				stacks = append(stacks, it.ObjectID)
			}
			r.kill(mobID, it, at(0))
		}
		var got []int32
		for now := time.Second; len(got) < 10 && now < time.Minute; now += 300 * time.Millisecond {
			if id := r.pick(at(now)); id != 0 {
				got = append(got, id)
				r.feed(botclient.GetItem{ObjectID: id, PickerID: selfID}, at(now))
				r.feed(botclient.DeleteObject{ObjectID: id}, at(now))
			}
		}
		if want := slices.Insert(stacks, 0, scroll); !slices.Equal(got, want) {
			t.Errorf("scroll dropped %dth: clicked %x, want %x", place, got, want)
		}
	}
}

// TestWantedQueueOrder holds the order of the queue itself: a wanted item goes
// behind the wanted ones before it and ahead of the rest, but never ahead of a
// head the bot clicked; the ground items due go in by the same rule.
func TestWantedQueueOrder(t *testing.T) {
	const (
		s1 = int32(0x30000100)
		s2 = int32(0x30000101)
	)
	r := newRig(t, func(p *botclient.Persona) { p.Loot.Ground = botclient.GroundAny })
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, adena, 20), at(0))
	r.kill(mobID, lies(s1, recipeTpl, 20), at(0))
	r.kill(mobID, lies(itemB, adena, 20), at(0))
	r.kill(mobID, lies(s2, recipeTpl, 20), at(0))
	if want := []int32{s1, s2, itemA, itemB}; !slices.Equal(r.loot().q.items, want) {
		t.Fatalf("queue %x, want %x", r.loot().q.items, want)
	}
	// The head is clicked: a scroll that falls now queues behind it.
	if got := r.pick(at(time.Second)); got != s1 {
		t.Fatalf("clicked %x, want %x", got, s1)
	}
	r.kill(mobID, lies(itemC, recipeTpl, 20), at(2*time.Second))
	if want := []int32{s1, s2, itemC, itemA, itemB}; !slices.Equal(r.loot().q.items, want) {
		t.Fatalf("queue %x after a click, want %x", r.loot().q.items, want)
	}

	// A head of adena clicked: a scroll that falls behind it queues second.
	r = newRig(t, nil)
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, adena, 20), at(0))
	r.kill(mobID, lies(itemB, adena, 20), at(0))
	if got := r.pick(at(time.Second)); got != itemA {
		t.Fatalf("clicked %x, want %x", got, itemA)
	}
	r.kill(mobID, lies(s1, recipeTpl, 20), at(2*time.Second))
	if want := []int32{itemA, s1, itemB}; !slices.Equal(r.loot().q.items, want) {
		t.Fatalf("queue %x with an adena head clicked, want %x", r.loot().q.items, want)
	}

	// A ground item of the keeper's takes the same place; the bot did not fight for it.
	r = newRig(t, func(p *botclient.Persona) { p.Loot.Ground = botclient.GroundAny })
	r.hooks.KeeperTakes = func(it GroundItem) bool { return it.TemplateID == stem }
	r.see(lies(itemA, adena, 20), at(0))
	r.see(lies(itemB, stem, 20), at(time.Second))
	r.loot().Rule(at(lootGrace + 2*time.Second))
	if want := []int32{itemB, itemA}; !slices.Equal(r.loot().q.items, want) {
		t.Errorf("ground queue %x, want the keeper's item %x first", r.loot().q.items, want)
	}
}

// TestWantedSurvivesAFight holds that a wanted head the bot clicked, then left
// for a fight that outlasted Loot.Timeout, is clicked again after it, while an
// item that is not wanted is given up as it always was.
func TestWantedSurvivesAFight(t *testing.T) {
	for _, tt := range []struct {
		name string
		tpl  int32
		want int32
	}{
		{"a recipe scroll", recipeTpl, itemA},
		{"adena", adena, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.fight(mobID, at(0))
			r.kill(mobID, lies(itemA, tt.tpl, 20), at(0))
			if got := r.pick(at(time.Second)); got != itemA {
				t.Fatalf("clicked %d, want %d", got, itemA)
			}
			// Another monster takes the bot for 30 s: the rule waits, and Queued
			// reads the queue the way combat does.
			for off := 2 * time.Second; off <= 32*time.Second; off += 3 * time.Second {
				r.fight(mobID+1, at(off))
				if _, ok := r.loot().Rule(at(off)); ok {
					t.Fatalf("the rule matches under attack at %v", off)
				}
				r.loot().Queued(at(off))
			}
			// The fight is won; the monster's own drop comes too.
			r.kill(mobID+1, lies(itemB, adena, 20), at(33*time.Second))
			ids, _ := r.clicks(34*time.Second, 20*time.Second)
			if tt.want == 0 {
				if slices.Contains(ids, itemA) {
					t.Errorf("clicked %x again after its time ran out in the fight: %x", itemA, ids)
				}
				return
			}
			if len(ids) == 0 || ids[0] != tt.want {
				t.Errorf("clicked %x after the fight, want %x first", ids, tt.want)
			}
		})
	}
}

// TestWantedWaitsOutALongWalk holds that the fight allowance is a restart of the
// time, not a lift of it: a wanted head clicked and then left unanswered past
// Loot.Timeout with no fight is given up like any other.
func TestWantedWaitsOutALongWalk(t *testing.T) {
	r := newRig(t, nil)
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, recipeTpl, 20), at(0))
	if got := r.pick(at(time.Second)); got != itemA {
		t.Fatalf("clicked %d, want %d", got, itemA)
	}
	if _, ok := r.loot().Rule(at(time.Second + r.p.Loot.Timeout + time.Second)); ok {
		t.Error("a wanted item is held past Loot.Timeout with no fight since its click")
	}
}

// TestWalkClear holds the walk to an item across the lake: an aggressive
// monster above what the bot fights that stands on the way leaves the item
// where it lies, the bot walking once the monster is gone or is one it
// fights; a monster off the line or without an aggro range holds nothing.
func TestWalkClear(t *testing.T) {
	n := testNavLake(t)
	shore := botclient.Point{X: 3500, Y: 500}
	edge := botclient.Point{X: 5010, Y: 500}
	for _, tt := range []struct {
		name string
		npc  int32
		pos  botclient.Point
		dead bool
		walk bool
	}{
		{"an aggressive monster far above the bot on the way", ogreNPC, botclient.Point{X: 4200, Y: 650}, false, false},
		{"the same, dead", ogreNPC, botclient.Point{X: 4200, Y: 650}, true, true},
		{"the same, off the line", ogreNPC, botclient.Point{X: 4200, Y: 1500}, false, true},
		{"one the bot fights, on the way", brawlNPC, botclient.Point{X: 4200, Y: 650}, false, true},
		{"a passive one above the bot", wolfNPC, botclient.Point{X: 4200, Y: 650}, false, true},
		{"none", 0, botclient.Point{}, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) { p.Loot.Radius = 3000 })
			r.onNav(n, shore)
			r.w.Self.SwimSpeed, r.w.Self.Level = 50, 20
			if tt.npc != 0 {
				r.w.Apply(botclient.NPCInfo{ObjectID: mobID + 7, NPCID: tt.npc, Attackable: true, Pos: tt.pos}, t0)
				if tt.dead {
					r.w.Apply(botclient.Die{ObjectID: mobID + 7}, t0)
				}
			}
			r.fight(mobID, at(0))
			pile := lies(itemA, adena, edge.X)
			pile.Pos = edge
			r.kill(mobID, pile, at(0))
			a, ok := r.loot().Rule(at(time.Second))
			if walked := ok && a.Kind() == botclient.ActMove; walked != tt.walk {
				t.Errorf("rule = %v kind %v, walks %v, want %v", ok, a.Kind(), walked, tt.walk)
			}
			if !tt.walk && len(r.loot().q.items) != 0 {
				t.Error("the item is still queued")
			}
		})
	}
}

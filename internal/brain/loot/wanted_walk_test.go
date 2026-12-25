package loot

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// ogreNear puts a monster of level 40 and aggro range 300 at pos, which the bot
// of level 20 would not fight.
func (r *rig) ogreNear(pos botclient.Point) {
	r.t.Helper()
	r.w.Self.Level = 20
	r.w.Apply(botclient.NPCInfo{ObjectID: mobID + 7, NPCID: ogreNPC, Attackable: true, Pos: pos}, t0)
}

// TestWalkClearOpenGround holds the guard on the ordinary walk: an item out of
// reach of a click on open ground (without geodata always) makes the server walk
// the bot to it, and the bot clicks it only when no aggressive monster the bot
// would not fight stands near the line; an item within reach is clicked
// whatever stands next to it, as it walks nowhere.
func TestWalkClearOpenGround(t *testing.T) {
	for _, geodata := range []bool{false, true} {
		for _, tt := range []struct {
			name  string
			itemX int32
			ogre  botclient.Point
			dead  bool
			click bool
		}{
			{"an aggressive monster near the line", 800, botclient.Point{X: 400, Y: 50}, false, false},
			{"the same, dead", 800, botclient.Point{X: 400, Y: 50}, true, true},
			{"the same, off the line", 800, botclient.Point{X: 400, Y: 900}, false, true},
			{"the item within reach of a click", 20, botclient.Point{X: 40, Y: 10}, false, true},
		} {
			name := tt.name + ", no geodata"
			if geodata {
				name = tt.name + ", on geodata"
			}
			t.Run(name, func(t *testing.T) {
				r := newRig(t, func(p *botclient.Persona) { p.Loot.Radius = 3000 })
				if geodata {
					r.onNav(testNavLake(t), botclient.Point{X: 3500, Y: 500})
				}
				base := botclient.Point{}
				if geodata {
					base = botclient.Point{X: 3500, Y: 500}
				}
				r.ogreNear(botclient.Point{X: base.X + tt.ogre.X, Y: base.Y + tt.ogre.Y})
				if tt.dead {
					r.w.Apply(botclient.Die{ObjectID: mobID + 7}, t0)
				}
				r.fight(mobID, at(0))
				it := lies(itemA, adena, base.X+tt.itemX)
				it.Pos.Y = base.Y
				r.kill(mobID, it, at(0))
				if clicked := r.pick(at(time.Second)) == itemA; clicked != tt.click {
					t.Errorf("clicked = %v, want %v", clicked, tt.click)
				}
			})
		}
	}
}

// TestWantedSetAsideComesBack holds that an item the walk to which an
// aggressive monster blocks is not lost when it is wanted: it waits aside while
// the items behind it go on, and is clicked once the monster is gone. An item
// nobody wants is left where it lies, as it always was.
func TestWantedSetAsideComesBack(t *testing.T) {
	for _, tt := range []struct {
		name string
		tpl  int32
		back bool
	}{
		{"a recipe scroll", recipeTpl, true},
		{"adena", adena, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) { p.Loot.Radius = 3000 })
			r.ogreNear(botclient.Point{X: 400, Y: 50})
			r.fight(mobID, at(0))
			r.kill(mobID, lies(itemA, tt.tpl, 800), at(0))
			r.kill(mobID, lies(itemB, adena, 10), at(0))

			// The first item lies behind the monster: nothing is clicked for it,
			// and the next goes on in the same second.
			if _, ok := r.loot().Rule(at(time.Second)); ok {
				t.Fatal("the rule acts on an item behind an aggressive monster")
			}
			if got := r.pick(at(time.Second + 100*time.Millisecond)); got != itemB {
				t.Fatalf("clicked %x, want the item that lies in reach, %x", got, itemB)
			}
			r.feed(botclient.GetItem{ObjectID: itemB, PickerID: selfID}, at(2*time.Second))
			r.feed(botclient.DeleteObject{ObjectID: itemB}, at(2*time.Second))
			if ids, _ := r.clicks(4*time.Second, 10*time.Second); len(ids) != 0 {
				t.Fatalf("clicked %x with the monster still on the way", ids)
			}

			r.w.Apply(botclient.Die{ObjectID: mobID + 7}, at(15*time.Second))
			ids, _ := r.clicks(16*time.Second, 10*time.Second)
			var want []int32
			if tt.back {
				want = []int32{itemA}
			}
			// The click repeats every 3 s until the item is picked up.
			if got := slices.Compact(ids); !slices.Equal(got, want) {
				t.Errorf("clicked %x after the monster died, want %x", got, want)
			}
			if tt.back && !r.loot().Own(itemA) {
				t.Error("the item set aside came back no drop of the bot's kill")
			}
		})
	}
}

// TestWantedSetAsideForgotten holds that an item set aside leaves the record
// with the ground: taken by another, left behind by the bot's warp, or gone from
// the world without the loot seeing the event.
func TestWantedSetAsideForgotten(t *testing.T) {
	for _, ev := range []botclient.Event{
		botclient.DeleteObject{ObjectID: itemA},
		botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 9000}},
		nil,
	} {
		r := newRig(t, func(p *botclient.Persona) { p.Loot.Radius = 3000 })
		r.ogreNear(botclient.Point{X: 400, Y: 50})
		r.fight(mobID, at(0))
		r.kill(mobID, lies(itemA, recipeTpl, 800), at(0))
		r.loot().Rule(at(time.Second))
		if len(r.loot().q.aside) != 1 {
			t.Fatalf("the scroll was not set aside: %v", r.loot().q.aside)
		}
		if ev == nil {
			r.w.Apply(botclient.DeleteObject{ObjectID: itemA}, at(2*time.Second))
			r.loot().Rule(at(2 * time.Second))
		} else {
			r.feed(ev, at(2*time.Second))
		}
		if len(r.loot().q.aside) != 0 {
			t.Errorf("%T leaves %v aside", ev, r.loot().q.aside)
		}
	}
}

// TestWantedScrollBeforeMaterials holds the order in a workshop's party, whose
// keeper takes every ingredient: a recipe scroll that fell last stands first of
// ten, the materials keep their order behind it, and a head already clicked
// keeps its place.
func TestWantedScrollBeforeMaterials(t *testing.T) {
	const scroll, scroll2 = int32(0x30000100), int32(0x30000101)
	newKeeper := func() *rig {
		r := newRig(t, nil)
		r.hooks.KeeperTakes = func(it GroundItem) bool { return it.TemplateID == stem }
		r.fight(mobID, at(0))
		return r
	}
	var stacks []int32
	r := newKeeper()
	for i := range 9 {
		id := int32(0x30000200 + i)
		stacks = append(stacks, id)
		r.kill(mobID, lies(id, stem, 20), at(0))
	}
	r.kill(mobID, lies(scroll, recipeTpl, 20), at(0))
	r.kill(mobID, lies(scroll2, recipeTpl, 20), at(0))
	if want := slices.Concat([]int32{scroll, scroll2}, stacks); !slices.Equal(r.loot().q.items, want) {
		t.Errorf("queue %x, want the scrolls first, %x", r.loot().q.items, want)
	}

	// With a material clicked as the head, the scroll queues behind that head only.
	r = newKeeper()
	r.kill(mobID, lies(itemA, stem, 20), at(0))
	r.kill(mobID, lies(itemB, stem, 20), at(0))
	if got := r.pick(at(time.Second)); got != itemA {
		t.Fatalf("clicked %x, want %x", got, itemA)
	}
	r.kill(mobID, lies(scroll, recipeTpl, 20), at(2*time.Second))
	if want := []int32{itemA, scroll, itemB}; !slices.Equal(r.loot().q.items, want) {
		t.Errorf("queue %x with a head clicked, want %x", r.loot().q.items, want)
	}
}

// TestWantedSetAsideWaitsOutOfRadius holds that an item set aside is queued
// again only within Loot.Radius of the bot: one the bot has moved away from
// stays aside, and comes back when the bot is near again.
func TestWantedSetAsideWaitsOutOfRadius(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) { p.Loot.Radius = 3000 })
	r.ogreNear(botclient.Point{X: 400, Y: 50})
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, recipeTpl, 800), at(0))
	r.loot().Rule(at(time.Second))
	r.w.Apply(botclient.Die{ObjectID: mobID + 7}, at(2*time.Second))
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: -5000}, Fast: true}, at(2*time.Second))
	if ids, _ := r.clicks(3*time.Second, 5*time.Second); len(ids) != 0 {
		t.Fatalf("clicked %x from outside the loot radius", ids)
	}
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 700}, Fast: true}, at(9*time.Second))
	if got := r.pick(at(10 * time.Second)); got != itemA {
		t.Errorf("clicked %x back within the radius, want %x", got, itemA)
	}
}

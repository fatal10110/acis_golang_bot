package loot

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// pickAll plays the rule every 300 ms and returns the items it clicked in order, each
// picked up as the server answers.
func (r *rig) pickAll(n int) []int32 {
	r.t.Helper()
	var got []int32
	for now := time.Second; len(got) < n && now < time.Minute; now += 300 * time.Millisecond {
		if id := r.pick(at(now)); id != 0 {
			got = append(got, id)
			r.feed(botclient.GetItem{ObjectID: id, PickerID: selfID}, at(now))
			r.feed(botclient.DeleteObject{ObjectID: id}, at(now))
		}
	}
	return got
}

// TestWantedProjectAndDemandItemsFirst holds #1555: with ten stacks of a corpse and an
// ingredient of the bot's project (or an item the market asks for) among them, the item is
// clicked first, behind a recipe scroll, whatever its place in the drop; a hook that answers
// false for it, or no hook, leaves the drop order.
func TestWantedProjectAndDemandItemsFirst(t *testing.T) {
	const scroll, item = int32(0x30000100), int32(0x30000101)
	for _, tt := range []struct {
		name  string
		hooks func(*Hooks)
		first bool
	}{
		{name: "project", hooks: func(h *Hooks) { h.ProjectWants = func(id int32) bool { return id == oreTpl } }, first: true},
		{name: "demand", hooks: func(h *Hooks) { h.DemandWants = func(id int32) bool { return id == oreTpl } }, first: true},
		{name: "neither wants it", hooks: func(h *Hooks) {
			h.ProjectWants = func(int32) bool { return false }
			h.DemandWants = func(int32) bool { return false }
		}},
		{name: "no hook", hooks: func(*Hooks) {}},
	} {
		for _, place := range []int{0, 5, 9} {
			r := newRig(t, nil)
			tt.hooks(&r.hooks)
			r.fight(mobID, at(0))
			var stacks []int32
			for i := range 10 {
				it := lies(int32(0x30000200+i), adena, 20)
				if i == place {
					it = lies(item, oreTpl, 20)
				} else {
					stacks = append(stacks, it.ObjectID)
				}
				r.kill(mobID, it, at(0))
			}
			r.kill(mobID, lies(scroll, recipeTpl, 20), at(0))
			got := r.pickAll(11)
			want := append([]int32{scroll}, stacks...)
			if tt.first {
				want = slices.Insert(want, 1, item)
			} else {
				want = slices.Insert(want, 1+place, item)
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s, item dropped %dth: clicked %x, want %x", tt.name, place, got, want)
			}
		}
	}
}

// TestWantedProjectAndDemandItemsCount holds that the wanted counter takes the new hooks up
// with no counter of its own, and a ground item of others takes no part: the pickup policy
// is not widened (#1391).
func TestWantedProjectAndDemandItemsCount(t *testing.T) {
	r := newRig(t, nil)
	r.hooks.DemandWants = func(id int32) bool { return id == oreTpl }
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, oreTpl, 20), at(0))
	r.kill(mobID, lies(itemB, adena, 20), at(0))
	r.wantCounts(story(2, 2, 0, 0, 0), story(0, 0, 0, 0, 0), story(1, 1, 0, 0, 0))

	r = newRig(t, nil)
	r.hooks.ProjectWants = func(id int32) bool { return id == oreTpl }
	r.see(lies(itemA, oreTpl, 20), at(0))
	r.loot().Rule(at(lootGrace + time.Second))
	if len(r.loot().q.items) != 0 {
		t.Errorf("queue %x: a project ingredient lying from others' kills is no pickup", r.loot().q.items)
	}
}

// TestFitsNearFullBagWanted holds that the last places of a nearly full bag admit an item the
// project or the market wants (#1555), and not one of another kind.
func TestFitsNearFullBagWanted(t *testing.T) {
	junk := botclient.GroundItem{ObjectID: itemA, TemplateID: stem, Count: 3}
	for _, tt := range []struct {
		name  string
		held  int
		hooks Hooks
		want  bool
	}{
		{name: "five places free: nothing wants it", held: 75},
		{name: "five places free: the project", held: 75, hooks: Hooks{ProjectWants: func(int32) bool { return true }}, want: true},
		{name: "one place free: the market", held: 79, hooks: Hooks{DemandWants: func(int32) bool { return true }}, want: true},
		{name: "no place free: the market", held: 80, hooks: Hooks{DemandWants: func(int32) bool { return true }}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil)
			r.hooks = tt.hooks
			r.w.Self.InvLimit = 80
			items := []botclient.Item{{ObjectID: 0x50000000, TemplateID: adena, Count: 100}}
			for i := range int32(tt.held - 1) {
				items = append(items, botclient.Item{ObjectID: 0x50000001 + i, TemplateID: 3000 + i, Count: 1})
			}
			r.w.Apply(botclient.ItemList{Items: items}, t0)
			if got := r.loot().Fits(junk); got != tt.want {
				t.Fatalf("Fits = %v, want %v", got, tt.want)
			}
		})
	}
}

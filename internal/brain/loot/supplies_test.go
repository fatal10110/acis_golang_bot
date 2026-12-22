package loot

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

const (
	keptTpl = int32(3)
	soeObj  = int32(0x40000002)
)

// TestGroundLeavesSupplies holds the room a ground item the bot did not fight
// for leaves for the supplies it lacks (#573), with the real use meter: the
// default persona wants 20 potions and 2 Scrolls of Escape under 45 percent of
// the weight limit (100000), the item weighs 20 a unit and 50 of it 1000.
func TestGroundLeavesSupplies(t *testing.T) {
	for _, tt := range []struct {
		name string
		have func(r *rig)
		load int32
		id   int32
		own  bool
		want bool
	}{
		{name: "room for the item and the scrolls", have: potions(20), load: 43760, id: stem, want: true},
		{name: "the item takes the scrolls' room", have: potions(20), load: 43761, id: stem},
		{name: "one scroll short", have: func(r *rig) { potions(20)(r); r.give(soeObj, scrollOfEscape, 1) }, load: 43880, id: stem, want: true},
		{name: "no supply short", have: func(r *rig) { potions(20)(r); r.give(soeObj, scrollOfEscape, 2) }, load: 60000, id: stem, want: true},
		{name: "an item it keeps", have: potions(20), load: 60000, id: keptTpl, want: true},
		{name: "its own kill's drop", have: potions(20), load: 60000, id: stem, own: true, want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, func(p *botclient.Persona) {
				p.Loot.Ground, p.Loot.StopAbove = botclient.GroundAny, 100
				p.Shop.Keep = []int32{keptTpl}
			})
			r.withMeter()
			tt.have(r)
			r.w.Self.MaxLoad, r.w.Self.Load = 100000, tt.load
			it := lies(itemA, tt.id, 900)
			it.Count = 50
			if tt.own {
				r.fight(mobID, t0)
			}
			r.kill(mobID, it, t0)
			if got := r.pick(at(lootGrace)) == itemA; got != tt.want {
				t.Fatalf("the rule takes the item = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestGroundLeavesSuppliesRecheck holds that an item left for want of room is
// taken once its grace has run again after the supplies are carried.
func TestGroundLeavesSuppliesRecheck(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) { p.Loot.Ground, p.Loot.StopAbove = botclient.GroundAny, 100 })
	r.withMeter()
	potions(20)(r)
	r.w.Self.MaxLoad, r.w.Self.Load = 100000, 50000
	it := lies(itemA, stem, 900)
	it.Count = 50
	r.see(it, t0)
	now := at(lootGrace)
	if got := r.pick(now); got != 0 {
		t.Fatalf("the rule clicks %d while the scrolls lack the room, want 0", got)
	}
	r.give(soeObj, scrollOfEscape, 2)
	if got := r.pick(now.Add(lootGrace - 1)); got != 0 {
		t.Fatalf("the rule clicks %d before the item's grace, want 0", got)
	}
	if got := r.pick(now.Add(lootGrace)); got != itemA {
		t.Fatalf("the rule clicks %d once the scrolls are carried, want %d", got, itemA)
	}
}

// potions is the bag with n potions the persona drinks.
func potions(n int32) func(*rig) {
	return func(r *rig) { r.give(3, potion, n) }
}

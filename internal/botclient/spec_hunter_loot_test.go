package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the hunter's loot: what it picks up, and what it drops when
// it cannot walk for its load.

// The items the overweight hunter carries, and their templates.
const (
	lightObj      int32 = 0x30000030
	moreObj       int32 = 0x30000033
	heavyObj      int32 = 0x30000031
	lightTpl      int32 = 1864
	heavyTpl      int32 = 1869
	hunterMaxLoad int32 = 1000
)

// Features: loot, combat.
//
// The hunter picks up what its own kill drops.
func TestSpecHunterLootTakesItsKill(t *testing.T) {
	s := newHunter(t, hunterConfig(t), wolf(wolfID, 40))
	s.feed(hitBy(wolfID)...)
	s.feed(botclient.Die{ObjectID: wolfID}, dropped(wolfID, lies(lootA, adenaTemplate, 20)))
	s.want(10*time.Second, "loot", click(lootA))
}

// Features: loot.
//
// Of what it did not fight for, the hunter takes what is near enough and its
// own to use: not an item beyond its radius, nor one no persona keeps.
func TestSpecHunterLootGround(t *testing.T) {
	for _, tt := range []struct {
		name    string
		tpl, x  int32
		pickups int
	}{
		{name: "adena near", tpl: adenaTemplate, x: 500, pickups: 1},
		{name: "adena beyond the radius", tpl: adenaTemplate, x: 1500},
		{name: "a resource it does not keep", tpl: stemTemplate, x: 500},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newHunter(t, hunterConfig(t))
			s.feed(seen(lies(lootA, tt.tpl, tt.x)))
			if got := len(s.pickups(30 * time.Second)); got != tt.pickups {
				t.Fatalf("picked up %d items, want %d", got, tt.pickups)
			}
		})
	}
}

// Features: loot.
//
// A loaded hunter leaves the ground alone.
func TestSpecHunterLootStopsWhenLoaded(t *testing.T) {
	for _, tt := range []struct {
		name    string
		load    int32
		pickups int
	}{
		{name: "light", load: 600, pickups: 1},
		{name: "loaded", load: 700},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ui := hunter()
			ui.Load, ui.MaxLoad = tt.load, hunterMaxLoad
			s := newSpec(t, hunterConfig(t))
			s.enter(ui)
			s.feed(seen(lies(lootA, adenaTemplate, 40)))
			if got := len(s.pickups(30 * time.Second)); got != tt.pickups {
				t.Fatalf("picked up %d items, want %d", got, tt.pickups)
			}
		})
	}
}

// overweightHunter is a hunter at load, out of a maximum of 1000, carrying a
// light stack and a heavy one.
func overweightHunter(t *testing.T, load int32, sight ...botclient.Event) *spec {
	t.Helper()
	cfg := hunterConfig(t)
	botclient.SetWeights(cfg.Travel, map[int32]int32{lightTpl: 1, heavyTpl: 100})
	ui := hunter()
	ui.Load, ui.MaxLoad = load, hunterMaxLoad
	s := newSpec(t, cfg)
	s.enter(append([]botclient.Event{ui}, sight...)...)
	s.feed(itemGained(lightObj, lightTpl, 3), itemGained(heavyObj, heavyTpl, 5))
	return s
}

// Features: loot.
//
// A hunter too loaded to move drops its heaviest stack where it stands; one
// that can move drops nothing.
func TestSpecHunterOverweightDrops(t *testing.T) {
	drop := botwire.ClientRequestDropItem{ObjectID: heavyObj, Count: 5}
	for _, tt := range []struct {
		name  string
		load  int32
		drops bool
	}{
		{name: "immobile", load: 1000, drops: true},
		{name: "slowed", load: 900},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := overweightHunter(t, tt.load)
			if !tt.drops {
				if got := countFrames[botwire.ClientRequestDropItem](s.framesFor(10 * time.Second)); got != 0 {
					t.Fatalf("dropped %d stacks", got)
				}
				return
			}
			s.want(5*time.Second, "overweight", drop)
		})
	}
}

// Features: loot.
//
// The hunter goes on dropping until it is under the half-speed band, and
// starts nothing else meanwhile: hurt as it is, it sits only after.
func TestSpecHunterOverweightSheds(t *testing.T) {
	s := overweightHunter(t, 1000)
	s.want(5*time.Second, "overweight", botwire.ClientRequestDropItem{ObjectID: heavyObj, Count: 5})
	// Still slowed: it holds the rest for HP back and drops the next stack.
	ui := hunter()
	ui.Load, ui.MaxLoad, ui.HP = 700, hunterMaxLoad, 10
	s.feed(ui, botclient.InventoryUpdate{Changes: []botclient.ItemChange{{
		State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: heavyObj, TemplateID: heavyTpl},
	}}})
	s.want(10*time.Second, "overweight", botwire.ClientRequestDropItem{ObjectID: lightObj, Count: 3})
	// Under half speed it sheds no more, whatever it still picks up.
	ui.Load = 600
	s.feed(ui, itemGained(moreObj, heavyTpl, 1))
	s.want(10*time.Second, "rest", sitToggle)
	if got := countFrames[botwire.ClientRequestDropItem](s.framesFor(10 * time.Second)); got != 0 {
		t.Fatalf("%d more drops under half speed", got)
	}
}

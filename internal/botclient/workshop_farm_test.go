package botclient

import (
	"testing"
	"time"
)

// TestWorkshopFarms checks the farm path's predicate (#901): a workshop
// with no target's recipe in its book and no scroll it can register in
// reach farms; a learned target, or a learnable scroll carried or stored,
// keeps the rotation; a scroll above its craft level, or one refused, does
// not.
func TestWorkshopFarms(t *testing.T) {
	tests := []struct {
		name string
		edit func(b *Brain)
		want bool
	}{
		{name: "an empty book", want: true},
		{name: "a learned target", edit: func(b *Brain) { b.world.Recipes.Dwarven = []int32{wsSwordRcp} }},
		{name: "a learnable scroll carried", edit: func(b *Brain) {
			b.world.Inventory.Items[0x2a01] = lootStack(0x2a01, wsHelmScroll, 1)
		}},
		{name: "a learnable scroll stored", edit: func(b *Brain) {
			b.wh.private.Contents = []WarehouseItem{{TemplateID: wsSwordScroll, Count: 1}}
		}},
		{name: "a scroll above the craft level carried", edit: func(b *Brain) {
			b.world.Inventory.Items[0x2a01] = lootStack(0x2a01, wsShieldScroll, 1)
		}, want: true},
		{name: "a refused scroll carried", edit: func(b *Brain) {
			b.world.Inventory.Items[0x2a01] = lootStack(0x2a01, wsHelmScroll, 1)
			b.ws.refused = map[int32]bool{wsHelmScroll: true}
		}, want: true},
		{name: "no workshop", edit: func(b *Brain) { b.persona.Workshop = WorkshopPolicy{} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newWorkshopBrain(t, time.Hour, time.Hour, soeStack(2))
			b.world.Recipes.Dwarven = nil
			if tt.edit != nil {
				tt.edit(b)
			}
			if got := b.workshopFarms(at(time.Second)); got != tt.want {
				t.Fatalf("workshopFarms = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestWorkshopFarmOffered: a posted sale hand-over naming the workshop of a
// scroll it buys keeps the scroll in reach, so an empty book waits for it
// in its rotation.
func TestWorkshopFarmOffered(t *testing.T) {
	p := newSalePair(t, 4, saleListing)
	p.ws.world.Recipes.Dwarven = nil
	if p.ws.scrollInReach(at(time.Second)) {
		t.Fatal("in reach before the post")
	}
	if _, ok := p.cust.ruleHandover(at(time.Second)); !ok {
		t.Fatal("no post")
	}
	if !p.ws.scrollInReach(at(2 * time.Second)) {
		t.Fatal("the posted sale is not in reach")
	}
}

// TestWorkshopFarmPath walks an empty-book workshop's farm path (#901): in
// town its town spell runs its steps, and at the sessions step with no
// store session to run it ends at once: the hunting spell starts and the
// bot claims a spot. Its hunting spell over, it takes no workshop supply
// trip. With a recipe in its book the same town spell holds to its end, and
// the spell's end sends it home.
func TestWorkshopFarmPath(t *testing.T) {
	const hunt, townSpell = 30 * time.Minute, 20 * time.Minute
	for _, book := range []bool{false, true} {
		b := newWorkshopBrain(t, hunt, townSpell, soeStack(2))
		if !book {
			b.world.Recipes.Dwarven = nil
		}
		b.leaveSpot()
		start := at(time.Second)
		b.townSpell(start)
		b.ws.step = wsSessions
		now := start.Add(time.Minute)
		_, _ = b.ruleSpot(now)
		if book {
			if !b.ws.town || b.spot.held {
				t.Fatalf("book: cycle %+v spot held %v, want the town spell held", b.ws, b.spot.held)
			}
			continue
		}
		if b.ws.town || b.ws.until != now.Add(hunt) || !b.spot.held {
			t.Fatalf("empty book: cycle %+v spot held %v, want the hunting spell until %v with a spot", b.ws, b.spot.held, now.Add(hunt))
		}
		b.spot.arrived = true
		b.supplyTrip.checkAt = time.Time{}
		if c := b.supplyDue(now.Add(hunt)); c == causeWorkshop {
			t.Fatal("empty book: hunting spell over sends the bot home on the workshop cause")
		}
		if b.huntOver(now.Add(hunt)) {
			t.Fatal("empty book: huntOver at the spell's end")
		}
	}
}

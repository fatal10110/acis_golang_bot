package enchant

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
)

// TestPlan holds what the rule enchants first and with which scroll: the weapon, then the
// armor piece in slot order (a score of 0 with no gear model: the body piece first), each
// with a scroll of its grade and kind, plain and crystal scrolls before blessed ones, each
// below its cap: the safe level, +4 for a full-body armor, none with Risk.
func TestPlan(t *testing.T) {
	tests := []struct {
		name       string
		risk       bool
		worn       []piece
		items      []botclient.Item
		wantScroll int32
		wantTarget int32
	}{
		{name: "the weapon first", worn: []piece{body, weapon, feet}, items: []botclient.Item{scrolls(scrollObj, scrollWeaponD, 3), scrolls(scrollTwo, scrollArmorD, 3)}, wantScroll: scrollWeaponD, wantTarget: swordObj},
		{name: "an armor scroll goes on armor", worn: []piece{weapon, body, feet}, items: []botclient.Item{scrolls(scrollObj, scrollArmorD, 3)}, wantScroll: scrollArmorD, wantTarget: mailObj},
		{name: "the body piece first on a tie", worn: []piece{feet, body}, items: []botclient.Item{scrolls(scrollObj, scrollArmorD, 3)}, wantScroll: scrollArmorD, wantTarget: mailObj},
		{name: "a weapon scroll leaves the armor alone", worn: []piece{body}, items: []botclient.Item{scrolls(scrollObj, scrollWeaponD, 3)}},
		{name: "a scroll of another grade", worn: []piece{weapon}, items: []botclient.Item{scrolls(scrollObj, scrollWeaponC, 3)}},
		{name: "the plain scroll before the blessed one", worn: []piece{weapon}, items: []botclient.Item{scrolls(scrollObj, scrollWeaponBlessedD, 3), scrolls(scrollTwo, scrollWeaponD, 1)}, wantScroll: scrollWeaponD, wantTarget: swordObj},
		{name: "only blessed ones", worn: []piece{weapon}, items: []botclient.Item{scrolls(scrollObj, scrollWeaponBlessedD, 3)}, wantScroll: scrollWeaponBlessedD, wantTarget: swordObj},
		{name: "a piece at the safe level", worn: []piece{weapon.at(3), body}, items: []botclient.Item{scrolls(scrollObj, scrollWeaponD, 3), scrolls(scrollTwo, scrollArmorD, 3)}, wantScroll: scrollArmorD, wantTarget: mailObj},
		{name: "every piece at the safe level", worn: []piece{weapon.at(3), body.at(4), feet.at(3)}, items: []botclient.Item{scrolls(scrollObj, scrollWeaponD, 3), scrolls(scrollTwo, scrollArmorD, 3)}},
		{name: "a full-body armor goes to +4", worn: []piece{body.at(3)}, items: []botclient.Item{scrolls(scrollObj, scrollArmorD, 3)}, wantScroll: scrollArmorD, wantTarget: mailObj},
		{name: "past the safe level with Risk", risk: true, worn: []piece{weapon.at(9)}, items: []botclient.Item{scrolls(scrollObj, scrollWeaponD, 3)}, wantScroll: scrollWeaponD, wantTarget: swordObj},
		{name: "a scroll with a count of 0", worn: []piece{weapon}, items: []botclient.Item{scrolls(scrollObj, scrollWeaponD, 0)}},
		{name: "nothing worn", items: []botclient.Item{scrolls(scrollObj, scrollWeaponD, 3)}},
		{name: "a piece the server does not enchant", worn: []piece{{swordObj, 6611, rightHandSlot, 0}}, items: []botclient.Item{scrolls(scrollObj, scrollWeaponD, 3)}},
		{name: "a piece the map does not know", worn: []piece{{swordObj, 1, rightHandSlot, 0}}, items: []botclient.Item{scrolls(scrollObj, scrollWeaponD, 3)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.risk, tt.worn, tt.items...)
			scroll, target, ok := r.e.plan()
			if ok != (tt.wantScroll != 0) || scroll.TemplateID != tt.wantScroll || target.ObjectID != tt.wantTarget {
				t.Errorf("plan = scroll %d target %d %v, want scroll %d target %d", scroll.TemplateID, target.ObjectID, ok, tt.wantScroll, tt.wantTarget)
			}
		})
	}
	t.Run("no travel map", func(t *testing.T) {
		r := newRig(t, false, []piece{weapon}, scrolls(scrollObj, scrollWeaponD, 3))
		r.cfg.Travel = nil
		if _, _, ok := r.e.plan(); ok {
			t.Error("a plan with no travel map")
		}
	})
}

// TestExchange plays one exchange to its end: the scroll's UseItem, the server's
// ChooseInventoryItem, the request, EnchantResult, and the InventoryUpdate that shows the
// new level, after which the next exchange starts on the piece at its new level.
func TestExchange(t *testing.T) {
	r := newRig(t, false, []piece{weapon}, scrolls(scrollObj, scrollWeaponD, 3))
	a, ok := r.rule(at(time.Second))
	if !ok || a.Kind() != botclient.ActUseItem || a.Item() != scrollWeaponD || a.Object() != 0 {
		t.Fatalf("first frame %v %v item %d, want the scroll's UseItem", a.Kind(), ok, a.Item())
	}
	if !r.e.Active() {
		t.Fatal("the exchange is not under way once the scroll is used")
	}
	if a, ok := r.rule(at(2 * time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Fatalf("while the selection is awaited %v %v, want a wait", a.Kind(), ok)
	}
	r.e.Chosen(botclient.ChooseInventoryItem{ScrollItemID: scrollWeaponD})
	a, ok = r.rule(at(3 * time.Second))
	if !ok || a.Kind() != botclient.ActEnchant || string(a.Payload()) != string(botwire.EncodeRequestEnchantItem(swordObj)) {
		t.Fatalf("after the selection %v %v, want the request for the sword", a.Kind(), ok)
	}
	if a, ok := r.rule(at(4 * time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Fatalf("while the result is awaited %v %v, want a wait", a.Kind(), ok)
	}
	r.e.Result(botclient.EnchantResult{Code: botclient.EnchantSuccess}, at(5*time.Second))
	if a, ok := r.rule(at(6 * time.Second)); !ok || a.Kind() != botclient.ActHold {
		t.Fatalf("while the inventory settles %v %v, want a wait", a.Kind(), ok)
	}
	r.set(weapon.at(1))
	a, ok = r.rule(at(7 * time.Second))
	if !ok || a.Kind() != botclient.ActUseItem || r.e.level != 1 || !r.e.retryAt.IsZero() {
		t.Fatalf("after the inventory %v %v level %d, want the next scroll at +1 and no back-off", a.Kind(), ok, r.e.level)
	}
}

// TestStopsAtTheSafeLevel holds that a weapon at +3 and a body armor at +4 take no more.
func TestStopsAtTheSafeLevel(t *testing.T) {
	r := newRig(t, false, []piece{weapon.at(3), body.at(4)}, scrolls(scrollObj, scrollWeaponD, 3), scrolls(scrollTwo, scrollArmorD, 3))
	if a, ok := r.rule(at(time.Second)); ok {
		t.Fatalf("frame %v at the safe levels", a.Kind())
	}
}

// TestBackOffs holds every way an exchange ends for RetryAfter: a silence on the scroll or
// on the request, a result other than a success, a selection cancelled before the request,
// and the target's level changed meanwhile; a target gone is sent anyway.
func TestBackOffs(t *testing.T) {
	retry := 5 * time.Minute
	used := func(t *testing.T) *rig {
		r := newRig(t, false, []piece{weapon}, scrolls(scrollObj, scrollWeaponD, 3))
		if a, ok := r.rule(at(time.Second)); !ok || a.Kind() != botclient.ActUseItem {
			t.Fatalf("no UseItem: %v %v", a.Kind(), ok)
		}
		return r
	}
	chosen := func(t *testing.T) *rig {
		r := used(t)
		r.e.Chosen(botclient.ChooseInventoryItem{ScrollItemID: scrollWeaponD})
		return r
	}
	t.Run("a silence on the scroll", func(t *testing.T) {
		r := used(t)
		if _, ok := r.rule(at(time.Second + replyTimeout - time.Millisecond)); !ok || !r.e.Active() {
			t.Fatal("gave up before the timeout")
		}
		if _, ok := r.rule(at(time.Second + replyTimeout)); ok || r.e.Active() || r.e.retryAt != at(time.Second+replyTimeout+retry) {
			t.Fatalf("active %v retry %v, want a back-off of RetryAfter from the timeout", r.e.Active(), r.e.retryAt)
		}
	})
	t.Run("a silence on the request", func(t *testing.T) {
		r := chosen(t)
		r.rule(at(2 * time.Second))
		if _, ok := r.rule(at(2*time.Second + replyTimeout)); ok || r.e.Active() || r.e.retryAt.IsZero() {
			t.Fatal("the unanswered request did not end the exchange")
		}
	})
	t.Run("a result other than a success", func(t *testing.T) {
		r := chosen(t)
		r.rule(at(2 * time.Second))
		r.e.Result(botclient.EnchantResult{Code: 2}, at(3*time.Second))
		if r.e.Active() || r.e.retryAt != at(3*time.Second+retry) {
			t.Fatalf("active %v retry %v, want a back-off of RetryAfter", r.e.Active(), r.e.retryAt)
		}
	})
	t.Run("a cancelled selection", func(t *testing.T) {
		r := chosen(t)
		r.e.Result(botclient.EnchantResult{Code: botclient.EnchantCancelled}, at(2*time.Second))
		if r.e.Active() || r.e.retryAt.IsZero() {
			t.Fatal("a cancelled selection left the exchange on")
		}
	})
	t.Run("a cancel of an older selection", func(t *testing.T) {
		r := used(t)
		r.e.Result(botclient.EnchantResult{Code: botclient.EnchantCancelled}, at(2*time.Second))
		if r.e.step != stepUsed {
			t.Fatal("a cancel before the selection ended the exchange")
		}
	})
	t.Run("the level changed", func(t *testing.T) {
		r := chosen(t)
		r.set(weapon.at(1))
		if a, ok := r.rule(at(2 * time.Second)); ok || r.e.Active() || r.e.retryAt.IsZero() {
			t.Fatalf("frame %v %v, want the scroll kept and a back-off", a.Kind(), ok)
		}
	})
	t.Run("the target gone", func(t *testing.T) {
		r := chosen(t)
		r.world.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: weapon.item()}}}, t0)
		a, ok := r.rule(at(2 * time.Second))
		if !ok || a.Kind() != botclient.ActEnchant || string(a.Payload()) != string(botwire.EncodeRequestEnchantItem(swordObj)) {
			t.Fatalf("frame %v %v, want the request sent anyway", a.Kind(), ok)
		}
	})
	t.Run("a success the inventory never shows", func(t *testing.T) {
		r := chosen(t)
		r.rule(at(2 * time.Second))
		r.e.Result(botclient.EnchantResult{Code: botclient.EnchantSuccess}, at(3*time.Second))
		if _, ok := r.rule(at(3*time.Second + replyTimeout)); ok || r.e.Active() || r.e.retryAt.IsZero() {
			t.Fatal("a settling that never came did not end")
		}
	})
	t.Run("a result with nothing requested", func(t *testing.T) {
		r := used(t)
		r.e.Result(botclient.EnchantResult{Code: botclient.EnchantSuccess}, at(2*time.Second))
		if r.e.step != stepUsed {
			t.Fatal("a result of nobody's request moved the exchange")
		}
	})
	t.Run("a selection of another scroll", func(t *testing.T) {
		r := used(t)
		r.e.Chosen(botclient.ChooseInventoryItem{ScrollItemID: scrollArmorD})
		if r.e.step != stepUsed {
			t.Fatal("another scroll's selection moved the exchange")
		}
	})
}

// TestFree holds when the rule starts nothing: in a fight, sitting, dead, attacked, with a
// store or a trade open, a gear UseItem awaiting its answer or out of town; and the
// RetryAfter after an exchange that could not finish.
func TestFree(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
		want  bool
	}{
		{name: "in town", want: true},
		{name: "in combat", setup: func(r *rig) { r.world.Self.InCombat = true }},
		{name: "sitting", setup: func(r *rig) { r.world.Self.Sitting = true }},
		{name: "dead", setup: func(r *rig) { r.world.Self.HP = 0 }},
		{name: "a store open", setup: func(r *rig) { r.store = true }},
		{name: "a trade open", setup: func(r *rig) { r.world.Trade.PartnerID = 7 }},
		{name: "attacked", setup: func(r *rig) {
			r.e.d.Combat = combat.New(combat.Deps{World: r.world, Persona: r.e.d.Persona})
			r.world.Apply(botclient.NPCInfo{ObjectID: 0x20000001, NPCID: 20001, Attackable: true, Pos: botclient.Point{X: 100}}, t0)
			r.world.Attackers = map[int32]*botclient.Attacker{0x20000001: {Damage: 5, Last: at(time.Second)}}
		}},
		{name: "a gear UseItem awaited", setup: func(r *rig) {
			g := gear.New(gear.Deps{World: r.world, Persona: r.e.d.Persona, Cfg: r.cfg})
			var a botclient.Action
			a.SetKind(botclient.ActUseItem)
			a.SetObject(swordObj)
			g.Sent(a, at(time.Second))
			r.e.d.Gear = g
		}},
		{name: "out of town", setup: func(r *rig) {
			r.world.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 20000}, Fast: true}, t0)
		}},
		{name: "no store hook", setup: func(r *rig) { r.e.Hooks().StoreActive = nil }, want: true},
		{name: "backing off", setup: func(r *rig) { r.e.retryAt = at(time.Minute) }},
		{name: "the back-off over", setup: func(r *rig) { r.e.retryAt = at(time.Second) }, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, false, []piece{weapon}, scrolls(scrollObj, scrollWeaponD, 3))
			if tt.setup != nil {
				tt.setup(r)
			}
			a, ok := r.rule(at(time.Second))
			if ok != tt.want || ok && a.Kind() != botclient.ActUseItem {
				t.Fatalf("frame %v %v, want an exchange %v", a.Kind(), ok, tt.want)
			}
		})
	}
}

// TestInTown holds the test of being in town: the town zone of a town of the map, else
// within StoreTownRadius of one; it is no height band.
func TestInTown(t *testing.T) {
	// The zone covers the gatekeeper at x 100 and reaches 6000 east of it, past the circle
	// (#974); a town zone with no gatekeeper holds no town.
	zone := cuboid(t, 0, 8000, -500, 500)
	empty := cuboid(t, -30000, -10000, -500, 500)
	tests := []struct {
		name string
		zone bool
		at   botclient.Point
		want bool
	}{
		{name: "at the gatekeeper", at: botclient.Point{X: 100}, want: true},
		{name: "inside the circle", at: botclient.Point{X: 100 + botclient.StoreTownRadius}, want: true},
		{name: "past the circle", at: botclient.Point{X: 100 + botclient.StoreTownRadius + 1}},
		{name: "past the circle in the zone", zone: true, at: botclient.Point{X: 7500}, want: true},
		{name: "past the circle outside the zone", zone: true, at: botclient.Point{X: 7500, Y: 5000}},
		{name: "in a zone that holds no town", zone: true, at: botclient.Point{X: -20000}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, false, nil)
			if tt.zone {
				r.cfg.Travel = travelMap(zone, empty)
			}
			r.world.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: tt.at, Fast: true}, t0)
			if got := r.e.InTown(t0); got != tt.want {
				t.Fatalf("InTown at %+v = %v, want %v", tt.at, got, tt.want)
			}
		})
	}
	r := newRig(t, false, nil)
	r.cfg.Travel = nil
	if r.e.InTown(t0) {
		t.Error("InTown with no travel map")
	}
}

// TestErrand holds the exchange as the errand the kernel holds: named, a town errand with
// no visit, under way from the scroll's UseItem to the settled inventory; Drop leaves it.
func TestErrand(t *testing.T) {
	r := newRig(t, false, []piece{weapon}, scrolls(scrollObj, scrollWeaponD, 3))
	e := r.e.Errand()
	if e.Name() != "enchant" || !e.Town() || e.Active() || len(e.Visits()) != 0 {
		t.Fatalf("idle errand %q town %v active %v", e.Name(), e.Town(), e.Active())
	}
	r.rule(at(time.Second))
	if !e.Active() {
		t.Fatal("an exchange under way is no active errand")
	}
	e.Drop()
	if !e.Active() {
		t.Error("Drop ended an exchange the party leaves alone")
	}
}

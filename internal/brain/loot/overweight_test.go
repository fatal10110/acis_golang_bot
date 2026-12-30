package loot

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// loaded is a rig whose bot carries a light stack, a heavy one and the junk,
// at load of 1000.
func loaded(t *testing.T, load int32, hooks Hooks) *rig {
	t.Helper()
	r := newRig(t, func(p *botclient.Persona) { p.Loot.Junk = []int32{1999} })
	r.hooks = hooks
	r.give(0x50000001, lightTpl, 3)
	r.give(0x50000002, heavyTpl, 5)
	r.w.Self.Load, r.w.Self.MaxLoad = load, 1000
	return r
}

// dropped is the object id of the stack the overweight rule drops at now, 0
// for none.
func dropped(r *rig, now time.Time) int32 {
	a, ok := r.loot().Overweight(now)
	if !ok || a.Kind() != botclient.ActDrop {
		return 0
	}
	r.loot().Sent(a, now)
	return a.Object()
}

// TestOverweightRecovery holds the recovery: from the immobile band it drops the
// heaviest stack it would sell, one per decision and not the same stack within
// dropRetry, until the load is under the half-speed band; a bot that can move
// drops nothing.
func TestOverweightRecovery(t *testing.T) {
	r := loaded(t, 1000, Hooks{})
	if got := dropped(r, at(0)); got != 0x50000002 {
		t.Fatalf("dropped %d, want the heavy stack", got)
	}
	r.w.Self.Load = 700
	if _, held := r.loot().OverweightHold(at(time.Second)); !held {
		t.Error("the hold lets go while the bot is still slowed")
	}
	if got := dropped(r, at(2*time.Second)); got != 0x50000001 {
		t.Fatalf("dropped %d, want the light stack once the heavy one is asked", got)
	}
	r.w.Self.Load = 600
	if got := dropped(r, at(3*time.Second)); got != 0 {
		t.Errorf("dropped %d under the half-speed band", got)
	}
	if _, held := r.loot().OverweightHold(at(3 * time.Second)); held {
		t.Error("the hold stays under the half-speed band")
	}
	r.w.Self.Load = 700
	if got := dropped(r, at(4*time.Second)); got != 0 {
		t.Errorf("dropped %d in a slowed band the recovery never entered", got)
	}
}

// TestOverweightGate holds the drop gate: while it is closed the rule leaves the
// decision to the fight, and the hold goes on.
func TestOverweightGate(t *testing.T) {
	r := loaded(t, 1000, Hooks{})
	r.denied = true
	if a, ok := r.loot().Overweight(at(0)); ok {
		t.Errorf("the rule answered %v with the drop gate closed", a.Kind())
	}
	if _, held := r.loot().OverweightHold(at(0)); !held {
		t.Error("the hold lets go with the gate closed")
	}
}

// TestShedOrder holds what is dropped first: the junk, then the heaviest stack
// the bot would sell, a piece of a set it keeps last; never what it keeps, wears
// next, values, enchanted, quest or augmented items, nor adena.
func TestShedOrder(t *testing.T) {
	for _, tt := range []struct {
		name  string
		hooks Hooks
		setup func(*rig)
		want  int32
	}{
		{name: "the heaviest", want: 0x50000002},
		{name: "junk first", setup: func(r *rig) { r.give(0x50000009, 1999, 1) }, want: 0x50000009},
		{name: "the shop keeps the heavy", hooks: Hooks{Keeps: func(it Item) bool { return it.TemplateID == heavyTpl }}, want: 0x50000001},
		{name: "worn next", hooks: Hooks{WearsNext: func(it Item) bool { return it.TemplateID == heavyTpl }}, want: 0x50000001},
		{name: "fallen back to", hooks: Hooks{FallsBack: func(it Item) bool { return it.TemplateID == heavyTpl }}, want: 0x50000001},
		{name: "a valuable", hooks: Hooks{Valuable: func(it Item) bool { return it.TemplateID == heavyTpl }}, want: 0x50000001},
		{name: "a set piece last", hooks: Hooks{KeepsForSet: func(it Item) bool { return it.TemplateID == heavyTpl }}, want: 0x50000001},
		{name: "only a set piece", hooks: Hooks{KeepsForSet: func(Item) bool { return true }}, want: 0x50000002},
		{name: "nothing to drop", hooks: Hooks{Keeps: func(Item) bool { return true }}},
		{name: "quest and augmented items", setup: func(r *rig) {
			r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
				{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 0x50000010, TemplateID: stem, Count: 90, SubCategory: subCategoryQuest}},
				{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 0x50000011, TemplateID: stem, Count: 90, Augmentation: 5}},
				{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 0x50000012, TemplateID: stem, Count: 90, Enchant: 3}},
			}}, t0)
		}, want: 0x50000002},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := loaded(t, 1000, tt.hooks)
			if tt.setup != nil {
				tt.setup(r)
			}
			if got := dropped(r, at(0)); got != tt.want {
				t.Fatalf("dropped %d, want %d", got, tt.want)
			}
		})
	}
}

// TestOverweightWaitsWhileMoving holds the decision to drop where the bot
// stands: while it walks at a speed above 0 the rule holds with no frame.
func TestOverweightWaitsWhileMoving(t *testing.T) {
	r := loaded(t, 1000, Hooks{})
	r.w.Apply(botclient.MoveToLocation{ObjectID: selfID, Dest: botclient.Point{X: 500}}, t0)
	a, held := r.loot().OverweightHold(at(0))
	if !held || a.Kind() != 0 {
		t.Fatalf("hold = %v %v, want a hold with no frame", a.Kind(), held)
	}
	if _, ok := r.loot().Overweight(at(0)); ok {
		t.Error("the rule drops while the bot walks")
	}
}

// pile fills the ground with n items of template tpl, the first gear ones.
func pile(r *rig, n int) {
	for i := range n {
		tpl := stem
		if i < 100 {
			tpl = adena
		} else if i < 140 {
			tpl = ringTpl
		}
		r.w.Apply(botclient.SpawnItem{Item: lies(0x30001000+int32(i), tpl, 20)}, t0)
	}
}

// TestGroundLog holds the ground-pile line: over groundLogOver items it is
// written once, with what the pile is made of, not again inside the spacing,
// the time is kept in the link, and a later brain of the same link spaces from it.
func TestGroundLog(t *testing.T) {
	r := newRig(t, nil)
	r.cfg.AttachLink()
	pile(r, groundLogOver)
	r.loot().GroundLog(at(0))
	if r.log.Len() != 0 {
		t.Fatalf("logged a pile of exactly the threshold: %s", r.log.String())
	}
	pile(r, groundLogOver+1)
	r.loot().GroundLog(at(0))
	line := r.log.String()
	for _, want := range []string{"ground pile in sight", "items=501", "adena=100", "equippable=40", "other=361", "top=1864:361,57:100,900:40", "at=0,0,0"} {
		if !strings.Contains(line, want) {
			t.Errorf("the line lacks %q: %s", want, line)
		}
	}
	r.log = bytes.Buffer{}
	r.loot().GroundLog(at(groundLogEvery - time.Second))
	if r.log.Len() != 0 {
		t.Error("logged again inside the spacing")
	}
	if got := r.cfg.Link().GroundLogged(); !got.Equal(at(0)) {
		t.Errorf("the link keeps %v, want the time of the line", got)
	}
	again := New(Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Log: r.loot().log})
	again.GroundLog(at(groundLogEvery - time.Second))
	if r.log.Len() != 0 {
		t.Error("a new brain of the link logged inside the spacing")
	}
	again.GroundLog(at(groundLogEvery))
	if r.log.Len() == 0 {
		t.Error("no line after the spacing")
	}
}

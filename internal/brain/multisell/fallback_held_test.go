package multisell

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/gear"
)

// TestHeldBare (#1707): the weapon named to fall back to under a worn shadow weapon is held
// still once that weapon expires, and no other; another weapon worn forgets it.
func TestHeldBare(t *testing.T) {
	const shadow int32 = 9106
	dp := dualDatapack(t)
	s := dp.Items[artisan]
	s.ID, s.Duration = shadow, 120
	dp.Items[shadow] = s
	tm := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	part := tm.Gear()[artisan].Part()
	sword := func(obj int32) botclient.Item {
		return botclient.Item{ObjectID: obj, TemplateID: artisan, Count: 1, BodySlot: part}
	}
	worn := botclient.Item{ObjectID: 800, TemplateID: shadow, Count: 1, BodySlot: part, Equipped: true}
	p := botclient.DefaultPersona()
	p.Gear = botclient.GearPolicy{Equip: true, MaxGrade: 5}
	// world numbers its items 800, 801 and 802, in this order.
	w := world(worn, sword(801), sword(802))
	w.Skills[botclient.ExpertiseSkill] = botclient.KnownSkill{ID: botclient.ExpertiseSkill, Level: 1}
	cfg := &botclient.BrainConfig{Persona: p, Travel: tm}
	g := gear.New(gear.Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Build: func() facts.Build {
		return facts.Build{Build: botclient.Build{Kit: botclient.ClassKit{Gear: botclient.GearClass{Weapons: []string{"SWORD"}}}}}
	}})
	m := New(Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Clock: &fakeClock{now: t0}, Gear: g})
	change := func(state botwire.ItemState, it botclient.Item) {
		w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: state, Item: it}}}, t0)
	}

	if m.HeldBare(sword(801)) {
		t.Fatal("a sword is held bare-handed with the shadow weapon worn")
	}
	if !m.KeepsFallback(sword(801)) || m.KeepsFallback(sword(802)) {
		t.Fatal("fixture: under the shadow weapon the first sword is the one held")
	}
	if m.HeldBare(sword(801)) {
		t.Fatal("the held sword is held bare-handed with the shadow weapon still worn")
	}
	change(botclient.ItemRemoved, worn)
	if !m.KeepsFallback(sword(801)) || !m.HeldBare(sword(801)) {
		t.Error("the held sword is not held once the shadow weapon expired")
	}
	if m.KeepsFallback(sword(802)) || m.HeldBare(sword(802)) || m.KeepsFallback(botclient.Item{TemplateID: artisan, Count: 1}) {
		t.Error("another copy or a warehouse row is held")
	}
	if n := Spare(w, artisan, m.KeepsFallback); n != 1 {
		t.Errorf("Spare = %d bare-handed, want the other sword only", n)
	}

	// The errand wears it: nothing is taken off the count twice, and it is held no more.
	on := sword(801)
	on.Equipped = true
	change(botclient.ItemModified, on)
	if m.HeldBare(on) {
		t.Error("the worn sword is held bare-handed")
	}
	if n := Spare(w, artisan, m.KeepsFallback); n != 1 {
		t.Errorf("Spare = %d with the held sword worn, want the other sword", n)
	}
	// Taken off again (a disarm), it is held still.
	change(botclient.ItemModified, sword(801))
	if !m.HeldBare(sword(801)) {
		t.Error("the sword worn and taken off is not held")
	}

	// With another weapon worn gear names it no more, and it is forgotten.
	other := sword(802)
	other.Equipped = true
	change(botclient.ItemModified, other)
	if m.KeepsFallback(sword(801)) {
		t.Fatal("fixture: the sword is held behind another permanent weapon")
	}
	change(botclient.ItemModified, sword(802))
	if m.KeepsFallback(sword(801)) || m.HeldBare(sword(801)) || m.HeldBare(botclient.Item{TemplateID: artisan, Count: 1}) {
		t.Error("an item is held after a weapon was worn and named none")
	}
}

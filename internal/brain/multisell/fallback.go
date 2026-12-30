package multisell

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// KeepsFallback is gear's KeepsFallback asked apart from the planned exchange: whether
// carried item it is the one weapon the bot holds to fall back to, which no exchange
// counts or takes (#1704). Gear asks the persona's keep hook, and the workshop's asks
// Planned back, so while this runs Planned answers none: the question does not loop, and
// the Crystal C batch, whose swords the gear errand does not wear, does not hide the
// weapon.
//
// The weapon it names is remembered. With the weapon slot empty gear names none, so the
// remembered one is the weapon held still (HeldBare, #1707): a worn shadow weapon that
// expires leaves it out of the exchange until it is worn. It is crafting's
// Deps.KeepsFallback. Off: false.
func (m *Multisell) KeepsFallback(it botclient.Item) bool {
	if !m.on() {
		return false
	}
	if m.bareHanded() {
		return m.HeldBare(it)
	}
	m.asking = true
	defer func() { m.asking = false }()
	kept := m.d.Gear.KeepsFallback(it)
	switch {
	case kept:
		m.held = it.ObjectID
	case it.ObjectID == m.held && !it.Equipped:
		m.held = 0
	}
	return kept
}

// HeldBare reports whether the bot wears no weapon and carried item it is the one it held
// to fall back to (KeepsFallback): the workshop's keep hook lets the gear errand wear it,
// a sword of the Crystal C batch too. It asks neither gear nor the keep hook, so the hook
// may ask it. Off: false.
func (m *Multisell) HeldBare(it botclient.Item) bool {
	return m.on() && it.ObjectID != 0 && it.ObjectID == m.held && m.bareHanded()
}

// bareHanded reports whether the bot wears no weapon.
func (m *Multisell) bareHanded() bool {
	for _, it := range m.d.World.Inventory.Items {
		if it.Equipped && botclient.SlotOf(it.BodySlot) == botclient.SlotWeapon {
			return false
		}
	}
	return true
}

// Spare is the units of gear template t the bot carries unequipped that an exchange may
// take: the one kept (KeepsFallback) holds is left out. MultiSellChoose names no object,
// and the server takes the lowest enchanted unworn copies (multisell takeIngredients), so
// with one unit more carried than a row takes, one of the template stays.
func Spare(w *botclient.World, t int32, kept func(botclient.Item) bool) int64 {
	n := view.CarriedLoose(w, t)
	for _, it := range w.Inventory.Items {
		if it.TemplateID == t && kept(it) {
			n -= int64(it.Count)
		}
	}
	return n
}

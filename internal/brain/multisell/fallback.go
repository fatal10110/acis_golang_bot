package multisell

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// KeepsFallback is gear's KeepsFallback asked apart from the planned exchange: whether
// carried item it is the one weapon the bot holds to fall back to, which no exchange
// counts or takes (#1704). Gear asks the persona's keep hook, and the workshop's asks
// Planned back, so while this runs Planned answers none: the question does not loop, and
// the Crystal C batch, whose swords are never worn, does not hide the weapon. It is
// crafting's Deps.KeepsFallback. Off: false.
func (m *Multisell) KeepsFallback(it botclient.Item) bool {
	if !m.on() {
		return false
	}
	m.asking = true
	defer func() { m.asking = false }()
	return m.d.Gear.KeepsFallback(it)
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

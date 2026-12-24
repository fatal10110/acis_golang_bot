package brain

import "github.com/fatal10110/acis_golang_bot/internal/botclient"

// heldSwing is how the weapon the bot holds swings, which sets how long a swing of its own
// lasts (World.SwingLength: the walker, the gear errand and the PvP guards wait it out): a
// single hit with no weapon, no travel map or a template the map does not know. It is the
// kernel's, set on the world once in newBrain, for every persona (the present
// Brain.heldSwing): a hunter with no gear feature swings a dual's three quarters of its
// attack time, not a single hit's whole of it. It reads the equipment the world's inventory
// shows and the travel map's weapons, on the brain goroutine.
func (b *Brain) heldSwing() botclient.SwingKind {
	m := b.cfg.Travel
	if m == nil {
		return botclient.SwingKind(0)
	}
	var worn botclient.Worn
	for _, it := range b.world.Inventory.Items {
		worn.PutEquipped(it)
	}
	it := worn[botclient.SlotWeapon]
	if it.ObjectID == 0 {
		return botclient.SwingKind(0)
	}
	return m.Weapons()[it.TemplateID].Swing()
}

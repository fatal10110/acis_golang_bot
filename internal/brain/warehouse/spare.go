package warehouse

// Spare reports whether item it, carried or stored in the private warehouse, may
// be banked as far as the bot's own use of it goes: not worn, not used
// (Shop.Uses), no valuable (the valuables' ledger holds those), and no gear the
// gear errand wears next, falls back to or keeps for a set, but a piece of the
// spare set (#1040). The stash asks it (stashes), and so does the workshop's
// unload of the stock it keeps only to sell (#1725). Off: false.
func (w *Warehouse) Spare(it Item) bool {
	if !w.on() || w.d.Shop == nil {
		return false
	}
	h := &w.d.Hooks
	has := func(f func(Item) bool) bool { return f != nil && f(it) }
	return !it.Equipped && !w.d.Shop.Uses(it.TemplateID) && !has(h.Valuable) && !has(h.Upgrade) && !has(h.FallsBack) &&
		(!has(h.KeepsForSet) || has(h.SpareSetPiece))
}

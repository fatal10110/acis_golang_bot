package market

import "maps"

// The materials a bot gets only by finding them (#1575). The Ivory Tower's Sales Cat has no
// spawn, and its buylist is the only one naming most base materials, Crafted Leather among
// them: the travel map's cheapest prices count the list, but no bot can buy from it.

// foundOnly reports whether template id is a crafting material that a buylist names though no
// spawned merchant sells it, and that monsters drop or spoil. A workshop wants it, and only a
// bot that found it can bring it. A material no list names is not one: its want and its sales
// need no rule of their own.
func (m *Market) foundOnly(id int32) bool {
	t := m.travel()
	if t == nil {
		return false
	}
	d := &m.hunt
	if d.found == nil {
		d.found = make(map[int32]bool)
		cheapest, sold, craft := t.Cheapest(), t.SpawnedSold(), t.CraftItems()
		for _, drops := range t.Drops() {
			for _, x := range drops {
				item := x.Item()
				if _, listed := cheapest[item]; listed && !sold[item] && craft[item] {
					d.found[item] = true
				}
			}
		}
	}
	return d.found[id]
}

// storeJunk is what a buy store is sold: the junk, and the found-only materials DemandKept
// alone holds from it. A customer sale moves one unit a town visit, a buy store takes the
// stack over the merchant's price. Everything else DemandKept holds waits for its customer.
func (m *Market) storeJunk() map[int32]Item {
	m.ownKeeps = true
	defer func() { m.ownKeeps = false }()
	junk := m.d.Shop.Junk()
	maps.DeleteFunc(junk, func(_ int32, it Item) bool { return !m.foundOnly(it.TemplateID) && m.demandKept(it.TemplateID) })
	return junk
}

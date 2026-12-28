package market

import "maps"

// foundOnly reports whether template id is a material a bot gets only by finding it
// (view.Finds.Only, #1575). A workshop wants it, and only a bot that found it can bring it.
func (m *Market) foundOnly(id int32) bool { return m.hunt.finds.Only(m.travel(), id) }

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

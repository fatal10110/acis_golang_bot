package botclient

// MultisellCounts is what the travel map indexed from the multisell lists
// a spawned NPC's dialog opens (indexMultisells), for the start's log: all
// zero when the datapack has no html pages, which no list is reached
// without.
type MultisellCounts struct {
	// Rows are the distinct list rows that make an item.
	Rows int
	// Items are the distinct products of those rows.
	Items int
	// GearItems are the products of those rows that are gear templates.
	GearItems int
	// DualGear and LuxuryGear are the gear templates the exchange errands
	// rank: list 1001's duals and the luxury lists' pieces.
	DualGear, LuxuryGear int
}

// MultisellCounts counts what the travel map indexed from the multisell
// lists.
func (m *TravelMap) MultisellCounts() MultisellCounts {
	c := MultisellCounts{Items: len(m.multisells), DualGear: len(m.dualGear), LuxuryGear: len(m.luxuryGear)}
	rows := make(map[multisellSource]struct{})
	for item, srcs := range m.multisells {
		if _, ok := m.gear[item]; ok {
			c.GearItems++
		}
		for _, s := range srcs {
			rows[s] = struct{}{}
		}
	}
	c.Rows = len(rows)
	return c
}

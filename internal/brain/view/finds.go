package view

import "github.com/fatal10110/acis_golang_bot/internal/botclient"

// Finds is the one rule of what a bot gets only by finding it (#1575, #1640): the market's
// wants, a workshop's spot value and a recipe project's hunt all ask it. The Ivory Tower's
// Sales Cat has no spawn, and its buylist is the only one naming most base materials, Crafted
// Leather among them: the travel map's cheapest prices count the list, but no bot can buy from
// it.
//
// The zero value is ready. It works its set out of the first travel map it is asked about and
// keeps it, so each owner holds its own, on its own goroutine: the travel map is shared by every
// bot and stays untouched.
type Finds struct{ only map[int32]bool }

// Only reports whether template id is a crafting material that a buylist names though no spawned
// merchant sells it, and that monsters drop or spoil. A material no list names is not one: its
// wants and sales need no rule of their own. Nor is one no monster gives (Synthetic Cokes,
// Silver Mold): no find brings it, only a craft. False with no travel map.
func (f *Finds) Only(t *botclient.TravelMap, id int32) bool {
	if t == nil {
		return false
	}
	if f.only == nil {
		f.only = make(map[int32]bool)
		cheapest, sold, craft := t.Cheapest(), t.SpawnedSold(), t.CraftItems()
		for _, drops := range t.Drops() {
			for _, x := range drops {
				item := x.Item()
				if _, listed := cheapest[item]; listed && !sold[item] && craft[item] {
					f.only[item] = true
				}
			}
		}
	}
	return f.only[id]
}

// Hunted reports whether item id, one a craft lacks, is hunted rather than bought: no list
// names it, or it is found only (Only). t is the travel map, not nil.
func (f *Finds) Hunted(t *botclient.TravelMap, id int32) bool {
	_, listed := t.Cheapest()[id]
	return !listed || f.Only(t, id)
}

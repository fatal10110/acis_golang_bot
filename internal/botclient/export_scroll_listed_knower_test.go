package botclient

// The listed knower specs' seam (spec_scroll_listed_knower_test.go).

// BoardRosterIn puts workshop owner's roster entry on r in board town town, at
// Create Item level, its book holding book: BoardRoster's is of the first town.
func BoardRosterIn(r *StoreRegistry, town int, owner, createItem int32, book ...int32) {
	r.SetRoster(owner, &RosterEntry{town: town, createItem: createItem, book: book})
}

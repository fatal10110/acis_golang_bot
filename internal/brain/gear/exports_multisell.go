package gear

// What the multisell feature reads down into gear that was unexported
// (docs/new-brain/multisell.md): each is the unexported function of the same name.

// PieceSpend is the adena one of gear template id still takes (pieceSpend: Price
// without the carried crystals' opportunity cost) and whether anything prices it: the
// shadow rental's test for a weapon within reach. Off: 0, false.
func (g *Gear) PieceSpend(id int32) (int64, bool) {
	if !g.on() || g.travel() == nil {
		return 0, false
	}
	return g.pieceSpend(id)
}

// LoadFits reports whether buying rows on top of the load keeps it under the
// half-speed band (loadFits). Off: true, as with the weight limit unknown.
func (g *Gear) LoadFits(rows []BuyRow) bool {
	if !g.on() {
		return true
	}
	return g.loadFits(rows...)
}

// TripTown is the town a supply trip fetches what sellers sell from and the
// gatekeepers' fare there (tripTown): the zero point and a fare below 0 for none. sold
// reports whether a town sells it; with no trip there is no town to start from, and none
// does. Off: the zero point, -1, false.
func (g *Gear) TripTown(sellers [][]Point) (town Point, fare int64, sold bool) {
	if !g.on() {
		return Point{}, -1, false
	}
	return g.tripTown(sellers)
}

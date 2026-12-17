package botclient

// The seams of the duels spec set (spec_duels_test.go): the ground of a
// travel map, which a spec cannot write.

// DuelSpecTown puts a town, the box from (x0, y0) to (x1, y1), on m: no duel
// is allowed in it.
func DuelSpecTown(m *TravelMap, x0, y0, x1, y1 int32) {
	m.zones.Towns = append(m.zones.Towns, box(x0, y0, x1, y1))
}

// DuelSpecAggro makes the monsters of template npcID aggressive within r of
// them.
func DuelSpecAggro(m *TravelMap, npcID int32, r int) {
	if m.aggro == nil {
		m.aggro = make(map[int32]int)
	}
	m.aggro[npcID] = r
}

package botclient

// The seam of the specs of the clan member option (spec_clan_test.go).

// SetGradedGear makes template graded gear of m: the server crystallizes it
// for count crystals of grade 1, so the clan member keeps it for the clan.
func SetGradedGear(m *TravelMap, template int32) {
	if m.crystals == nil {
		m.crystals = make(map[int32]crystalYield)
	}
	m.crystals[template] = crystalYield{grade: 1, crystal: 1458, count: 100}
}

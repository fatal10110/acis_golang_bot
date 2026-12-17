package botclient

// The seam of the party PvP spec set (spec_partypvp_test.go): the bows the
// game data names, which a spec cannot write into a travel map.

// PartyPVPBow makes template bow a bow that shoots template arrow on m: a
// player wielding it shows as an archer.
func PartyPVPBow(m *TravelMap, bow, arrow int32) {
	if m.arrows == nil {
		m.arrows = make(map[int32]int32)
	}
	m.arrows[bow] = arrow
}

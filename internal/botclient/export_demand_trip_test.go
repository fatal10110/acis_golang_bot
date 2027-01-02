package botclient

// DemandTripTravel is DemandTravel with a gatekeeper at x 2000 whose landing, for 10 adena, is
// just short of the Turek spot.
func DemandTripTravel() *TravelMap {
	m := DemandTravel()
	m.gatekeepers = []Gatekeeper{{
		npcID: GatekeeperNPC, at: Point{X: 2000},
		dests: []Destination{{index: 2, at: Point{X: 2900}, price: 10}},
	}}
	return m
}

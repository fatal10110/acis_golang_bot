package botclient

// The seam of the party spots and stranding specs (spec_party_spots_test.go):
// the travel map of two towns, which a spec cannot build.

// StrandTownX and StrandFare are where the far town of StrandTravel lies and
// the fare of its gatekeeper back to the near town. No spot of a level 5 bot's
// lies near the far town; the near town (X 4000) farms.
const (
	StrandTownX = strandTown
	StrandFare  = strandFare
)

// StrandTravel is the travel map of a party member stranded far from home
// (newStrandMember): the near town's gatekeeper takes it to the far town for
// 900, the far town's back for back; a negative back leaves the far town no
// gatekeeper back.
func StrandTravel(back int32) *TravelMap {
	m := FixtureTravelMap()
	m.gatekeepers = []Gatekeeper{
		{npcID: townGK, at: town, dests: []Destination{{index: 1, at: Point{X: strandTown + 50}, price: 900}}},
		{npcID: 30059, at: Point{X: strandTown}},
	}
	if back >= 0 {
		m.gatekeepers[1].dests = []Destination{{index: 0, at: Point{X: town.X + 50}, price: back}}
	}
	return m
}

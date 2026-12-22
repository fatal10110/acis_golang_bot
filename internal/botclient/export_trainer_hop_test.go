package botclient

import "testing"

// The seam of the trainer errand's gatekeeper hop (spec_trainer_hop_test.go):
// the split navigation's two towns, a trainer spawned across its wall from
// the bot, the gatekeeper that sells the way over it and, when wayBack is
// set, one on the trainer's side that sells the way home.

// The places of FixtureTrainerHop: the trainer's spawn, the landing of the
// gatekeeper GatekeeperNPC's destination TrainerHopIndex (next to it), the
// gatekeeper TrainerHopBackNPC beside the landing, and where its destination
// TrainerHopBackIndex lands, on the bot's side.
var (
	TrainerHopSpawn   = Point{X: 9200}
	TrainerHopLanding = Point{X: travelDest}
	TrainerHopBackGK  = Point{X: 9600}
	TrainerHopHome    = Point{X: 1500}
)

const (
	TrainerHopIndex     = 2
	TrainerHopBackNPC   = int32(30059)
	TrainerHopBackIndex = 1
)

// FixtureTrainerHop is the split navigation and a travel map of the
// fixture's gatekeeper at (2000, 0), whose second destination lands east of
// the wall for 1000 adena, and the trainer of a human mystic spawned there.
func FixtureTrainerHop(tb testing.TB, wayBack bool) (*Nav, *TravelMap) {
	m := FixtureTravelMap()
	m.spawns = map[int32][]Point{TrainerNPC: {TrainerHopSpawn}}
	if wayBack {
		m.gatekeepers = append(m.gatekeepers, Gatekeeper{
			npcID: TrainerHopBackNPC, at: TrainerHopBackGK,
			dests: []Destination{{index: TrainerHopBackIndex, at: TrainerHopHome, price: 1000}},
		})
	}
	return splitNav(tb), m
}

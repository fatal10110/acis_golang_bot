package botclient

import "testing"

// A feature's seam may add a trainer to its fixture map without adding it to
// the trainers of the white-box tests.
func TestFixtureTravelMapOwnsTrainers(t *testing.T) {
	const class = -1
	FixtureTravelMap().trainers[class] = []int32{TrainerNPC}
	if _, ok := testTrainers[class]; ok {
		t.Error("a trainer added to a fixture map reached testTrainers")
	}
}

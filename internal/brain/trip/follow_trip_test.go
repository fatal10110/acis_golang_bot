package trip

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// TestFollowTrip: the trip under way becomes a member's; with none under way, or on a
// nil Trip, nothing is marked.
func TestFollowTrip(t *testing.T) {
	var off *Trip
	off.FollowTrip()
	idle := &Trip{}
	idle.FollowTrip()
	if idle.Follow() {
		t.Error("a trip with none under way is a member's")
	}
	run := &Trip{v: errand.NewVisit(30006, Point{})}
	run.FollowTrip()
	if !run.Follow() || !run.Active() {
		t.Error("the trip under way is not marked a member's")
	}
}

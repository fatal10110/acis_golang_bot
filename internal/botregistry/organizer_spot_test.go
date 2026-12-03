package botregistry

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestPartyCandidateSpotDrops checks the organizer reads a workshop's hunt targets and a leader's
// spot items from the snapshot into the candidate (#1019).
func TestPartyCandidateSpotDrops(t *testing.T) {
	v := botclient.Status{HuntTargets: []int32{1, 2}, HuntSpoils: true, SpotDrops: []int32{3}, SpotSpoils: []int32{4, 5}}
	c := partyCandidate("a", "workshop", v, &partyLink{})
	if !slices.Equal(c.HuntTargets, v.HuntTargets) || !c.HuntSpoils || !slices.Equal(c.SpotDrops, v.SpotDrops) ||
		!slices.Equal(c.SpotSpoils, v.SpotSpoils) {
		t.Fatalf("candidate targets %v (spoils %v), spot drops %v and spoils %v; want the snapshot's",
			c.HuntTargets, c.HuntSpoils, c.SpotDrops, c.SpotSpoils)
	}
	if c := partyCandidate("a", "farmer", botclient.Status{}, &partyLink{}); c.HuntTargets != nil || c.HuntSpoils ||
		c.SpotDrops != nil || c.SpotSpoils != nil {
		t.Fatalf("candidate %+v, want no hunt targets nor spot items", c)
	}
}

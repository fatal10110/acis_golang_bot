package botregistry

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestPartyCandidateTraits checks the organizer fills a candidate's party traits from its preset's
// name (#1126, composition.md "TR1"): no preset is without the party, a support preset seats as a
// healer and plays Support, a workshop keeps loot and receives by its hunt targets.
func TestPartyCandidateTraits(t *testing.T) {
	type traits struct{ party, healer, support, keepers, targets bool }
	for _, tc := range []struct {
		preset string
		want   traits
	}{
		{preset: "farmer", want: traits{party: true}},
		{preset: "support", want: traits{party: true, healer: true, support: true}},
		{preset: "town", want: traits{party: true}},
		{preset: "merchant", want: traits{party: true}},
		{preset: "crafter", want: traits{party: true}},
		{preset: "workshop", want: traits{party: true, keepers: true, targets: true}},
		{preset: "pvp", want: traits{party: true}},
	} {
		t.Run(tc.preset, func(t *testing.T) {
			c := partyCandidate("a", tc.preset, botclient.Status{}, &partyLink{})
			got := traits{c.PlaysParty, c.SeatsHealer, c.PlaysSupport, c.KeepersOnly, c.ReceivesByTargets}
			if got != tc.want {
				t.Errorf("traits %+v, want %+v", got, tc.want)
			}
		})
	}
}

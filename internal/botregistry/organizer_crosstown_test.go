package botregistry

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// TestPartyCandidatePaidTowns checks the organizer reads Status.PaidTowns into
// Candidate.PaidTowns (#995), none for none.
func TestPartyCandidatePaidTowns(t *testing.T) {
	tests := []struct {
		name string
		paid []botclient.Point
		want []botparty.Point
	}{
		{name: "none"},
		{
			name: "two towns",
			paid: []botclient.Point{{X: 1, Y: 2, Z: 3}, {X: -4, Y: 5, Z: -6}},
			want: []botparty.Point{{X: 1, Y: 2, Z: 3}, {X: -4, Y: 5, Z: -6}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := partyCandidate("a", "farmer", botclient.Status{PaidTowns: tt.paid}, &partyLink{})
			if !slices.Equal(c.PaidTowns, tt.want) {
				t.Fatalf("paid towns %v, want %v", c.PaidTowns, tt.want)
			}
		})
	}
}

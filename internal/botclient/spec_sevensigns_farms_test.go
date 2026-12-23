package botclient_test

// The Seven Signs dungeons a member's reads open (signsEnters, signsFarms):
// the spots of the competition's ssq_event makers, and in a validation Dusk
// won the necropolises' (the Seal of Avarice) and the catacombs' (the Seal of
// Gnosis, only when Dusk owns it). The spot registry and the trip search read
// them; a spec sees them in the events the status says the bot farms.

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Features: sevensigns, market.
//
// A member farms the Seven Signs spots its priest's pages open and no other: a
// member of the competition the competition's ssq_event; in a validation Dusk
// won the Seal of Avarice's necropolises, and the Seal of Gnosis's catacombs
// only with the hunting grounds the page links (Dusk owns the seal); a bot
// the priestess turns away none. The events are read off Status.SignsEvents, which
// the market's demand fields write (status.Hooks.Demand): the spec is the market's
// too, tagged so, and falls due on the new brain with that feature.
func TestSpecSignsFarms(t *testing.T) {
	tests := []struct {
		name  string
		steps []signsStep
		last  string
		want  []string
	}{
		{
			name: "competition: a member", last: botclient.SignsMemberPage, want: []string{"ssq_event"},
			steps: []signsStep{{botclient.SignsGreetingPage, "SevenSigns 3 1"}, {botclient.SignsAskPage, "SevenSigns 33 1"}},
		},
		{
			name: "competition: turned away", last: botclient.SignsDeniedPage,
			steps: []signsStep{{botclient.SignsGreetingPage, "SevenSigns 3 1"}, {botclient.SignsAskPage, "SevenSigns 33 1"}},
		},
		{name: "validation, Dusk owns Gnosis", last: botclient.SignsValidation2a, want: []string{"ssq_seal1_twilight", "ssq_seal2_twilight"}},
		{name: "validation, Dusk owns no Gnosis", last: botclient.SignsValidation2c, want: []string{"ssq_seal1_twilight"}},
		{name: "validation, Dusk lost", last: botclient.SignsValidation2b},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := signsVisit(t, signed(t))
			s.signsLinks(tt.steps)
			s.priestPage(tt.last)
			s.played(5 * time.Second)
			if got := s.d.Bot().Status().SignsEvents; !slices.Equal(got, tt.want) {
				t.Fatalf("Status.SignsEvents = %v, want %v", got, tt.want)
			}
		})
	}
}

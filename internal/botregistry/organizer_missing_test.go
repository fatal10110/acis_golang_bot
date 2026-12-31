package botregistry

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// TestPartyBrokenNamesMissing (#1718): the party broken line names the missing member and what
// it was doing, and a break with none names none.
func TestPartyBrokenNamesMissing(t *testing.T) {
	if c := partyCandidate("a", botparty.PresetSupport, botclient.Status{Rule: "follow"}, &partyLink{}); c.Rule != "follow" {
		t.Errorf("candidate rule %q, want follow", c.Rule)
	}
	at := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	broken := botparty.Party{ID: 7, State: botparty.Broken, Why: botparty.WhyNoHealer, Since: at.Add(10 * time.Minute)}
	broken.Missing = botparty.Absent{Account: "bot2", Cause: botparty.AbsentBehind, Rule: "errand", Errand: "shop", Distance: 5000, At: at}
	tests := []struct {
		name  string
		party botparty.Party
		want  string
	}{
		{"missing", broken, `why="no healer" missing=bot2 cause=behind ago=10m0s rule=errand errand=shop dead=false distance=5000`},
		{"none", botparty.Party{ID: 7, State: botparty.Broken, Why: botparty.WhySpread}, `why="level spread"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			countParties(botparty.State{Parties: []botparty.Party{tt.party}}, 8, nil, slog.New(slog.NewTextHandler(&out, nil)))
			if got := strings.TrimSpace(out.String()); !strings.HasSuffix(got, tt.want) {
				t.Errorf("line %q, want it to end %q", got, tt.want)
			}
		})
	}
}

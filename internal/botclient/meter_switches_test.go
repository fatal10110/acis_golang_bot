package botclient

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// TestMeterSwitches: the session meter line ends with the FE2 rest switches
// the bot has on, and is as before with none.
func TestMeterSwitches(t *testing.T) {
	const figures = `msg="session meter" played_s=90 deaths=1 entry_deaths=0 exp=5 adena=7`
	for _, tt := range []struct {
		name    string
		persona Persona
		want    string
	}{
		{"none", Persona{}, figures},
		{"one", Persona{RestPlainHit: true}, figures + " switches=rest-plain-hit"},
		{
			"all",
			Persona{RestOnNeed: true, RestPlainHit: true, RestWithParty: true, RestForRebuff: true},
			figures + " switches=rest-on-need,rest-plain-hit,rest-with-party,rest-for-rebuff",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			b := &Bot{log: slog.New(slog.NewTextHandler(&buf, nil)), brain: BrainConfig{Persona: tt.persona}}
			b.logSession(SessionFigures{Played: 90 * time.Second, Deaths: 1, Exp: 5, Adena: 7})
			if _, got, ok := strings.Cut(strings.TrimSuffix(buf.String(), "\n"), "level=INFO "); !ok || got != tt.want {
				t.Errorf("line = %q, want it to end %q", buf.String(), tt.want)
			}
		})
	}
}

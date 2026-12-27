package botclient

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// TestMeterSwitches: the session meter line names the bot's brain after the
// figures, from the constructor the bot has, and ends with the FE2 rest
// switches it has on.
func TestMeterSwitches(t *testing.T) {
	const figures = `msg="session meter" played_s=90 deaths=1 entry_deaths=0 exp=5 adena=7`
	const present = figures + " brain=present"
	for _, tt := range []struct {
		name    string
		persona Persona
		session SessionBrainFunc
		want    string
	}{
		{"none", Persona{}, nil, present},
		{"one", Persona{RestPlainHit: true}, nil, present + " switches=rest-plain-hit"},
		{
			"all",
			Persona{RestOnNeed: true, RestPlainHit: true, RestWithParty: true, RestForRebuff: true},
			nil,
			present + " switches=rest-on-need,rest-plain-hit,rest-with-party,rest-for-rebuff",
		},
		{"demand", Persona{DemandWornGrade: true, DemandNearLevel: true}, stubSession, figures + " brain=new switches=demand-worn-grade,demand-near-level"},
		{"one demand with a rest switch", Persona{RestWithParty: true, DemandNearLevel: true}, stubSession, figures + " brain=new switches=rest-with-party,demand-near-level"},
		{"attack order", Persona{DemandNearLevel: true, AttackOrder: true}, stubSession, figures + " brain=new switches=demand-near-level,attack-order"},
		{"new brain", Persona{}, stubSession, figures + " brain=new"},
		{"new brain with a switch", Persona{RestPlainHit: true}, stubSession, figures + " brain=new switches=rest-plain-hit"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			b := &Bot{log: slog.New(slog.NewTextHandler(&buf, nil)), brain: BrainConfig{Persona: tt.persona}, newSession: tt.session}
			b.logSession(SessionFigures{Played: 90 * time.Second, Deaths: 1, Exp: 5, Adena: 7})
			if _, got, ok := strings.Cut(strings.TrimSuffix(buf.String(), "\n"), "level=INFO "); !ok || got != tt.want {
				t.Errorf("line = %q, want it to end %q", buf.String(), tt.want)
			}
		})
	}
}

// stubSession is a NewSession that is never called: the meter reads only that
// the bot has one.
func stubSession(*World, *Events, Sender, Clock, BrainConfig) (SessionBrain, error) {
	return nil, nil
}

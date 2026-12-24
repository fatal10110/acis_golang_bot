package botregistry

import (
	"fmt"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// TestOrganizerHalves checks the swarm organizer sets each candidate's half from
// OrganizerConfig.NewBrain, preset and account both given, so that a farmer and a healer of two
// halves form no party, and a run that is not split (a nil hook, or one half) forms as before.
func TestOrganizerHalves(t *testing.T) {
	farmer, support := botparty.PresetFarmer, botparty.PresetSupport
	tests := []struct {
		name string
		hook func(preset, account string) bool
		// want are the commands handed to the farmer and the healer after the first pass.
		want [][]string
	}{
		{"no hook: not split", nil, [][]string{nil, {"join Bot1"}}},
		{"one half", func(string, string) bool { return true }, [][]string{nil, {"join Bot1"}}},
		{"the healer on the other half", func(preset, account string) bool { return preset == support && account == "hz2" }, [][]string{nil, nil}},
		{"the farmer on the other half", func(preset, account string) bool { return preset == farmer && account == "hz1" }, [][]string{nil, nil}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, f := organizerOf(t, newClock(), farmer, support)
			o.cfg.NewBrain = tt.hook
			o.pass()
			for i := range f {
				wantHanded(t, fmt.Sprintf("bot %d", i+1), f[i], tt.want[i]...)
			}
		})
	}
}

// TestSupervisorHalves checks the panel's organizer reads Config.NewBrain the same way.
func TestSupervisorHalves(t *testing.T) {
	for _, tt := range []struct {
		name string
		hook func(preset, account string) bool
		want []string
	}{
		{"no hook: not split", nil, []string{"join Farm"}},
		{"one half", func(string, string) bool { return true }, []string{"join Farm"}},
		{"the healer on the other half", func(preset, account string) bool { return preset == botparty.PresetSupport && account == "hz2" }, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg := openPanel(t, t.TempDir())
			for _, b := range []Bot{farmerBot("Farm"), {Name: "Heal", Class: ptr(10), Preset: botparty.PresetSupport}} {
				b.Online = true
				if _, err := reg.NewBot(b); err != nil {
					t.Fatal(err)
				}
			}
			h := startSupervisor(t, reg, newClock(), 2, withParty, func(c *Config) {
				c.Metrics = botmetrics.NewRegistry()
				c.NewBrain = tt.hook
			})
			h.next(t)
			h.next(t)
			farm, heal := townBot("Farm", 0), townBot("Heal", 10)
			h.handOver(t, "hz1", farm)
			h.handOver(t, "hz2", heal)
			h.partyPass(t)
			wantHanded(t, "a pass", heal, tt.want...)
			wantHanded(t, "a pass", farm)
		})
	}
}

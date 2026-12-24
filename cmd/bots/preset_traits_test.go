package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestPresetTraits: the parts of the catalog's presets give the traits their
// names gave (#1127), to the organizer's hook and, for the healer's, to the
// brain.
func TestPresetTraits(t *testing.T) {
	support := botregistry.Traits{SeatsHealer: true, PlaysSupport: true}
	workshop := botregistry.Traits{KeepersOnly: true, ReceivesByTargets: true}
	want := map[string]botregistry.Traits{
		"farmer": {}, "support": support, "town": {}, "merchant": {}, "crafter": {}, "workshop": workshop, "pvp": {}, "hunter": {}, "hunter-supplies": {}, "hunter-town": {}, "hunter-party": {}, "hunter-market": {},
	}
	if len(want) != len(presets) {
		t.Fatalf("%d presets in the catalog, %d here", len(presets), len(want))
	}
	hook := traitsOf(presets)
	for _, p := range presets {
		if got := hook(p.name); got != want[p.name] {
			t.Errorf("%s: traits %+v, want %+v", p.name, got, want[p.name])
		}
		cfg := p.brain(shared{claims: botclient.NewPartyClaims()})
		if cfg.SeatsHealer == nil || *cfg.SeatsHealer != want[p.name].SeatsHealer {
			t.Errorf("%s: brain healer trait %v, want %v", p.name, cfg.SeatsHealer, want[p.name].SeatsHealer)
		}
	}
	if got := hook("nope"); got != (botregistry.Traits{}) {
		t.Errorf("traits of an unknown preset %+v", got)
	}
}

// TestNewHealerPreset: a preset the catalog does not hold, of the healer's
// parts and a name of its own, is seated as a healer by the organizer (#1127):
// a farmer finds a healer in it, so they form a party. Without the healer
// part no healer is there and no party forms.
func TestNewHealerPreset(t *testing.T) {
	cleric := profile(preset{name: "cleric", persona: botclient.DefaultPersona}, healer, farms, walks, clanMember, projects)
	plain := profile(preset{name: "cleric", persona: botclient.DefaultPersona}, farms, walks, clanMember, projects)
	for _, tt := range []struct {
		name string
		p    preset
		want []string
	}{
		{"healer's parts", cleric, []string{"join Farm"}},
		{"no healer part", plain, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			town := botclient.Point{X: 1000, Y: 1000}
			online := botclient.Status{State: botclient.StateOnline, Level: 20, HP: 100, Town: &town, Position: town}
			farmer, heals := &orderedBot{st: online}, &orderedBot{st: online}
			farmer.st.Character = "Farm"
			// A Human Mystic (10) heals from level 7.
			heals.st.Character, heals.st.ClassID, heals.st.Heals = "Heal", 10, true
			policy := botparty.DefaultPolicy()
			policy.Weights.Preset[tt.p.name] = 1
			clock := &tickClock{fire: make(chan time.Time), rearmed: make(chan struct{}, 1)}
			o, err := botregistry.NewOrganizer(botregistry.OrganizerConfig{
				Bots: []botregistry.OrganizedBot{
					{Account: "hz1", Preset: "farmer", Bot: farmer},
					{Account: "hz2", Preset: tt.p.name, Bot: heals},
				},
				Policy: policy, Clock: clock,
				PresetTraits: traitsOf(append(slices.Clone(presets), tt.p)),
			})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() {
				defer close(done)
				o.Run(ctx)
			}()
			// One pass: Run re-arms its timer once the pass is over.
			clock.fire <- time.Time{}
			<-clock.rearmed
			cancel()
			<-done
			if !slices.Equal(heals.handed, tt.want) {
				t.Errorf("the healer was handed %q, want %q", heals.handed, tt.want)
			}
		})
	}
}

// orderedBot is a fake botregistry.Orderable of a fixed snapshot: it records
// the commands handed to it, on the organizer's goroutine.
type orderedBot struct {
	st     botclient.Status
	handed []string
}

func (b *orderedBot) Status() botclient.Status { return b.st }

func (b *orderedBot) Command(c botclient.Command) (<-chan error, error) {
	b.handed = append(b.handed, c.String())
	return make(chan error, 1), nil
}

// tickClock is a botclient.Clock of one timer the test fires by hand; rearmed
// gets a signal at each Reset.
type tickClock struct {
	fire    chan time.Time
	rearmed chan struct{}
}

func (c *tickClock) Now() time.Time                         { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
func (c *tickClock) NewTimer(time.Duration) botclient.Timer { return c }
func (c *tickClock) C() <-chan time.Time                    { return c.fire }
func (c *tickClock) Reset(time.Duration)                    { c.rearmed <- struct{}{} }
func (c *tickClock) Stop()                                  {}

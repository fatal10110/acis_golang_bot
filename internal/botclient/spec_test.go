package botclient_test

// The spec suite (docs/composition.md section 1, BT2): the brain seen from
// outside, events in and frames out. A spec's name starts with TestSpec. It
// asserts the frames by opcode and fields, the rule that wrote them and a
// bound on when, never an instant or an outcome of the random source.

import (
	"math/rand/v2"
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// specStart is the instant every spec's clock starts at.
var specStart = time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)

// selfID is the spec bot's own object id.
const selfID int32 = 0x10000001

// spec drives one bot. now is where its clock stands; sent are the frames
// written and not yet read.
type spec struct {
	t    *testing.T
	d    *botclient.Driver
	now  time.Time
	sent []botclient.Sent
	// broke takes a frame that breaks a pacing limit; it fails the spec.
	broke func(error)
	// skipsUndecoded makes next and framesFor pass over the frames the suite
	// has no decoder for, as heard does, instead of failing the spec: a
	// history whose frames depend on a draw of the driver's seed sets it.
	skipsUndecoded bool
}

// specConfig is the brain configuration the specs start from: the default
// persona with the choices it draws by chance turned off.
func specConfig() botclient.BrainConfig {
	p := botclient.DefaultPersona()
	p.IdleChance = 0
	return botclient.BrainConfig{Persona: p}
}

// newSpec builds the suite's driver over the brain the bot plays with.
func newSpec(t *testing.T, cfg botclient.BrainConfig) *spec {
	t.Helper()
	return newSpecOf(t, cfg, botclient.NewBrain)
}

// newSpecOf is newSpec over a brain that build builds: for a spec that holds
// on to the brain or stands between it and its sender. It is the one place
// that makes a spec's driver, and so where the checks over every frame of the
// suite are installed: the pacing limits (botclient.Limits). Each of opts
// sets what of the Bot's configuration is not the brain's.
func newSpecOf(t *testing.T, cfg botclient.BrainConfig, build botclient.BrainFunc, opts ...func(*botclient.BotConfig)) *spec {
	t.Helper()
	rng := rand.New(rand.NewPCG(1, 2))
	ch, err := botclient.NewCharacter(botnames.DefaultMarker, "bot1", rng)
	if err != nil {
		t.Fatal(err)
	}
	s := &spec{t: t, now: specStart, broke: func(err error) { t.Helper(); t.Error(err) }}
	var limits botclient.Limits
	bot := botclient.BotConfig{Character: ch, Brain: cfg}
	for _, o := range opts {
		o(&bot)
	}
	s.d, err = botclient.NewDriver(botclient.SessionConfig{}, "bot1", bot, rng, specStart,
		func(w *botclient.World, q *botclient.Events, out botclient.Sender, clock botclient.Clock, cfg botclient.BrainConfig) *botclient.Brain {
			// Every session starts its limits over, as it does its pacer.
			limits.Start(clock.Now())
			return build(w, q, out, clock, cfg)
		})
	if err != nil {
		t.Fatal(err)
	}
	s.d.Observe(func(f botclient.Sent) {
		if err := limits.Check(f); err != nil {
			s.broke(err)
		}
	})
	return s
}

// enter starts the session with the burst.
func (s *spec) enter(burst ...botclient.Event) {
	s.d.Enter(s.now, botclient.Self{ObjectID: selfID, Name: "bot1"}, burst...)
	s.sent = append(s.sent, s.d.Sent()...)
}

// feed hands the brain one batch of events now.
func (s *spec) feed(evs ...botclient.Event) {
	s.t.Helper()
	if err := s.d.Events(s.now, evs...); err != nil {
		s.t.Fatalf("events: %v", err)
	}
	s.sent = append(s.sent, s.d.Sent()...)
}

// next is the next frame the brain writes, decoded, with the rule that wrote
// it. It plays the timer on until there is one and fails the spec when none
// comes within the bound. A frame the suite cannot decode fails the spec,
// unless it is set to skip those (skipsUndecoded).
func (s *spec) next(within time.Duration) (string, botwire.ClientPacket) {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		for len(s.sent) == 0 {
			due := s.d.Due()
			if due.IsZero() || due.After(deadline) {
				s.t.Fatalf("no frame within %s", within)
			}
			s.now = due
			if _, err := s.d.Wake(due); err != nil {
				s.t.Fatalf("wake: %v", err)
			}
			s.sent = append(s.sent, s.d.Sent()...)
		}
		f := s.sent[0]
		s.sent = s.sent[1:]
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err == nil {
			return f.Rule, p
		}
		if !s.skipsUndecoded {
			s.t.Fatal(err)
		}
	}
}

// want fails the spec unless the next frame, within the bound, is want,
// written by rule.
func (s *spec) want(within time.Duration, rule string, want botwire.ClientPacket) {
	s.t.Helper()
	gotRule, got := s.next(within)
	if gotRule != rule || !reflect.DeepEqual(got, want) {
		s.t.Fatalf("next frame = rule %q %#v, want rule %q %#v", gotRule, got, rule, want)
	}
}

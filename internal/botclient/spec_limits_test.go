package botclient_test

// The pacing limits as specs (docs/composition.md section 1, BT4). The check
// itself holds over every frame of every spec (newSpecOf); here are what it
// refuses, and the keepalive against the server's idle close.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: kernel.
//
// TestSpecKeepalive: a bot with nothing to do is never silent for longer than
// five minutes, from its entry on and keepalive after keepalive, so the
// server's close of a connection silent for 15 never comes.
func TestSpecKeepalive(t *testing.T) {
	s := newSpec(t, specConfig())
	s.enter(me(0, 20, 0))
	for range 24 {
		s.want(5*time.Minute, "", botwire.ClientValidatePosition{})
	}
}

// Features: kernel, siege.
//
// TestSpecSiegeListsKeepTheBypassGate: a bot in a siege asks the castles'
// lists one after the other through the bypass gate. Here it is prompted to
// decide again 400 ms after each request, inside the gate, and the request
// still waits: the check fails the spec if two go out that close.
func TestSpecSiegeListsKeepTheBypassGate(t *testing.T) {
	cfg := specConfig()
	cfg.Persona.PvP.Siege = true
	cfg.Travel = &botclient.TravelMap{}
	cfg.ReactMin, cfg.ReactMax = 400*time.Millisecond, 400*time.Millisecond
	s := newSpec(t, cfg)
	self := me(0, 40, 0)
	s.enter(self)
	// The siege state comes with the bot's own info.
	self.Relation = botwire.UserRelationSiegeAttacker
	s.feed(self)
	for castle := int32(1); castle <= 9; castle++ {
		s.want(5*time.Second, "siege", botwire.ClientRequestSiegeAttackerList{CastleID: castle})
		s.feed(vitals(100-castle, 100))
	}
}

// Features: kernel.
//
// TestSpecLimitsCatch: a spec whose frames break a limit fails. The brain's
// pacer lets no such frames out, so the spec writes them to the brain's sender
// itself.
func TestSpecLimitsCatch(t *testing.T) {
	for _, tt := range []struct {
		name   string
		apart  time.Duration
		caught int
	}{
		{"two bypasses 400 ms apart", 400 * time.Millisecond, 1},
		{"two bypasses 500 ms apart", 500 * time.Millisecond, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out botclient.Sender
			var clock *botclient.FakeClock
			s := newSpecBuilt(t, specConfig(), func(w *botclient.World, q *botclient.Events, o botclient.Sender, c botclient.Clock, cfg botclient.BrainConfig, brain func(botclient.Sender) botclient.Stepped) botclient.Stepped {
				out, clock = o, c.(*botclient.FakeClock)
				return brain(o)
			})
			var caught []error
			s.broke = func(err error) { caught = append(caught, err) }
			s.enter(me(0, 20, 0))
			bypass := botwire.EncodeRequestBypassToServer("x")
			if err := out.Send(bypass); err != nil {
				t.Fatal(err)
			}
			clock.Advance(tt.apart)
			if err := out.Send(bypass); err != nil {
				t.Fatal(err)
			}
			if len(caught) != tt.caught {
				t.Fatalf("the check caught %v, want %d", caught, tt.caught)
			}
		})
	}
}

// TestLimits checks the check against the bot's own numbers: the frame at each
// limit passes and the one a nanosecond before it does not.
func TestLimits(t *testing.T) {
	type frame struct {
		at    time.Duration
		frame []byte
		ok    bool
	}
	type test struct {
		name   string
		frames []frame
	}
	var (
		emote     = botwire.EncodeRequestSocialAction(1)
		say       = botwire.EncodeSay2("x", botwire.ChatAll)
		bypass    = botwire.EncodeRequestBypassToServer("x")
		attackers = botwire.EncodeRequestSiegeAttackerList(1)
		defenders = botwire.EncodeRequestSiegeDefenderList(1)
		drop      = botwire.EncodeRequestDropItem(1, 1, botclient.Point{})
		craft     = botwire.EncodeRequestRecipeItemMakeSelf(1)
		crystal   = botwire.EncodeRequestCrystallizeItem(1, 1)
		order     = botwire.EncodeRequestRecipeShopMakeItem(1, 1)
		multiSell = botwire.EncodeMultiSellChoose(1, 1, 1)
		plain     = botwire.EncodeAppearing()
	)
	var tests []test
	for _, g := range []struct {
		name          string
		first, second []byte
		gap           time.Duration
	}{
		{"emote", emote, emote, 3 * time.Second},
		{"chat", say, say, 3 * time.Second},
		{"bypass", bypass, bypass, 500 * time.Millisecond},
		{"siege lists share the bypass gate", attackers, defenders, 500 * time.Millisecond},
		{"a bypass gates a siege list", bypass, attackers, 500 * time.Millisecond},
		{"drop", drop, drop, 2 * time.Second},
		{"craft", craft, craft, 500 * time.Millisecond},
		{"crystallize shares the craft gate", craft, crystal, 500 * time.Millisecond},
		{"an order shares the craft gate", crystal, order, 500 * time.Millisecond},
		{"multisell", multiSell, multiSell, 500 * time.Millisecond},
	} {
		tests = append(tests,
			test{g.name + " at its gap", []frame{{0, g.first, true}, {g.gap, g.second, true}}},
			test{g.name + " before its gap", []frame{{0, g.first, true}, {g.gap - 1, g.second, false}}},
		)
	}
	// burst is n plain frames at at.
	burst := func(at time.Duration, n int) []frame {
		var frames []frame
		for range n {
			frames = append(frames, frame{at, plain, true})
		}
		return frames
	}
	const refill = 200 * time.Millisecond
	tests = append(tests,
		test{"gates are separate", []frame{{0, emote, true}, {0, say, true}, {0, bypass, true}, {0, drop, true}, {0, craft, true}, {0, multiSell, true}}},
		test{"an eleventh frame at once", append(burst(0, 10), frame{0, plain, false})},
		test{"a frame refills in 200 ms", append(burst(0, 10), frame{refill, plain, true})},
		test{"and not sooner", append(burst(0, 10), frame{refill - 1, plain, false})},
		test{"a long silence fills no more than the burst", append(burst(time.Hour, 10), frame{time.Hour, plain, false})},
		test{"a gated frame spends the bucket", append(burst(0, 9), frame{0, bypass, true}, frame{0, plain, false})},
	)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var l botclient.Limits
			check := func() {
				t.Helper()
				l.Start(specStart)
				for i, f := range tt.frames {
					err := l.Check(botclient.Sent{At: specStart.Add(f.at), Frame: f.frame})
					if (err == nil) != f.ok {
						t.Fatalf("frame %d at %s: %v, want ok %v", i, f.at, err, f.ok)
					}
				}
			}
			check()
			// A new session starts over: a full bucket and every gate free.
			check()
		})
	}
}

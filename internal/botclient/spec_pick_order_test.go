package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The spec of the order a spot pick asks its checks in (#1385): the cheap
// checks first and the pack-fight model only of the spots left. What a bot
// claims and where it goes do not change with it. What the model decides
// among spots (a pack too strong for a stat, a band's lowest member) needs
// monsters in the spots and stays in spots_pick_order_test.go, which also
// asserts that a spot beyond the straight-line reach is never fought.

// pickBeyondReach is the X of a spot past max(MaxTravel, Wander), 40000, of a
// bot at the origin.
const pickBeyondReach int32 = 50000

// firstWalk plays s on for a minute and says where the bot goes: the X of
// the first walk of rule spot, -1 for the gatekeeper trip, or 0 for neither.
func (s *spec) firstWalk() int32 {
	s.t.Helper()
	for _, f := range s.played(time.Minute) {
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil {
			s.t.Fatal(err)
		}
		switch move, ok := p.(botwire.ClientMoveBackwardToLocation); {
		case f.Rule == "travel":
			return -1
		case f.Rule == "spot" && ok:
			return move.To.X
		}
	}
	return 0
}

// Features: spots, trip, party.
//
// A bot claims the same spot, or plans the same trip, whatever order its
// pick asks its checks in: the near of the spots that fit, never one past
// its straight-line reach, a leader's and a support healer's the same, and
// the fallback below its levels, and none where none fits.
func TestSpecPickOrderClaims(t *testing.T) {
	healer := func(b *botclient.BotConfig) { b.Preset = "support" }
	for _, tt := range []struct {
		name   string
		cfg    func(t *testing.T) botclient.BrainConfig
		sight  []botclient.Event
		opts   []func(*botclient.BotConfig)
		member bool
		want   int32 // the X walked to, -1 for the trip, 0 for none
	}{
		{name: "solo, the near of two", cfg: func(t *testing.T) botclient.BrainConfig {
			return onSpots(t, spotAt("far", 1500, 18, 22), spotAt("near", 700, 18, 22))
		}, want: 700},
		{name: "solo, a fitting spot past the reach", cfg: func(t *testing.T) botclient.BrainConfig {
			return onSpots(t, spotAt("beyond", pickBeyondReach, 18, 22), spotAt("near", 1500, 18, 22))
		}, want: 1500},
		{name: "solo, only a spot past the reach", cfg: func(t *testing.T) botclient.BrainConfig {
			return onSpots(t, spotAt("beyond", pickBeyondReach, 18, 22))
		}},
		{name: "no spot fits", cfg: func(t *testing.T) botclient.BrainConfig {
			return onSpots(t, spotAt("high", 1500, 40, 45))
		}},
		{name: "only a spot below its levels: the fallback", cfg: func(t *testing.T) botclient.BrainConfig {
			return onSpots(t, spotAt("low", 700, 3, 6), spotAt("high", 1500, 40, 45))
		}, want: 700},
		{name: "support healer", cfg: func(t *testing.T) botclient.BrainConfig {
			return onSpots(t, spotAt("far", 1500, 18, 22), spotAt("near", 700, 18, 22))
		}, opts: []func(*botclient.BotConfig){healer}, sight: []botclient.Event{botclient.SkillList{Skills: []botclient.KnownSkill{{ID: 1011, Level: 1}}}}, want: 700},
		{name: "leader with a crew", cfg: func(t *testing.T) botclient.BrainConfig {
			return onSpots(t, spotAt("far", 1500, 18, 22), spotAt("near", 700, 18, 22))
		}, member: true, want: 700},
		{name: "bot with a trip", cfg: keeperConfig, sight: []botclient.Event{itemGained(adenaObj, adenaID, 5000)}, want: -1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpecOf(t, tt.cfg(t), botclient.NewBrain, tt.opts...)
			s.enter(append([]botclient.Event{hunter()}, tt.sight...)...)
			if tt.member {
				s.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{leaderRow}})
			}
			if got := s.firstWalk(); got < tt.want-200 || got > tt.want+200 {
				t.Fatalf("first walk to x %d, want x %d (-1 trip, 0 none)", got, tt.want)
			}
		})
	}
}


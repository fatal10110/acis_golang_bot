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

// What a bot does in the minute after it enters: walks to a spot, plans the
// gatekeeper trip, or neither.
const (
	goesNowhere = iota
	goesToSpot
	goesOnTrip
)

// firstGoing plays s on for a minute and says where the bot goes: the first
// walk of rule spot (kind goesToSpot, with its X), a frame of rule travel
// (goesOnTrip), or neither.
func (s *spec) firstGoing() (kind int, x int32) {
	s.t.Helper()
	for _, f := range s.played(time.Minute) {
		p, err := botwire.DecodeClientPacket(f.Frame)
		if err != nil {
			s.t.Fatal(err)
		}
		switch move, ok := p.(botwire.ClientMoveBackwardToLocation); {
		case f.Rule == "travel":
			return goesOnTrip, 0
		case f.Rule == "spot" && ok:
			return goesToSpot, move.To.X
		}
	}
	return goesNowhere, 0
}

// Features: spots, trip, party.
//
// A bot claims the same spot, or plans the same trip, whatever order its
// pick asks its checks in: the near of the spots that fit, never one past
// its straight-line reach, a party leader's (of a player: no bot crew, which a lead slot gives) and a support healer's the same, and
// the fallback below its levels, and none where none fits.
func TestSpecPickOrderClaims(t *testing.T) {
	healer := func(b *botclient.BotConfig) { b.Preset = "support" }
	for _, tt := range []struct {
		name   string
		cfg    func(t *testing.T) botclient.BrainConfig
		sight  []botclient.Event
		opts   []func(*botclient.BotConfig)
		member bool
		kind   int   // what the bot does
		x      int32 // the X of the spot it walks to
	}{
		{name: "solo, the near of two", cfg: func(t *testing.T) botclient.BrainConfig {
			return onSpots(t, spotAt("far", 1500, 18, 22), spotAt("near", 700, 18, 22))
		}, kind: goesToSpot, x: 700},
		{name: "solo, a fitting spot past the reach", cfg: func(t *testing.T) botclient.BrainConfig {
			return onSpots(t, spotAt("beyond", pickBeyondReach, 18, 22), spotAt("near", 1500, 18, 22))
		}, kind: goesToSpot, x: 1500},
		{name: "solo, only a spot past the reach", cfg: func(t *testing.T) botclient.BrainConfig {
			return onSpots(t, spotAt("beyond", pickBeyondReach, 18, 22))
		}},
		{name: "no spot fits", cfg: func(t *testing.T) botclient.BrainConfig {
			return onSpots(t, spotAt("high", 1500, 40, 45))
		}},
		{name: "only a spot below its levels: the fallback", cfg: func(t *testing.T) botclient.BrainConfig {
			return onSpots(t, spotAt("low", 700, 3, 6), spotAt("high", 1500, 40, 45))
		}, kind: goesToSpot, x: 700},
		{name: "support healer", cfg: func(t *testing.T) botclient.BrainConfig {
			return onSpots(t, spotAt("far", 1500, 18, 22), spotAt("near", 700, 18, 22))
		}, opts: []func(*botclient.BotConfig){healer}, sight: []botclient.Event{botclient.SkillList{Skills: []botclient.KnownSkill{{ID: 1011, Level: 1}}}}, kind: goesToSpot, x: 700},
		{name: "leader of a player, no bot crew", cfg: func(t *testing.T) botclient.BrainConfig {
			return onSpots(t, spotAt("far", 1500, 18, 22), spotAt("near", 700, 18, 22))
		}, member: true, kind: goesToSpot, x: 700},
		{name: "bot with a trip", cfg: keeperConfig, sight: []botclient.Event{itemGained(adenaObj, adenaID, 5000)}, kind: goesOnTrip},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpecOf(t, tt.cfg(t), botclient.NewBrain, tt.opts...)
			s.enter(append([]botclient.Event{hunter()}, tt.sight...)...)
			if tt.member {
				s.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{leaderRow}})
			}
			kind, x := s.firstGoing()
			if kind != tt.kind || kind == goesToSpot && (x < tt.x-200 || x > tt.x+200) {
				t.Fatalf("goes %d (0 nowhere, 1 spot, 2 trip) to x %d, want %d to x %d", kind, x, tt.kind, tt.x)
			}
		})
	}
}

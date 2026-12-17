package botclient

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// newCarryLeader is a level 30 bot at the origin carrying 5000 adena that
// leads Abel, level 5, under a lead slot: spot "own" of its own level lies in
// walking reach, spot "far" of Abel's past the wall, near testTravelMap's
// destination 2. carried marks Abel joined stranded (PartyClaims.carry), with
// no adena.
func newCarryLeader(t *testing.T, carried bool) *Brain {
	t.Helper()
	b := newSpotBrain(t, 30, testSpot("own", 1000, 0, 28, 32, 9), testSpot("far", travelFar, 0, 3, 7, 9))
	b.cfg.link = newSlotLink(standing{})
	b.setPartySlot(lead("Abel"))
	feed(t, b, 0, leadWindow(mate(abelID, 5)))
	b.persona.Newbie.MaxLevel = 0
	b.cfg.Travel = testTravelMap()
	b.world.Inventory.Items = map[int32]Item{1: {ObjectID: 1, TemplateID: adenaID, Count: 5000}}
	b.world.Objects = map[int32]*Object{}
	b.cfg.PartyClaims = NewPartyClaims()
	if carried {
		b.cfg.PartyClaims.Carry("Abel", true, 0)
	}
	return b
}

// TestStatusCarryTrip checks the carry trip on the snapshot (#1045): a free
// level 30 leader carrying a stranded level 5 member, no spot of their band
// in walking reach, plans its gatekeeper trip to one and publishes CarryTrip
// with no spot, the organizer's cue to hold its party's no-spot timer; one
// carrying nobody on the same trip publishes none and reports the trip as its
// errand (Status.Errand), and one whose fare call
// failed takes no trip, logs why at INFO and farms its own spot.
func TestStatusCarryTrip(t *testing.T) {
	tests := []struct {
		name            string
		carried, unpaid bool
		trip, carryTrip bool
		spot, logged    string
		errand          string
	}{
		{name: "carrying a stranded member: the trip", carried: true, trip: true, carryTrip: true},
		{name: "carrying nobody: a trip, no carry, an errand", trip: true, errand: "travel"},
		{name: "carrying, a fare call failed: its own spot", carried: true, unpaid: true, spot: "own", logged: noTripUnpaid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newCarryLeader(t, tt.carried)
			var logged bytes.Buffer
			b.log = slog.New(slog.NewTextHandler(&logged, nil))
			b.cfg.log = b.log
			now := at(time.Second)
			if tt.unpaid {
				b.trip.unpaidUntil = now.Add(fareRetry)
			}
			b.ruleSpot(now)
			b.publishStatus(now, true)
			st := b.Status()
			if b.trip.v.active() != tt.trip || st.CarryTrip != tt.carryTrip || st.Spot != tt.spot {
				t.Fatalf("trip %v CarryTrip %v spot %q, want %v %v %q", b.trip.v.active(), st.CarryTrip, st.Spot, tt.trip, tt.carryTrip, tt.spot)
			}
			if st.Errand != tt.errand {
				t.Fatalf("Errand %q, want %q", st.Errand, tt.errand)
			}
			out := logged.String()
			if tt.logged == "" && strings.Contains(out, "no carry trip") {
				t.Fatalf("logged %q, want no carry trip line", out)
			}
			if tt.logged != "" && !strings.Contains(out, "level=INFO msg=\""+tt.logged+"\"") {
				t.Fatalf("logged %q, want %q at INFO", out, tt.logged)
			}
		})
	}
}

// TestStatusErrand checks the town errand on the snapshot (#1045): the rule
// of the latest decision when it walks the bot to a town NPC, a trainer
// visit under way whatever rule took the turn last, the town preparation;
// none for a farming rule or a gatekeeper trip.
func TestStatusErrand(t *testing.T) {
	tests := []struct {
		name  string
		rule  string
		setup func(b *Brain)
		want  string
	}{
		{name: "farming", rule: "farm"},
		{name: "gatekeeper trip", rule: "travel"},
		{name: "trainer", rule: "train", want: "train"},
		{name: "class master", rule: "classchange", want: "classchange"},
		{name: "merchant", rule: "shop", want: "shop"},
		{name: "supply trip", rule: "supply", want: "supply"},
		{name: "trainer visit, a rest took the turn", rule: "rest", setup: func(b *Brain) { b.train.npc = 1 }, want: "train"},
		{name: "town preparation", rule: "idle", setup: func(b *Brain) { b.prep.armed = true }, want: errandPrep},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newTestBrain(t, DefaultPersona())
			linkBrain(b, standing{})
			b.lastRule = tt.rule
			if tt.setup != nil {
				tt.setup(b)
			}
			b.publishStatus(t0, true)
			if got := b.Status().Errand; got != tt.want {
				t.Fatalf("Errand %q, want %q", got, tt.want)
			}
		})
	}
}

// TestStatusCarryOffline checks an offline snapshot clears the errand and
// the carry trip (#1045): neither holds between sessions.
func TestStatusCarryOffline(t *testing.T) {
	bot := &Bot{cfg: SessionConfig{Clock: newFakeClock(t0)}}
	bot.link.board.Store(Status{Errand: "train", CarryTrip: true})
	bot.publish(StateReconnecting, nil)
	if st := bot.Status(); st.Errand != "" || st.CarryTrip {
		t.Fatalf("offline Errand %q CarryTrip %v, want none", st.Errand, st.CarryTrip)
	}
}

// TestStatusNoWayOut checks the leader's way out on the snapshot (#1045):
// NoWayOut for every no-spot reason that holds it where it stands, none for
// a full spot or a pick still to come.
func TestStatusNoWayOut(t *testing.T) {
	tests := []struct {
		why  string
		want bool
	}{
		{why: ""},
		{why: noSpotFull},
		{why: noSpotNone, want: true},
		{why: noSpotRoute, want: true},
		{why: noSpotUnfit, want: true},
		{why: noSpotUnplaced, want: true},
		{why: noSpotWater, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.why, func(t *testing.T) {
			b := newCarryLeader(t, false)
			b.spot.why = tt.why
			b.publishStatus(at(time.Second), true)
			if st := b.Status(); st.NoSpot != tt.why || st.NoWayOut != tt.want {
				t.Fatalf("NoSpot %q NoWayOut %v, want %q %v", st.NoSpot, st.NoWayOut, tt.why, tt.want)
			}
		})
	}
}

// TestLogNoCarryTrip checks the level of each no-carry-trip line (#1045):
// INFO for a new reason, DEBUG for the same one within noSpotLogEvery, INFO
// again once noSpotLogEvery passed or the reason changed.
func TestLogNoCarryTrip(t *testing.T) {
	b := newCarryLeader(t, true)
	var logged bytes.Buffer
	b.cfg.log = slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug}))
	steps := []struct {
		at     time.Duration
		unpaid bool
		level  string
		why    string
	}{
		{at: 0, level: "INFO", why: noTripNone},
		{at: time.Minute, level: "DEBUG", why: noTripNone},
		{at: noSpotLogEvery - time.Second, level: "DEBUG", why: noTripNone},
		{at: noSpotLogEvery, level: "INFO", why: noTripNone},
		{at: noSpotLogEvery + time.Minute, unpaid: true, level: "INFO", why: noTripUnpaid},
		{at: noSpotLogEvery + 2*time.Minute, unpaid: true, level: "DEBUG", why: noTripUnpaid},
		{at: noSpotLogEvery + 3*time.Minute, level: "INFO", why: noTripNone},
	}
	for i, s := range steps {
		now := at(s.at)
		b.trip.unpaidUntil = time.Time{}
		if s.unpaid {
			b.trip.unpaidUntil = now.Add(fareRetry)
		}
		logged.Reset()
		b.logNoCarryTrip(now)
		if want := "level=" + s.level + " msg=\"" + s.why + "\""; !strings.Contains(logged.String(), want) {
			t.Fatalf("step %d (at %v): logged %q, want %q", i, s.at, logged.String(), want)
		}
	}
}

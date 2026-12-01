package botclient

import (
	"bytes"
	"log/slog"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// enteringBrain is a brain built as play builds it: over a World that has
// consumed the enter-world burst's UserInfo (GameConn.enterGame hands it
// over in Self, so the brain never sees it as an event), its logger writing
// JSON to buf, with a death window so the repeated-death breaker records.
func enteringBrain(t *testing.T, buf *bytes.Buffer) (*Brain, *fakeClock) {
	t.Helper()
	clock := newFakeClock(t0)
	p := DefaultPersona()
	p.IdleChance = 0
	p.Spots.DeathWindow = time.Hour
	b := NewBrain(newTestWorld(t), NewEvents(64), &recordSender{}, clock, BrainConfig{Persona: p, Rand: rand.New(rand.NewPCG(1, 2))})
	b.log = slog.New(slog.NewJSONHandler(buf, nil))
	b.start(t0)
	return b, clock
}

// TestEnteredDead checks the bot's own Die before its first decision is the
// character entering the world dead (#853): its "bot: died" record says
// entered_dead, and the repeated-death breaker's count skips it. Any other
// own Die is a death of the session, flagged not entered_dead and counted.
func TestEnteredDead(t *testing.T) {
	tests := []struct {
		name string
		// events are handled in one batch at the death's time; decided
		// first runs a decision (wake) before it.
		events  []Event
		decided bool
		// want is the record's entered_dead; counted whether the death is a
		// death of this session; none for no record at all.
		want, counted, none bool
	}{
		{
			name:   "the first own Die, no decision yet",
			events: []Event{Die{ObjectID: selfID}},
			want:   true,
		},
		{
			name:    "Die after the first decision",
			events:  []Event{Die{ObjectID: selfID}},
			decided: true, counted: true,
		},
		{
			name:   "a second Die is the dead bot's, no record",
			events: []Event{Die{ObjectID: selfID}, Die{ObjectID: selfID}},
			want:   true,
		},
		{
			name:   "another object's Die",
			events: []Event{Die{ObjectID: pcID}}, none: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			b, clock := enteringBrain(t, &buf)
			if tt.decided {
				clock.Advance(time.Minute)
				if err := b.wake(clock.Now()); err != nil {
					t.Fatal(err)
				}
			}
			if err := b.handle(tt.events, at(2*time.Minute)); err != nil {
				t.Fatal(err)
			}
			got := deathRecords(t, &buf, "bot: died")
			if tt.none {
				if len(got) != 0 {
					t.Fatalf("records %v, want none", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("%d records %v, want 1", len(got), got)
			}
			if v, ok := got[0]["entered_dead"]; !ok || v != tt.want {
				t.Errorf("entered_dead = %v (present %v), want %v", v, ok, tt.want)
			}
			wantDeaths := 0
			if tt.counted {
				wantDeaths = 1
			}
			if n := len(b.spot.deaths); n != wantDeaths {
				t.Errorf("breaker deaths = %d, want %d", n, wantDeaths)
			}
		})
	}
}

// TestEnteredDeadStay checks the stay's death count skips a Die the bot
// entered the world with (#853): the stay still ends, with no death in its
// record.
func TestEnteredDeadStay(t *testing.T) {
	b, q, r := newStayBrain(t)
	self := b.world.Self.ObjectID
	r.arrive(0)
	b.entry = entryEntering
	r.at(time.Minute, Die{ObjectID: self})
	got := drainOutcomes(q)
	if len(got) != 1 || got[0].Deaths != 0 {
		t.Fatalf("records %+v, want one with no death", got)
	}
}

// TestEnteredDeadPvP checks a bot that enters the world dead leaves the
// death counters of a session's fights alone (#853): the PvP death metric
// of a player's kill, the siege's deaths and the arena trip's deaths; the
// same Die after the first decision counts.
func TestEnteredDeadPvP(t *testing.T) {
	arena := box(-500, -500, 500, 500)
	for _, entering := range []bool{true, false} {
		phase, when := entryEntering, "entering"
		if !entering {
			phase, when = entrySettled, "settled"
		}
		t.Run(when+" player kill", func(t *testing.T) {
			b := pvpBrain(t, false, nil)
			reg := metered(b)
			b.entry = phase
			b.handleOne(t, hitSelf(pcID, 10), t0)
			b.handleOne(t, Die{ObjectID: selfID}, at(time.Second))
			got := reg.Collect(at(time.Second)).PvPDeaths
			var n uint64
			for _, v := range got {
				n += v
			}
			if want := map[bool]uint64{true: 0, false: 1}[entering]; n != want {
				t.Errorf("entering %v: pvp deaths %v, want %d", entering, got, want)
			}
		})
		t.Run(when+" siege", func(t *testing.T) {
			b := siegeBrain(t, true, Point{X: 4500, Y: 2000})
			siegeSide(b, botwire.UserRelationSiegeAttacker, t0)
			b.pvp.siege.castle = siegeCastle
			b.entry = phase
			b.handleOne(t, Die{ObjectID: selfID}, at(time.Second))
			if want := map[bool]int{true: 0, false: 1}[entering]; b.pvp.siege.deaths != want {
				t.Errorf("entering %v: siege deaths %d, want %d", entering, b.pvp.siege.deaths, want)
			}
		})
		t.Run(when+" arena trip", func(t *testing.T) {
			b := huntBrain(t)
			b.persona.Death = restartToVillage
			b.spot.held = false
			arenaTripAt(b, arena)
			b.world.Self.move = stopAt(Point{})
			b.entry = phase
			b.handleOne(t, hitSelf(pcID, 50), t0)
			b.handleOne(t, Die{ObjectID: selfID}, at(time.Second))
			if want := map[bool]int{true: 0, false: 1}[entering]; len(b.karma.arenaDeaths) != want {
				t.Errorf("entering %v: arena deaths %d, want %d", entering, len(b.karma.arenaDeaths), want)
			}
		})
	}
}

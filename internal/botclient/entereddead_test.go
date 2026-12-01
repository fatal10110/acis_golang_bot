package botclient

import (
	"bytes"
	"testing"
	"time"
)

// TestEnteredDead checks a Die for the bot's own object that arrives after
// the session's first UserInfo and before its first decision is the
// character entering the world dead (#853): its "bot: died" record says
// entered_dead, and the repeated-death breaker's count skips it. Any other own Die is a death of the
// session, flagged not entered_dead and counted.
func TestEnteredDead(t *testing.T) {
	tests := []struct {
		name string
		// events are handled in one batch at the death's time; decided first
		// runs a decision before it.
		events  []Event
		decided bool
		// want is the record's entered_dead; counted whether the death is a
		// death of this session; none for no record at all.
		want, counted, none bool
	}{
		{
			name:   "UserInfo then Die, no decision yet",
			events: []Event{UserInfo{ObjectID: selfID}, Die{ObjectID: selfID}},
			want:   true,
		},
		{
			name:    "Die after the first decision",
			events:  []Event{UserInfo{ObjectID: selfID}, Die{ObjectID: selfID}},
			decided: true, counted: true,
		},
		{
			name:   "Die with no UserInfo seen",
			events: []Event{Die{ObjectID: selfID}}, counted: true,
		},
		{
			name:   "a second Die is the dead bot's, no record",
			events: []Event{UserInfo{ObjectID: selfID}, Die{ObjectID: selfID}, Die{ObjectID: selfID}},
			want:   true,
		},
		{
			name:   "another object's Die",
			events: []Event{UserInfo{ObjectID: selfID}, Die{ObjectID: deathMobA}}, none: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			b := deathLogBrain(t, &buf)
			b.world.Self.ObjectID = selfID
			b.persona.Spots.DeathWindow = time.Hour
			if tt.decided {
				b.decide(at(time.Second))
				b.entry = entrySettled
			}
			if err := b.handle(tt.events, at(deathLogDie)); err != nil {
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
	b.entry = entryNew
	r.at(time.Minute, UserInfo{ObjectID: self}, Die{ObjectID: self})
	got := drainOutcomes(q)
	if len(got) != 1 || got[0].Deaths != 0 {
		t.Fatalf("records %+v, want one with no death", got)
	}
}

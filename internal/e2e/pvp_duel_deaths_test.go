package e2e

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestDuelDeathsVerdict pins how the duel scenarios sort a death (#1527): before the duel's
// ExDuelEnd it is the one case the server allows, after it a defect.
func TestDuelDeathsVerdict(t *testing.T) {
	const me, foe = int32(1), int32(2)
	tests := []struct {
		name   string
		events []botclient.Event
		killed bool
		fails  bool
	}{
		{name: "no death", events: []botclient.Event{botclient.ExDuelEnd{}}},
		{name: "a death before the end", events: []botclient.Event{botclient.Die{ObjectID: foe}, botclient.ExDuelEnd{}}, killed: true},
		{name: "a death after the end", events: []botclient.Event{botclient.ExDuelEnd{}, botclient.Die{ObjectID: me}}, fails: true},
		{name: "a death of another creature", events: []botclient.Event{botclient.Die{ObjectID: 9}, botclient.ExDuelEnd{}, botclient.Die{ObjectID: 9}}},
		{name: "before in one stream and after in the other", events: []botclient.Event{botclient.Die{ObjectID: me}, botclient.ExDuelEnd{}, botclient.Die{ObjectID: me}}, killed: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d duelDeaths
			for _, ev := range tt.events {
				d.note(ev)
			}
			killed, err := d.verdict(me, foe)
			if killed != tt.killed || (err != nil) != tt.fails {
				t.Fatalf("verdict = %v, %v; want killed %v, fails %v", killed, err, tt.killed, tt.fails)
			}
		})
	}
}

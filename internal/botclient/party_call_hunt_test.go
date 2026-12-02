package botclient

import (
	"testing"
	"time"
)

// TestPartyCallHunt checks a pvp bot's hunt holds it out of its farming phase
// for as long as the fight is on (Status.PartyCall, #1008), not only on the
// decisions rule "hunt" makes: it holds while the bot keeps the hunted player
// as its target in combat, and ends when that player dies, leaves sight, or
// the bot drops it.
func TestPartyCallHunt(t *testing.T) {
	start := func(t *testing.T) *Brain {
		t.Helper()
		b := huntBrain(t)
		b.handleOne(t, CharInfo{ObjectID: pcID, Name: foeName, Pos: Point{Y: 300}, PvPFlag: 1}, t0)
		if got := b.partyCall(at(time.Second)); got != "" {
			t.Fatalf("partyCall before the hunt = %q, want none", got)
		}
		if !fightsWith(b, "hunt", pcID, at(time.Second)) {
			t.Fatal("rule hunt did not take the flagged player")
		}
		// The server answers the select, the fight goes on in combat, where
		// rule hunt no longer matches.
		b.world.Target, b.world.Self.InCombat = pcID, true
		if rule, _ := b.decide(at(2 * time.Second)); rule == "hunt" {
			t.Fatal("rule hunt matched in combat")
		}
		return b
	}
	tests := []struct {
		name string
		end  func(b *Brain)
		want string
	}{
		{name: "fight on", end: func(*Brain) {}, want: "hunt"},
		{name: "player dead", end: func(b *Brain) { b.world.Objects[pcID].Dead = true }},
		{name: "player out of sight", end: func(b *Brain) { delete(b.world.Objects, pcID) }},
		{name: "target dropped", end: func(b *Brain) { b.world.Target, b.engaged = 0, 0 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := start(t)
			tt.end(b)
			if got := b.partyCall(at(3 * time.Second)); got != tt.want {
				t.Fatalf("partyCall = %q, want %q", got, tt.want)
			}
		})
	}
}

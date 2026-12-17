package botclient

import (
	"bytes"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestDeathLogMinion checks a death to a minion of the spot (#1234) is
// recorded as before the spot's minions were known: not a monster of the
// spot (npc_of_spot false, its level from its template), so that the number
// #1108 is accepted on counts the same deaths in the runs before and after.
func TestDeathLogMinion(t *testing.T) {
	var buf bytes.Buffer
	b := deathLogBrain(t, &buf)
	b.cfg.Spots.spots[0].Minions = []datapack.Mob{{NPCID: deathTplOut, Level: deathLevelA, Count: 3}}
	i, ok := b.cfg.Spots.Claim([]int{0})
	if !ok {
		t.Fatal("spot not claimed")
	}
	b.spot.idx, b.spot.held = i, true
	now := at(deathLogDie)
	b.world.HitBy(deathMobOut, 50, now.Add(-1))
	if err := b.handle([]Event{Die{ObjectID: selfID}}, now); err != nil {
		t.Fatal(err)
	}
	got := deathRecords(t, &buf, deathPenaltyMsg)
	if len(got) != 1 || got[0]["npc"] != float64(deathTplOut) || got[0]["spot"] != deathLogSpotName || got[0]["npc_of_spot"] != false {
		t.Fatalf("records %v, want one at the spot by the minion with npc_of_spot false", got)
	}
}

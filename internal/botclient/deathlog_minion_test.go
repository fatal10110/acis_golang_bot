package botclient

import (
	"bytes"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestDeathLogMinion checks a death to an escort of the spot (Spot.Minions)
// is recorded as one to the spot's own monster: npc_of_spot true, with the
// escort's level (#1626).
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
	if len(got) != 1 || got[0]["npc"] != float64(deathTplOut) || got[0]["spot"] != deathLogSpotName || got[0]["npc_of_spot"] != true || got[0]["npc_level"] != float64(deathLevelA) {
		t.Fatalf("records %v, want one at the spot by the minion with npc_of_spot true, level %d", got, deathLevelA)
	}
}

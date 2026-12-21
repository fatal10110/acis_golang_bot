package charmodel

import (
	"os"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// benchSpots is the spot list the benchmark fights: the shipped datapack's
// spots when BOT_DATAPACK_XML is set, else synthetic spots of five mobs each
// across the levels.
func benchSpots(bm *testing.B) [][]datapack.Mob {
	bm.Helper()
	if dir := os.Getenv("BOT_DATAPACK_XML"); dir != "" {
		dp, err := datapack.Load(dir)
		if err != nil {
			bm.Fatal(err)
		}
		var spots [][]datapack.Mob
		for _, s := range dp.Spots() {
			spots = append(spots, s.Monsters)
		}
		return spots
	}
	var spots [][]datapack.Mob
	for lvl := 1; lvl <= 80; lvl++ {
		mobs := make([]datapack.Mob, 5)
		for i := range mobs {
			mobs[i] = datapack.Mob{NPCID: int32(lvl*10 + i), Level: lvl, Count: 3 + i, Combat: fightCombat(float64(40+lvl*3+i), 70)}
		}
		spots = append(spots, mobs)
	}
	return spots
}

// BenchmarkPackFight is one PackFight over every spot of the list, the work
// of one spot pick: targets and threats are the same mobs, as a spot's are.
func BenchmarkPackFight(bm *testing.B) {
	spots := benchSpots(bm)
	bm.ReportAllocs()
	for bm.Loop() {
		for _, mobs := range spots {
			PackFight(FightInput{Self: fightBot, Targets: mobs, Threats: mobs})
		}
	}
}

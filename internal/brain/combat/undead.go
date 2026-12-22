package combat

import "github.com/fatal10110/acis_golang_bot/internal/datapack"

// UndeadSpots are the cands, indices into spots, that are undead spots when
// the bot hunts undead: its row prefers them (ClassKit.UndeadSpots) and it is
// in no party (owner decision on #975 and #978: a solo Cleric or Bishop
// prefers the undead spots of its level in reach). Nil otherwise, and when the
// feature is off. A spot is undead when at least half of its monsters by spawn
// count are (TravelMap.UndeadSpot, which stays with the travel map).
func (c *Combat) UndeadSpots(spots []datapack.Spot, cands []int) map[int]bool {
	if c == nil || !c.kitOf().UndeadSpots || c.w.Party.In() {
		return nil
	}
	out := make(map[int]bool)
	for _, i := range cands {
		if c.travel.UndeadSpot(&spots[i]) {
			out[i] = true
		}
	}
	return out
}

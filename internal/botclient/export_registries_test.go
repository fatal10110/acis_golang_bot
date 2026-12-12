package botclient

import "time"

// The shared seam of what other bots did: the writes into the process's
// registries that stand for another bot of the process. The market and the
// boards take unexported values, so their writes go in the seam file of the
// feature that reads them.

// Claim is another bot's claim of the first spot of order with room.
func (r *SpotRegistry) Claim(order []int) (int, bool) { return r.claim(order) }

// Claim is bot's claim of the party leader named leader at now.
func (c *PartyClaims) Claim(leader string, bot int32, now time.Time) bool {
	return c.claim(leader, bot, now)
}

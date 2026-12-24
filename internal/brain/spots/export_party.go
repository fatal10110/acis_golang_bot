package spots

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// What the party's spot side reads of the spot that stays private here
// (docs/new-brain/party-spots.md): the earning mode's survival bound, the
// shore a bot standing in water picks from, the lower spot a bot in reach can
// claim, whether the latest pick stranded the bot, and the clocks of the
// no-spot line. Each is a fact or a constant of the spots, nil-safe.

// EarnMargin is the earning mode's survival bound (earnMargin): the party's kill
// time is judged by it as the bot's own is.
const EarnMargin = earnMargin

// NoSpotLogEvery is how often an unchanged no-spot reason repeats at INFO.
const NoSpotLogEvery = noSpotLogEvery

// Ashore is where the bot standing at here picks its spot from (ashore): here
// unless it stands in water; false when no landing is in reach. Off: false.
func (s *Spots) Ashore(here walk.NavPoint) (walk.NavPoint, bool) {
	if !s.active() {
		return walk.NavPoint{}, false
	}
	return s.ashore(here)
}

// ClaimableLower reports whether a spot under the bot's level window that passes
// the model lies in walking reach of here with room for it (claimableLower).
// False for a feature that is off.
func (s *Spots) ClaimableLower(here walk.NavPoint, now time.Time) bool {
	return s.active() && s.claimableLower(here, now)
}

// Stranding reports whether the latest pick left the bot no spot it can reach: none
// of its level in walking reach and no trip its adena pays (noSpotNone), every
// walk to a farther one unsafe (noSpotRoute), or none on the map fits it
// (noSpotUnfit). False for a feature that is off.
func (s *Spots) Stranding() bool {
	switch s.Why() {
	case noSpotNone, noSpotRoute, noSpotUnfit:
		return true
	}
	return false
}

// RetryLeft is how long until the bot may look for a spot again after finding
// none, negative once it may. Off: zero.
func (s *Spots) RetryLeft(now time.Time) time.Duration {
	if !s.active() {
		return 0
	}
	return s.visit.retryAt.Sub(now)
}

// HuntHolds reports whether the spot the bot holds is its party's hunt spot (huntHolds, DH5):
// the party's crafting loot keeper leases its receiver's order there. Off: false.
func (s *Spots) HuntHolds() bool { return s.active() && s.huntHolds() }

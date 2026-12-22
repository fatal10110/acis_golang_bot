package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partyclaim"
)

// partyclaim is one of the five packages every brain holds (docs/new-brain.md
// section 1): its entry has no feature, wire runs for every set, and it has no
// always part. Its three calls are the brain's part of botclient's
// partyclaim.go.
func init() {
	register(featureEntry{
		place: "partyclaim",
		tags:  []string{"partyclaim"},
		wire:  wirePartyClaim,
	})
}

// wirePartyClaim wires the party claims: tidyPartyClaim before the first rule
// of every decision, the claim given back when the party's window is deleted
// (the "partyClaim" handler of the ended list), and the release when the
// session ends.
//
// The present brain gives the claim back in the stop of the "rooms" row, which
// it runs whatever the persona names. That row is partyrooms', which a persona
// may not name, and supplyStop supplies only the owner's stop of a row; so the
// release is an end call of the brain's own: it runs after the stop column,
// before Run returns on every path, and giving back what is not held changes
// nothing, so partyrooms' stop of its own row, when it lands, runs before it
// harmlessly.
func wirePartyClaim(b *Brain) {
	c := valueOf(b, "partyclaim", func() *partyclaim.Claims {
		return partyclaim.New(b.cfg.PartyClaims, b.world)
	})
	b.supplyCall("tidyPartyClaim", c.Tidy)
	handleKind(b, "partyClaim", func(botclient.PartySmallWindowDeleteAll, time.Time) { c.PartyEnded() })
	b.ends = append(b.ends, func(time.Time) { c.Release() })
}

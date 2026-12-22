package brain

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
)

// The spots feature's entry (docs/new-brain.md section 1): the fit and value
// half, which builds the value the other half and the features above read
// (peek[*spots.Spots](b, "spots")): what fits, what a kill and a spot are
// worth, the farming spot's type. The claim, the walk to a spot, the rule
// "spot", its stop and the spot weight handler are the other half's
// (hunter-spots-b) and are supplied here when it lands.
func init() {
	// The tag of the interim: the specs that carry "spots" play through the
	// rule "spot" of the other half, so none is registered for this half
	// (docs, the PR).
	register(featureEntry{place: "spots", feature: botclient.FeatureSpots, tags: []string{"spotsfit"}, wire: wireSpots})
}

// wireSpots builds the spots' value. The hooks the value reads from features
// above it, and the walker it finds a spot's point with, are set by the
// features that own them, in their own wire calls; a nil one is that feature
// off (spots.Hooks), and the walker the kernel builds with combat's entry is
// the other half's to hand it.
func wireSpots(b *Brain) {
	valueOf(b, "spots", func() *spots.Spots {
		return spots.New(spots.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			Build: func() facts.Build { return b.built },
		})
	})
}

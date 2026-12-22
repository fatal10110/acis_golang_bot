package brain

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/death"
	"github.com/fatal10110/acis_golang_bot/internal/brain/farming"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/servitor"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
)

// The farming feature's entry (docs/new-brain.md section 1 and section 5): the
// row "farm" in the play table, and the three hooks it sets on spots, whose
// facts it owns: FarmTarget (farmTarget), and Left and Arrived, which end its
// idle stretch (idleSince and idleSeen are farming's). Left and Arrived are
// single functions of spots: the party sets its own after this entry and calls
// the value it finds, so each feature's end of the signal runs. The hook it
// takes from the party, Hooks.Gathering, is set by the party's entry. With
// spots off no hook is set and the row never matches; with combat off the row
// never matches.

func init() {
	register(featureEntry{place: "farming", feature: botclient.FeatureFarming, tags: []string{"farming"}, wire: wireFarming})
}

func wireFarming(b *Brain) {
	f := valueOf(b, "farming", func() *farming.Farming {
		return farming.New(farming.Deps{
			World: b.world, Persona: &b.cfg.Persona, Place: peek[*spots.Spots](b, "spots"), Stand: b.sitStand(),
			Combat: peek[*combat.Combat](b, "combat"), Servitor: peek[*servitor.Servitor](b, "servitor"),
			Pvp: peek[*pvp.Pvp](b, "pvp"), Death: peek[*death.Death](b, "death"),
		})
	})
	if h := peek[*spots.Spots](b, "spots").Hooks(); h != nil {
		hookSpots(h, f)
	}
	b.supplyRule(botclient.FeatureFarming, "farm", rule{run: f.Rule})
}

// hookSpots sets farming's hooks on spots'. Left and Arrived are single
// functions, so each chains what an entry wired before it, which the party's
// own, wired after, chains in turn.
func hookSpots(h *spots.Hooks, f *farming.Farming) {
	h.FarmTarget = f.Target
	left, arrived := h.Left, h.Arrived
	h.Left = func() {
		f.Left()
		if left != nil {
			left()
		}
	}
	h.Arrived = func() {
		f.Arrived()
		if arrived != nil {
			arrived()
		}
	}
}

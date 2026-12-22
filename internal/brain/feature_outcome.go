package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/outcome"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
)

// outcome is one of the five packages every brain holds (docs/new-brain.md
// section 1): its entry has no feature, wire runs for every set, and it has no
// always part. Its calls are the brain's part of botclient's outcome.go and
// spotstay_table.go.
func init() {
	register(featureEntry{
		place: "outcome",
		tags:  []string{"outcome"},
		wire:  wireOutcome,
	})
}

// wireOutcome wires the spot stay record: the spots' StayArrive and StayEnd
// hooks it owns (the stay opens when the bot first arrives at its spot and
// ends when it gives the spot up), the template's "stay" handler that feeds the
// open stay once the world applied each event, the Die arm "stayDeath" that
// notes before the world applies it whether the bot's own death is a monster's,
// and the pause a teleport of the bot's own causes ("stayPause", on the derived
// OwnWarp, which nothing emits until walk's ownWarp lands). A brain whose set
// lacks spots has no hooks to set and so no stay: nothing opens one.
//
// The use meter's fighting minutes, the pvp's summon owners and the party's
// crew (spots.Hooks().Crew, which the party sets once for the spots and this)
// are the hooks and facts of the features above, set by them.
func wireOutcome(b *Brain) {
	sp := peek[*spots.Spots](b, "spots")
	o := valueOf(b, "outcome", func() *outcome.Outcome {
		return outcome.New(outcome.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Spots: sp,
			Build:      func() facts.Build { return b.built },
			EnteredDie: func() bool { return b.rec.EnteredDie },
		})
	})
	if h := sp.Hooks(); h != nil {
		h.StayArrive, h.StayEnd = o.Arrive, o.End
	}
	// Before the world applies the Die: it clears the attackers its killer is
	// read from.
	handleKind(b, "stayDeath", o.Dying)
	b.handleEvery("stay", o.Event)
	handleKind(b, "stayPause", func(_ facts.OwnWarp, now time.Time) { o.Pause(now) })
}

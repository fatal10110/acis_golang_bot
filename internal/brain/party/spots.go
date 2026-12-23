package party

import "time"

// The spot side of the party: what a leader's party tells the spots about the
// crew, the hunt and the die time of its members, and the line it logs when it
// carries a stranded member with no carry trip (party-spots, #1162). This file
// holds the shape the lead side fixes for it, so that party-spots works in files
// of its own: its dependencies, hooks and state, and the off answers of what
// spots reads. party-spots replaces the bodies below and adds its files; nothing
// else of the package is its to edit.

// SpotsDeps are the dependencies of the spot side (embedded in Deps).
type SpotsDeps struct{}

// SpotsHooks are what the spot side reads from features above (embedded in Hooks).
type SpotsHooks struct{}

// spotSide is the spot side's state, owned by the brain's goroutine.
type spotSide struct{}

// newSpotSide is the spot side of p.
func newSpotSide(*Party, SpotsDeps) spotSide { return spotSide{} }

// LogNoCarryTrip logs why a leader carrying a stranded member takes no carry trip
// (spots' Hooks.LogNoCarryTrip; the present logNoCarryTrip, with its reason and
// the time of its last INFO line in this side's state). Off: nothing, as it is
// until party-spots lands.
func (p *Party) LogNoCarryTrip(time.Time) {}

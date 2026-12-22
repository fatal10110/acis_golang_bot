package botclient

import "github.com/fatal10110/acis_golang_bot/internal/charmodel"

// What the new brain's combat package takes from kept code that stays
// unexported here (docs/new-brain.md section 6): wrappers over the present
// functions, no logic of their own.

// ToggleCovered reports whether the regeneration of class at level covers the
// drain of combat toggle skill (toggleCovered, toggle_cover.go).
func ToggleCovered(class, skill, level int32) bool { return toggleCovered(class, skill, level) }

// Reported is the bot's profile as its last UserInfo reports it, with the
// stats UserInfo does not carry modeled from its travel map (Brain.reported).
// The zero value has modeled nothing yet; the owner keeps one per bot, on its
// goroutine, so the modeled rates are cut again only when their sources
// change.
type Reported struct{ rates rateCache }

// Of returns the profile of the bot in world w, with travel map m (nil for
// none).
func (r *Reported) Of(w *World, m *TravelMap) charmodel.Profile {
	b := Brain{world: w, rates: r.rates}
	b.cfg.Travel = m
	p := b.reported()
	r.rates = b.rates
	return p
}

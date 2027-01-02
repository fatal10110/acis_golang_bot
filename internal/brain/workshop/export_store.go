package workshop

import "time"

// What the store's sessions read of the workshop (docs/new-brain/storesessions.md): the recipes of
// a scroll and the end of the town spell, nil-safe like the rest of the exports.

// Scroll gives the recipes recipe scroll t teaches, and whether t is a recipe scroll of the travel
// map (the present recipeScroll and workshopScrolls): the sell store lists a scroll the workshop
// cannot register. Off: none, false.
func (w *Workshop) Scroll(t int32) ([]int32, bool) {
	if !w.workshops() || w.d.Cfg.Travel.Recipes() == nil {
		return nil, false
	}
	recipes, ok := w.scrollsOf()[t]
	return recipes, ok
}

// TownDeadline is a workshop session's deadline d, at the latest the end of the town spell it
// opens in: the hunting spell starts then (the present workshopDeadline). Off: d.
func (w *Workshop) TownDeadline(d time.Time) time.Time {
	if w == nil {
		return d
	}
	if w.town && !w.until.IsZero() && (d.IsZero() || w.until.Before(d)) {
		return w.until
	}
	return d
}

// ShotBound is how many of shot template t the workshop keeps to hunt with (shotBound, #1725),
// the units its sell store of products never lists (#1777); false for a template it does not
// bound. Off: false.
func (w *Workshop) ShotBound(t int32) (int32, bool) {
	if !w.workshops() {
		return 0, false
	}
	return w.shotBound(t)
}

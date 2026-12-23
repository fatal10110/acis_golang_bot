package needs

import "slices"

// Tier is the budget tier a want is spent in, in budget order: the earlier a
// tier, the sooner its wants are bought and the higher it ranks in the list.
type Tier uint8

// The tiers, in the order budget.go spends them.
const (
	// TierSupplies is what the bot cannot hunt without.
	TierSupplies Tier = iota
	// TierWorkshop is a workshop's ore and scrolls.
	TierWorkshop
	// TierProject is what a project lacks.
	TierProject
	// TierGear is gear, exchanges and dyes.
	TierGear
	// TierChain is what a chain of trades lacks.
	TierChain
	// TierComfort tops the supplies up, above the reserve floor. A reader
	// that saves for a goal skips it.
	TierComfort
)

// Row is an item and how many of it.
type Row struct {
	Item  int32
	Count int32
}

// Want is one thing the bot wants and the feature that asked.
type Want struct {
	Row
	Tier Tier
	// Whole marks a row bought in full or not at all (a symbol's dyes).
	Whole bool
	// Keep is the adena the purchase leaves on top of the tier's floor (the
	// Symbol Maker's fees).
	Keep int64
	// Most, when over 0, is the most one unit is paid in place of the tier's
	// cap (a workshop recipe scroll's capped value).
	Most int64
	// Ingredient marks gear bought as an ingredient (an exchange, a
	// crystallize): it fills no slot of its own.
	Ingredient bool
	// Rider marks a want that makes no visit due on its own: it is bought
	// only in a visit another want makes due.
	Rider bool
	// Feature is the feature that asked, set by the list from the provider's
	// registration; what a provider puts there is replaced.
	Feature string
}

// Provider is what a feature registers: what it wants and what it keeps. A
// nil function answers nothing.
type Provider struct {
	// Feature is the feature's name (its place in the layer order).
	Feature string
	// Layer is the feature's index in the layer order: the second key of the
	// list's order, after the tier.
	Layer int
	// Wants answers the feature's wants now.
	Wants func() []Want
	// Keeps answers whether the feature keeps the item, so that no one sells
	// or drops it.
	Keeps func(item int32) bool
}

// List is the providers of one brain, in the order they registered.
type List struct {
	providers []Provider
}

// Add registers a provider. It is called on wiring, not while deciding. A
// provider with neither function is not kept.
func (l *List) Add(p Provider) {
	if l == nil || (p.Wants == nil && p.Keeps == nil) {
		return
	}
	l.providers = append(l.providers, p)
}

// Wants is every provider's wants now, each marked with the feature that
// asked, ordered by tier, then by the provider's layer; a provider's rows
// keep their order, and providers on one layer keep their registration order.
// The result is the caller's: a provider's own slice is never written. A list
// with no provider, or none that wants anything, answers nil.
func (l *List) Wants() []Want {
	if l == nil {
		return nil
	}
	type ranked struct {
		layer int
		w     Want
	}
	var all []ranked
	for _, p := range l.providers {
		if p.Wants == nil {
			continue
		}
		for _, w := range p.Wants() {
			w.Feature = p.Feature
			all = append(all, ranked{p.Layer, w})
		}
	}
	slices.SortStableFunc(all, func(a, b ranked) int {
		if a.w.Tier != b.w.Tier {
			return int(a.w.Tier) - int(b.w.Tier)
		}
		return a.layer - b.layer
	})
	var out []Want
	for _, r := range all {
		out = append(out, r.w)
	}
	return out
}

// Keeps reports whether any provider keeps the item.
func (l *List) Keeps(item int32) bool {
	if l == nil {
		return false
	}
	for _, p := range l.providers {
		if p.Keeps != nil && p.Keeps(item) {
			return true
		}
	}
	return false
}

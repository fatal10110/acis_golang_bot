// Package needs holds NB7's list of what a bot wants, as far as the shop
// reads it (docs/new-brain.md section 1; #1166 step 1, #1160): one list the
// features add to when they are wired and the readers read when they decide.
// It is layer 0 of the feature tree and imports nothing.
//
// A feature that wants something (supplies, a recipe's ingredients, gear, the
// dyes of a symbol) registers a Provider: its name, its layer in the feature
// order, the function that answers its wants now, and the function that
// answers whether it keeps an item. The list asks each provider when a reader
// reads, never before, so a provider answers from its own state at that
// moment. A provider that is off registers nothing; the list with no provider
// is empty.
//
// The present brain gathers wants by hand in four places with different
// members (F9): shopWants (budget.go) reads the tiers supplies to chain, and
// comfort only in the rows it buys; marketWants (market.go), sourcePieces
// (ledger_sources.go) and prepShort (townprep.go) each read their own. This
// package is the one list they will read; each reader names the tiers and the
// flags it takes. No reader is ported here, and no frame changes.
//
// The order is the budget order: by tier, then by the provider's layer, and a
// provider's rows keep the order it gave them (the tiers are budget.go's).
// Providers on one layer keep the order they registered in. This is not
// today's order inside a tier (deathpenalty before shots before usemeter in
// supplies; exchange before gear before dyes in gear), which the present
// brain's wants fixes by hand: the reader lanes that port a provider choose
// its layer to hold the frames.
//
// Nothing here starts a goroutine or sends. A List is owned by one brain's
// goroutine, which registers on wiring and reads on deciding. Every exported
// method is safe on a nil receiver and answers as a list with no provider.
package needs

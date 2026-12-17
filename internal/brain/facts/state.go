package facts

import "github.com/fatal10110/acis_golang_bot/internal/botclient"

// Decision is the rule that holds at a decision: the rule's name and whether
// it is one a buffer staying with its bot party skips.
type Decision struct {
	Rule  string
	Stays bool
}

// Logout is the kernel's logout, which inspect reads.
type Logout struct {
	// Requested is set once the session or a GM command asked to log out,
	// Commanded once a GM command did.
	Requested, Commanded bool
	// Pending is set while a Logout waits for its answer.
	Pending bool
}

// Errand is what an errand under way blocks (docs/new-brain.md section 3):
// the errand interface writes it for every errand.
type Errand struct {
	// Name is the errand under way, "" for none.
	Name string
	// Active is whether an errand is under way.
	Active bool
	// Town is whether it is a town errand.
	Town bool
	// Visits are the ids of the NPCs it holds a visit with.
	Visits []int32
}

// Duel is the exclusive state of a duel, written by pvp.
type Duel struct {
	// Active is whether the bot is in a duel, from the countdown to its end.
	Active bool
	// Foe is the duel opponent's object id, 0 for none.
	Foe int32
}

// Store is the exclusive state of a private store, written by store.
type Store struct {
	// Active is whether a store opens or is open.
	Active bool
}

// BotParty is the exclusive state of the bot's own party, written by party:
// the party its lead slot leads, or the named leader's under a join.
type BotParty struct {
	In bool
}

// ServitorStop is the servitor's stop order: it changes nothing until the
// kernel sends it.
type ServitorStop struct {
	// Wanted is whether the order is due.
	Wanted bool
	// Target is the target the servitor is recalled from, 0 for whatever it
	// holds.
	Target int32
}

// KarmaLine is pvp's karma margin: whether the straight line between two
// points enters it. The zero KarmaLine, a bot with no karma ground, enters
// none.
type KarmaLine func(from, to botclient.Point) bool

// Enters reports whether the line from from to to enters the margin.
func (k KarmaLine) Enters(from, to botclient.Point) bool { return k != nil && k(from, to) }

package errand

import "github.com/fatal10110/acis_golang_bot/internal/brain/facts"

// Errand is what every errand implements (docs/new-brain.md section 3, NB6):
// its feature's own state machine behind one small interface. It is not a D71
// use: every errand implements it, and the kernel holds the list.
type Errand interface {
	// Name is the errand's name as the status shows it ("shop", "dyes").
	Name() string
	// Active reports whether the errand is under way.
	Active() bool
	// Town reports whether it is a town errand: one that holds a member of a
	// player's party in its leader's town.
	Town() bool
	// Visits are the NPC visits the errand holds, as the values it steps; an
	// errand under way with none holds the empty list.
	Visits() []*Visit
	// Drop ends the errand: its visits, its state. It sends nothing.
	Drop()
}

// Fact is the errands under way as the one fact every reader takes (the
// party, the trade, the status): Name is the first errand of errands that is
// under way, Active whether any is, Town whether any under way is a town
// errand, and Visits the NPC ids of the visits those hold. The errands
// the old hand-kept lists missed (the shadow rental, the exchange, the Symbol
// Maker) count when the kernel lists them. A nil errand is skipped; the zero
// fact is no errand.
func Fact(errands []Errand) facts.Errand {
	var f facts.Errand
	for _, e := range errands {
		if e == nil || !e.Active() {
			continue
		}
		if !f.Active {
			f.Name = e.Name()
		}
		f.Active = true
		f.Town = f.Town || e.Town()
		for _, v := range e.Visits() {
			if v.Active() {
				f.Visits = append(f.Visits, v.NPCID())
			}
		}
	}
	return f
}

// Below is what a town errand whose rule runs below the party's rule "follow"
// implements besides Errand (the Newbie Guide and Seven Signs visits, #1519):
// Party.Follow holds the member of a player's party in its leader's town for it
// without holding the turn, which would freeze the member (the visit's rule never
// runs), and the party ends it when it cannot hold the member (endOwnVisits).
type Below interface {
	Errand
	// BelowFollow is true for such an errand.
	BelowFollow() bool
}

// RunsBelow reports whether e is an errand whose rule runs below "follow".
func RunsBelow(e Errand) bool {
	b, ok := e.(Below)
	return ok && b.BelowFollow()
}

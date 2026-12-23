package party

// The follow side of the party: the member that follows its leader, the trip it
// makes after it, the strand and the raise (party-follow, #1162). This file holds
// the shape the lead side fixes for it, so that party-follow works in files of its
// own: its dependencies, hooks and state, and the off answer of what status reads.
// party-follow replaces the bodies below and adds its files; nothing else of the
// package is its to edit.

// FollowDeps are the dependencies of the follow side (embedded in Deps).
type FollowDeps struct{}

// FollowHooks are what the follow side reads from features above (embedded in
// Hooks).
type FollowHooks struct{}

// follow is the follow side's state, owned by the brain's goroutine.
type follow struct{}

// newFollow is the follow side of p.
func newFollow(*Party, FollowDeps) follow { return follow{} }

// Stranded reports a bot stranded where it stands (the present stranded; status'
// Hooks.Stranded, which publishes it for a bot in no party), Carried one carried
// by the party it joined stranded (the present partyStrand.carried; status'
// Hooks.Carried, published for a bot in a party). Off: false, as is the value
// until party-follow lands.
func (p *Party) Stranded() bool { return false }

// Carried is Stranded's other half: see there.
func (p *Party) Carried() bool { return false }

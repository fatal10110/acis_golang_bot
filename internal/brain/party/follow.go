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

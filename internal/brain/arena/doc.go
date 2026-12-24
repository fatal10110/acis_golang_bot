// Package arena is the arena trip on the new brain (docs/new-brain.md sections 1,
// 4 and 5; docs/new-brain/arena.md): every ArenaEvery or so a pvp bot walks (or
// takes a gatekeeper) to the nearest arena, fights the players of its tier inside
// while another is there, and leaves after it has been alone or has stayed long
// enough. Its rows are "arena" (the trip), "arena leave" (the leave once the stay
// is over, ahead of the attacked rule) and "arena fight".
//
// It is the port of the present brain's pvp_arena.go (docs/pvp/finding.md
// "Sources", docs/pvp/guards.md "Arena edge", D38, D39). The arena ground itself
// (which arena holds a point, the edge guard, the death window) is pvp's; the trip
// is the kernel's errand "arena" and pvp's ArenaActive, ArenaEnd and ArenaDied, and
// the party's ArenaTrip. The package starts no goroutine and reads no clock: the
// brain's goroutine owns it, and every time comes in as an argument.
//
// Pacing: every walk is the walker's, under the frame pacer; a gatekeeper trip is
// the travel errand's (its bypasses pass the bypass gate and the trip gap); the only
// frames of its own are the Esc of a cast in flight (one per cast, pvp's guard keeps
// it) and the leave's stop move, one per leave; the fight is combat's.
package arena

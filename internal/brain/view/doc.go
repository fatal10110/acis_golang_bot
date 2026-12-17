// Package view holds the functions of the new brain that have no state of
// their own and read only the world model, the configuration, game data and
// facts (docs/new-brain.md sections 1 and 5, rule 2): the calls the section's
// estimate finds pure. Each is the body of a method of today's Brain, with
// the Brain's fields it read (world, cfg, persona) taken as inputs; where it
// read something the brain owns or a file of the kernel keeps (the random
// source, the potion use times, the nearest town, the build), that is an
// input too, as kit.BuffWeapon takes the worn weapon.
//
// It imports botclient and facts, and the leaf packages botclient itself is
// built on (datapack for game data, botwire for the packets of an action,
// craftplan for a planner's target), as kit does. Nothing here starts a
// goroutine, holds state or writes to what it reads: the brain's goroutine
// owns every value passed in.
//
// A function that was listed for view but is not pure, or that needs a name
// botclient does not export, stays with its feature or waits for the surface
// (the pull request that added this package lists each).
package view

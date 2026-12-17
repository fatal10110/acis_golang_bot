// Package kit holds what the features of the new brain take from today's
// kernel files (docs/new-brain.md section 5, "What features take from the
// kernel's files"): the holds and alarm types, the build of a bot, the
// sit/stand and skill toggles, and the step gates' state. They read the world
// model, the configuration and the facts, and no feature's state.
//
// It imports botclient and facts, and the leaf packages botclient itself is
// built on (datapack for a class's race, charmodel for an archetype, botwire
// for the sit/stand request). Nothing here starts a goroutine: the brain's
// goroutine owns every value.
package kit

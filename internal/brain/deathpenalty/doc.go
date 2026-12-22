// Package deathpenalty is the death penalty feature of the new brain
// (docs/new-brain.md sections 1, 4 and 5; #1157), the port of botclient's
// deathpenalty.go but the world's own bookkeeping of the level: rule
// "recover", which reads a Scroll: Recovery of the bot's level band while it
// has a death penalty level, and the three answers the shop and the supply
// trip take of it: Trip (penaltyTrip, whether the penalty sends the bot home),
// Wants (recoveryWants, the supplies tier's purchase) and Keeps
// (keepsRecovery, the keep set). It is layer 1 of the feature tree, after
// combat, and reads the penalty level the world keeps (World.Apply,
// applyDeathPenalty, which stays in botclient). The records of the penalty's
// change (penaltyLog and deathMark) are the death feature's.
//
// A Deathpenalty is owned by the brain's goroutine, like the world it reads. It
// starts no goroutine and sends nothing itself: the rule returns the one
// UseItem it asks for and the kernel's one send (the frame pacer and the
// writer) sends it, then combat records it (its sent hook "usedAtSent", read
// as Combat.UsedAt). What bounds the sender: one UseItem per recoveryReuse, the
// scroll's own reuse, and the frame bucket for the rest.
//
// What it needs from the shop it takes as Hooks.Floor, and the town a trip
// starts at from trip as Deps.TripStart (trip's TripStart, which answers nil
// while trip is off). Every exported method
// is safe on a nil receiver and answers as a feature that is off.
package deathpenalty

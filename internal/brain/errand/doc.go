// Package errand holds NB6's helpers of the new brain (docs/new-brain.md
// sections 1 and 3; #1155), the port of botclient's visit.go and giveup.go:
// the approach to an NPC that reports why it failed, the wait for an answer
// a visit holds, giveUp (ER1) and the errand interface. It is layer 0 of the
// feature tree, after walk: it imports botclient only through its exported
// surface (#1152), and facts, view and walk below it.
//
// An errand is its feature's own state machine; this package is no script.
// What every errand shares is:
//
//   - Visit, the NPC visit an errand holds, and Visitor, which picks an NPC
//     to visit (Pick) and takes the visit on to the NPC's page (Approach).
//   - Recorder, ER1's one log line and one counter for an errand that gave
//     up (GiveUp), by the ID, Step and Reason names the metrics registry is
//     given (GiveUpNames).
//   - Errand, the interface every errand implements, and Fact, which
//     publishes the errands under way as facts.Errand.
//
// Player is ER5, the approach to a player for a trade with its turn guard (Turn): the
// hand-over's customer, the fare's giver and the valuables round's invitation walk,
// request and wait through it.
//
// Nothing here starts a goroutine or sends: Approach returns the packet a
// decision asks for, and the kernel's one send (the frame pacer and the
// writer) sends it and tells the visit through Visit.Sent. Everything is
// owned by the brain's goroutine. Every exported method is safe on a nil
// receiver and answers as an errand that is off.
package errand

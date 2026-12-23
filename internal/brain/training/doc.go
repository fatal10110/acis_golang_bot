// Package training is the trainer errand of the new brain
// (docs/new-brain.md sections 1, 4 and 5; #1161; notes in
// docs/new-brain/training.md): the port of botclient's trainer.go and
// trainer_hop.go. It is rule "train" (an errand of the play table the karma filter
// skips): with a visit due, the bot walks to the nearest spawn of a trainer of its
// class until one is in sight, talks to it, opens its skill list and learns the
// wanted skills it can afford, one request at a time, each after the server's
// answer to the last. A visit is due once per level, again at the SP of the
// cheapest skill the last one could not afford, again when a class change
// (ClassChanged) or a spellbook bought for a skill the visit skipped
// (BooksBought) says so. The errand is bounded from its start at one level and
// gives up until the next level when it runs past that.
//
// A trainer the walker finds no route to (the Rune guild halls) is reached by a
// gatekeeper trip, one teleport (the hop, hop.go): the errand plans it through the
// trip's search, runs it through Trip.Rule, runs there, and takes the way back
// (a walk, else one more teleport) when it ends.
//
// What it reads of the features above it is Hooks: Held, the party's; nil is no
// party and the answer false. What it reads of the features below it it takes
// as Deps: the visitor (Pick's sibling WalkTo and Approach), the recorder, the
// walker, the trip and the spots (the hop), the shop (WantBook). Each of them
// off is its nil: the hop plans nothing without a trip, a book is wanted by no
// shop. Every exported method is safe on a nil receiver and answers as a feature
// that is off.
//
// Pacing: the rule returns one frame at a time, which the kernel's send paces:
// legs and clicks go through the frame pacer (a visit spends at most the
// errand's visit clicks), the skill list link through the bypass gate, and a
// skill request goes out only after the answer to the last one or errand.ReplyWait
// (5 s) without it. The hop's trip is the trip's own pacing. The brain's goroutine
// owns a Training; the package starts none.
package training

// Package loot is the loot feature of the new brain (docs/new-brain.md
// sections 1, 4 and 5; #1157), the port of botclient's loot.go, lootslots.go,
// overweight.go and ground_log.go and the rules "loot", "overweight" and
// "overweight hold": with no attacker left the bot picks up the drops of the
// creatures it fought and the ground items its policy takes, standing up
// first; from the immobile weight band it drops what it carries, one stack at
// a time, until it can move again; and a bot that sees a great pile on the
// ground says so once in a while. It is layer 1 of the feature tree, after
// walk, errand, combat, spots, usemeter, shots and pvp, and imports botclient
// only through its exported surface (#1152).
//
// A Loot is owned by the brain's goroutine, like the world it reads. It starts
// no goroutine and sends nothing itself: Rule and Overweight return the one
// frame a decision asks for, and the kernel's one send (the frame pacer and
// the writer) sends it. The pickup click is bound by the frame bucket and by
// lootRetry (3 s) between two clicks on one item; a drop by the drop gate (the
// server's DropItemDelay, which Overweight asks before it answers, and the
// kernel's pacer for Rule's junk drop) and dropRetry (30 s) between two drops of
// one stack. It adds no sender and no pacing gap.
//
// What it needs from features above it, it takes as Hooks: each is a fact of
// the feature that owns it, and a nil one is that feature off, which answers
// as the comment of the field says. What the features above read of it is
// Queued (combat's Hooks.LootQueued), StayLeavesMateDrops (orders' hook), Fits,
// Own and Requeue (the party's keeper).
//
// Every exported method is safe on a nil receiver and answers as a feature
// that is off.
package loot

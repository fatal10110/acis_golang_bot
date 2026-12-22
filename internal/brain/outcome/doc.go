// Package outcome is the spot stay record of the new brain (docs/new-brain.md
// sections 1, 4 and 5; #1157), the port of botclient's outcome.go (the stay
// half; the Outcome record and its queue stay there, D72) and of
// spotstay_table.go (the stay's feed to the spot table): what a bot farming a
// spot gained and lost there, from its first arrival until it gave the spot up,
// handed to the outcome queue (-outcome-log) and fed to the spot table
// (-spot-table). It is one of the five packages every brain holds: its entry
// has no feature and its wire runs for every set. It is layer 1 of the feature
// tree, after spots and servitor, and imports botclient only through its
// exported surface (#1152).
//
// An Outcome is owned by the brain's goroutine, like the world it reads. It
// starts no goroutine and sends no frame, so no pacing limit bounds it: the
// only thing it hands out is a record, which the queue drops and counts when
// full and never waits for.
//
// What it needs from features above it, it takes as Hooks: usemeter's fighting
// minutes (Fought) and the owner a player's summon is known by (SummonOwner,
// pvp's); a nil one is that feature off, and its comment gives the answer then.
// The party's crew is not a hook of its own: the stay's model reads it from
// spots.Hooks().Crew at call time, which the party sets once for both. What the
// features above read of it is Drank (usemeter's call, down) and nothing else:
// spots' SpotMargin reads the servitor model, so the record needs no export of
// the servitor.
//
// Every exported method is safe on a nil receiver and answers as a feature that
// is off.
package outcome

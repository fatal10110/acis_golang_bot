// Package status is the status feature of the new brain (docs/new-brain.md
// sections 1, 4 and 5; #1157), the port of the online half of botclient's
// status.go (publishStatus, sightedPlayers, buildStatus, nearestTown,
// noWayOut), of townStatus (townnames.go) and of spotWhy (spots_nospot.go): the
// snapshot of the bot the panel, the organizer and the registry read
// (botclient.Status), published on the brain's status board once a second
// while the bot decides and once at the session's start. It is one of the five
// packages every brain holds, so it has no feature and no always part, and
// sits at layer 1 of the feature tree after spots and orders (and before trip,
// which calls NearestTown). It imports botclient only through its exported
// surface (#1152).
//
// A Status is owned by the brain's goroutine, like the world it reads: the
// start and the after-decision call both run there, and the snapshot it stores
// is immutable once published (the board's atomic pointer is what any other
// goroutine reads; the offline half, Bot.publish, stays in botclient). It
// starts no goroutine.
//
// Pacing: status sends no frame and reads no packet of its own, so no server
// limit bounds it; its own limit is the board's, one snapshot a second
// (every), which keeps the copies the hooks of the features above make (a
// buffer's missing buffs, a workshop's hunt targets, the demand status) off
// the hot path.
//
// What the snapshot holds of features above it, it takes as Hooks: each is a
// fact of the feature that owns it, and a nil one is that feature off, which
// publishes the field's zero value. What the features above read of the status
// is NearestTown (the trip's and the spots' "town nearest to here").
//
// Every exported method is safe on a nil receiver and answers as a feature
// that is off.
package status

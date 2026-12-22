// Package partyclaim holds the party claims of the new brain (docs/new-brain.md
// sections 1 and 5; #1157), the port of the brain's part of botclient's
// partyclaim.go: how the bots of one process keep to one bot per party leader.
// The claim table (botclient.PartyClaims) is the process's own state and stays
// in botclient, kept code with exported methods; this package is what one
// bot's brain does with it:
//
//   - Tidy gives back a claim the server did not answer with a party window
//     within botclient.PartyInviteTimeout, so no claim outlives its
//     invitation.
//   - PartyEnded gives the claim back when the party's window is deleted (the
//     bot left, the party ended, or its leader changed), unless the claim is
//     pending the bot's own withdrawal, which keeps it.
//   - Release gives back the leader and the room join the bot holds, when the
//     brain stops.
//
// It is one of the five packages every brain holds: its effects are outside
// the bot, so no persona turns it off. It sends nothing and decodes nothing,
// so no frame limit bounds it. Everything is owned by the brain's goroutine;
// the table's own mutex guards what the bots of the process share. It imports
// botclient's exported surface and facts, nothing else. Every exported method
// is safe on a nil receiver and does what a brain with no claim table does:
// nothing.
package partyclaim

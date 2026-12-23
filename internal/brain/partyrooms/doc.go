// Package partyrooms is the party-matching rooms feature of the new brain
// (docs/new-brain.md sections 1, 4 and 5; docs/new-brain/partyrooms.md; #1162),
// the port of botclient's partymatch.go. A partyless support bot (or a stranded
// one, #946) lists the rooms players open near it (Alt+L), asks to enter one a
// player or a known GM leads and waits there for the leader's party invitation;
// it answers a room invitation by the same rules (docs/parties/rooms.md).
//
// What bounds each sender. Every frame leaves through the kernel's one send, so
// the frame pacer and the reuse gates bound it, and the server gates none of the
// room requests beyond the frame flood limits (network/client_dispatch.go):
// one RequestListPartyWaiting per RoomPolicy.ListEvery (at least 30 s) per bot
// and per 500 ms per process (PartyClaims.ListTurn); one RequestJoinPartyRoom
// per list, and per leader per RoomPolicy.Retry (at least 2 minutes); one exit
// per list or refusal, one withdrawal per room, and at most one list and one
// answer per invitation. The floors are botclient's (RoomPolicy.WithDefaults).
//
// A Rooms is owned by the brain's goroutine, like the world it reads. It starts
// no goroutine and sends nothing itself: a rule returns the one frame it asks
// for and the kernel's send sends it. It reads no clock: the time is the now of
// each call.
package partyrooms

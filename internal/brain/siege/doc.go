// Package siege is the siege on the new brain (docs/new-brain.md sections 1, 4 and
// 5; docs/new-brain/siege.md): the memory of the battlefields the bot saw run, the
// rows that play a siege ("siege leave", "siege" and "siege fight") and the
// answers the fight rule, the walker and the spots read of it.
//
// It is the port of the present brain's pvp_siege.go (docs/pvp/siege.md, D41).
// Every bot walks out of a running battlefield it does not fight in ("siege leave"
// is the one row of the feature that runs whatever the persona names); a bot of a
// registered clan with Siege mode on finds its castle from the siege lists, walks
// in and fights the other side. The bot never registers: it sends no
// RequestJoinSiege (0xa4) or RequestConfirmSiegeWaitingList (0xa5). The package
// starts no goroutine and reads no clock: the brain's goroutine owns it, and every
// time comes in as an argument.
//
// Pacing: the list requests are bypass-gated frames (one per bypass gap, at most
// siegeCastles per siege state change); every walk is the walker's, under the
// frame pacer; the fight is combat's.
package siege

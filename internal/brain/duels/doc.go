// Package duels is the duel feature of the new brain (docs/new-brain.md sections
// 1, 4 and 5; docs/new-brain/duels.md; #1164), the port of botclient's
// pvp_party_duel.go and of the duel parts of pvp_world.go (ruleDuel,
// declineDuel, takesDuels). The row "duel" is the one row of the play table the
// persona's feature set does not gate (always on): it declines the challenge a
// persona that takes no duels is asked, answers the one it takes through the
// answerer the player hunting sets (Hooks.Answer), fights the opponent of a duel
// that is on, from the countdown to its end, and holds the bot there. The state
// of the duel, the challenge and the fight rule's rule 1 are pvp's.
//
// What bounds each sender. The decline and the answer are one
// RequestDuelAnswerStart per challenge: the server takes the first, pvp's sent
// hook "duelAnswerSent" closes the challenge when one goes out, and the frame
// pacer and the reuse gates bound it (network/floodprotector.go). The fight is
// combat's Fight, which the frame pacer bounds; the sit toggle is the kernel's
// one, whose settle window bounds it. The package sends no other frame.
//
// A Duels is owned by the brain's goroutine, like the world it reads. It starts
// no goroutine and reads no clock: the time is the now of each call.
package duels

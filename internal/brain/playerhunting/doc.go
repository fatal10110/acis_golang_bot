// Package playerhunting is the player hunting and the duel finding of the new
// brain (docs/new-brain.md sections 1, 4 and 5; docs/new-brain/playerhunting.md;
// #1164), the port of botclient's pvp_finding.go and of PK mode's hunt
// (pvp_karma.go pkHunt). Two rows of the play table:
//
//   - "hunt" (PvPPolicy.Hunt, ForceAttack): out of combat with no attacker, no
//     duel, no karma and its HP and MP at its stand levels, off peace, town and
//     Derby ground, the bot attacks the nearest flagged or karma player of its
//     tier, or mutual-war enemy, that the fight rule lets it fight and the engage
//     estimate passes; else, in PK mode, its PK victim.
//   - "challenge" (PvPPolicy.Duels): the bot's RequestDuelStart, first a whispered
//     duel at its PvP reaction, then its own challenge of the nearest non-bot
//     player of its tier that may duel, at its spot or on the road to it.
//
// It also answers the challenge the duels' row hands it (AnswerDuel, D71
// interface "answerDuel"), keeps the finding's memory (what pvp's decline and
// refusal of a challenge, an unexplained 1940 and the bot's own attack tell it)
// and tells the party the player it hunts.
//
// What bounds each sender. The hunt's attack is combat's Fight, which the frame
// pacer bounds, and PK mode's own limits (pkEvery, pkCap) bound the PKs. The
// answer is one RequestDuelAnswerStart per challenge (pvp's sent hook closes the
// challenge, the server takes the first answer). The challenge, which the server
// gates by nothing (network/duel.go requestDuelStart), is bounded by
// ChallengeEvery per bot (own and whispered), ChallengeSameEvery per player,
// DeclineHold after a decline or refusal, and the process-wide ChallengeHolds the
// bots of one process share (which holds its own lock).
//
// A PlayerHunting is owned by the brain's goroutine, like the world it reads. It
// starts no goroutine and reads no clock: the time is the now of each call.
package playerhunting

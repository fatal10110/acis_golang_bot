package botclient

// What the new brain's playerhunting package takes from kept code that stays
// unexported here (docs/new-brain/playerhunting.md): the persona defaults that
// bound the bot's duel finding, and the spot margin the engage estimate takes
// for a row with none. Names, no logic of their own.

// The finding fights' limits (pvp_finding.go): ChallengeEvery bounds the bot's
// RequestDuelStart, own and whispered, ChallengeSameEvery the challenges of one
// player, DeclineHold the own challenges of a player that declined or refused
// one; an unexplained 1940 holds the bot's answers and own challenges
// DuelBlockHold or until it moved DuelBlockMove away; DuelRange is the server's
// challenge range (3D); a whispered duel its challenge rule reaches
// WhisperLapse past its reaction is dropped.
const (
	ChallengeEvery     = challengeEvery
	ChallengeSameEvery = challengeSameEvery
	DeclineHold        = declineHold
	DuelBlockHold      = duelBlockHold
	DuelBlockMove      = duelBlockMove
	DuelRange          = duelRange
	WhisperLapse       = whisperLapse
)

// MarginNormal is the spot margin of a row that sets none.
const MarginNormal = marginNormal

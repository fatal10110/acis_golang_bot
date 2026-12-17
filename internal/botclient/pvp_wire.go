package botclient

// SystemMessage ids the PvP rules read, named as the server names them
// (serverpackets/systemmessage.go, systemmessage_duel.go,
// olympiad_match.go). 139 is msgResisted (spoil.go). S1 and S2 are
// character names unless noted.
const (
	MsgYouDidS1Dmg           = 35  // S1 a number
	msgS1GaveYouS2Dmg        = 36  // S2 a number
	msgCantAtkPeacezone      = 84  // the bot stands in a peace zone
	msgTargetInPeacezone     = 85  // its target does
	MsgS1IsBusyTryLater      = 153 // the challenged player is busy
	MsgEnteredCombatZone     = 283 // an arena or a running siege
	MsgLeftCombatZone        = 284
	MsgOtherPartyIsFrozen    = 692 // the duel opponent is frozen
	MsgNoOpponentForDuel     = 1926
	msgS1ChallengedToDuel    = 1927
	MsgS1AcceptedYourDuel    = 1929
	MsgYouAcceptedS1Duel     = 1930
	MsgS1DeclinedYourDuel    = 1931
	msgS1ChallengedYouToDuel = 1938
	MsgUnableToRequestDuel   = 1940
	msgDuelBeginsInS1Seconds = 1945 // S1 a number
	msgLetTheDuelBegin       = 1949
	MsgS1WonTheDuel          = 1950
	MsgDuelEndedInTie        = 1952
	MsgS1WithdrewS2Won       = 1955

	// A clan war's end, to every online member of both clans
	// (network/clan_war.go broadcastWarEnded,
	// serverpackets/systemmessage_clan_subunit_war.go): S1 the other clan.
	MsgClanS1DecidedToStopWar = 1566
	MsgWarAgainstS1Stopped    = 1567

	// The party duel's (network/duel.go requestDuelStart, answerDuel,
	// beginDuel, duelEndMessages): the acceptances name the other side's
	// leader, the results a side by its leader's name; 1944 goes to every
	// member of both sides as the duel begins, and only a leader ever sees
	// the challenge.
	MsgYouAcceptedS1PartyDuel    = 1933
	MsgS1AcceptedYourPartyDuel   = 1934
	MsgOpposingPartyDeclined     = 1936
	MsgChallengedNotInParty      = 1937
	MsgOpposingPartyUnableToDuel = 1942
	MsgTransportedToDuelSite     = 1944
	MsgS1PartyWonTheDuel         = 1951
	MsgS1PartyWithdrewS2Won      = 1956

	// The refusals of a challenge, S1 the player who cannot duel. The
	// server has no 2025 or 2026.
	MsgS1CannotDuelPrivateStore    = 2017
	msgS1CannotDuelFishing         = 2018
	msgS1CannotDuelHPOrMPBelowHalf = 2019
	msgS1CannotDuelProhibitedArea  = 2020
	msgS1CannotDuelInBattle        = 2021
	msgS1CannotDuelAlreadyDuelling = 2022
	msgS1CannotDuelChaotic         = 2023
	msgS1CannotDuelOlympiad        = 2024
	msgS1CannotDuelRiding          = 2027
	MsgS1CannotReceiveDuelTooFar   = 2028
)

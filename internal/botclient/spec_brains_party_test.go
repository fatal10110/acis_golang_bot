package botclient_test

import "github.com/fatal10110/acis_golang_bot/internal/botclient"

// The specs of the party on the new brain (docs/new-brain.md section 2; the feature is
// internal/brain/feature_party.go, its notes docs/new-brain/party.md, "The entry"): the lead, the
// slot and the join, the member that follows, pulls, assists and raises, the spots'
// crew, gather and strand, the player's party in town, and the specs of other features
// whose bodies need the party (the rests of a member, the party's calls to the errands).
func init() {
	registerSpecs(
		TestSpecBuffPotionMember, TestSpecBufferHoldsAMemberPulls, TestSpecBufferKeepsItsErrandsForTown,
		TestSpecBufferRebuffsAMemberAfterItsDeath, TestSpecBufferRebuffsBetweenSwings,
		TestSpecBufferWalksToAMemberOutOfReach, TestSpecDeathRestartReason, TestSpecDeathRestartRetryLogsOnce,
		TestSpecDeclinesClaimedLeader, TestSpecErrandHoldEndsNewbie, TestSpecErrandHoldEndsSigns, TestSpecErrandHoldKeepsTheRowsBelow, TestSpecErrandHoldsInTown, TestSpecErrandHoldsInTownDyes, TestSpecErrandHoldsInTownEnchant, TestSpecErrandHoldsInTownExchange,
		TestSpecErrandHoldsInTownNewbie, TestSpecErrandHoldsInTownShadow, TestSpecErrandHoldsInTownSigns,
		TestSpecErrandHoldsInTownWarehouse, TestSpecErrandPartyCall, TestSpecErrandPartyInvitationDyes, TestSpecErrandPartyInvitationEnchant,
		TestSpecErrandPartyInvitationExchange, TestSpecErrandPartyInvitationNewbie, TestSpecErrandPartyInvitationShadow, TestSpecErrandPartyInvitationSigns, TestSpecErrandPartyInvitationWarehouse,
		TestSpecErrandPartyCallClassChange,
		TestSpecErrandPartyCallDyes, TestSpecErrandPartyCallExchange, TestSpecErrandPartyCallLanding,
		TestSpecErrandPartyCallShadow, TestSpecErrandPartyCallWarehouse, TestSpecFollowAssistsAndDefends, TestSpecFollowGoesToTheLastReport,
		TestSpecFollowLeavesAPartyItCannotFollow, TestSpecFollowMatchesTheLeadersPace,
		TestSpecFollowPullsNearItsLeader, TestSpecFollowRecallsAfterItsLeader,
		TestSpecFollowRecallsOnlyToItsOwnEscapeTown, TestSpecFollowRepathsPastTheRepathDistance,
		TestSpecFollowStandsUpFirst, TestSpecFollowTakesAGatekeeperToItsLeadersTown,
		TestSpecFollowTakesItsLeadersGatekeeperTrip, TestSpecFollowTakesItsSlotBehindTheLeader,
		TestSpecFollowTurnsForALeaderThatTeleported, TestSpecFollowWakesForTheRepath, TestSpecForeignBlockedCorrectionBeforeASegmentsAnswer,
		TestSpecLateAnswerOfAGivenUpSegment, TestSpecLateBlockedCorrectionOfAGivenUpSegment, TestSpecLootTwoBotsTakeDifferentItems, TestSpecMemberFollowsLeader,
		TestSpecOrderBufferStaysBeforeRules, TestSpecOrderJoinTripBeforeFollowTrip,
		TestSpecOrderLeaderWatchAfterApply, TestSpecOrderPartyEndAfterApply, TestSpecOrderPartyLeadBeforeApply,
		TestSpecOrderPartyTripBeforeApply, TestSpecOrderPlayerTownBeforeRules, TestSpecOrderSlotPartyAfterApply,
		TestSpecOrderSpotJoinAfterApply, TestSpecOrderSpotWeightAfterApply, TestSpecPartyCarriedEndsWithTheParty,
		TestSpecPartyCarriedJoinsStranded, TestSpecPartyCarriedTrip, TestSpecPartyCarryNoTripSaysWhy,
		TestSpecPartyChannelAsksForTheOverviewAndLists, TestSpecPartyChannelFollowsItsNews,
		TestSpecPartyChannelNewsOutsideAChannel, TestSpecPartyChannelRetriesAnUnansweredList,
		TestSpecPartyClaimInviteMe, TestSpecPartyClaimInviteMeInvitation, TestSpecPartyClaimKeptInParty,
		TestSpecPartyClaimLeaderChange, TestSpecPartyClaimOneLeaderPerBot, TestSpecPartyClaimReleasedWhenPartyEnds,
		TestSpecPartyDropJunkIsNotTraded, TestSpecPartyDropLeftSaysWhy, TestSpecPartyDropOnlyTheDeliberateOne,
		TestSpecPartyDropOwnShedStaysDropped, TestSpecPartyDropQueuedThenStay,
		TestSpecPartyDropShedIsNotTradedBack, TestSpecPartyDropTakenWhateverPolicy,
		TestSpecPartyGMOrderClearsTheSlot, TestSpecPartyGatherGate, TestSpecPartyGatherWaitIsNoIdle,
		TestSpecPartyHandoverToAPlayer, TestSpecPartyHeadBackNotOnLeaderChange,
		TestSpecPartyHeadBackWaitsForTheBot, TestSpecPartyHeadBackWhenItEnds,
		TestSpecPartyInviteMeOnlyByASupportMember, TestSpecPartyJoinLeaderHandsOverToPlayers,
		TestSpecPartyJoinLeaderOfBotsWithdraws, TestSpecPartyJoinMemberAsksTheLeader,
		TestSpecPartyLeadDeclinedWaitsToBeAskedAgain, TestSpecPartyLeadIgnoresWhatIsNoAnswerToIt,
		TestSpecPartyLeadInviteLoot, TestSpecPartyLeadInviteRefusals, TestSpecPartyLeadInviteTimesOut,
		TestSpecPartyLeadInvitesAPlayerWhoWhispersJoin, TestSpecPartyLeadInvitesOneAtATime,
		TestSpecPartyLeadJoinFull, TestSpecPartyLeadLeaversWaitToBeAskedAgain,
		TestSpecPartyLeadOustsADroppedMember, TestSpecPartyLeadRefusedWaitsToBeAskedAgain,
		TestSpecPartyLeadSkipsItselfAndItsMembers, TestSpecPartyLeadStopsWhenFull,
		TestSpecPartyLeadWaitsOutItsOpenWindow, TestSpecPartyLeadWaitsOutItsOpenWindowForAPlayer, TestSpecPartyNoCarryTrip,
		TestSpecPartyLowerSpotKeptThenLeft, TestSpecPartyLowerSpotNoneForASoloBot, TestSpecPartyLowerSpotRefusedNear,
		TestSpecPartyLowerSpotTaken,
		TestSpecPartySlotAnswersInvitations, TestSpecPartySlotEndsInAPlayersParty, TestSpecPartySlotOrders,
		TestSpecPartySlotRefusedWhileWhispered, TestSpecPartySlotReplacesTheStandingOrder,
		TestSpecPartySpotFitsTheBand, TestSpecPartySpotMisfitMoves, TestSpecPartySpotOwnLevelFallback,
		TestSpecPartySpotRanksAWideBandByExp, TestSpecPartySpotWeighsItsWindow,
		TestSpecPartyStrandBotMemberClearsItsOrder, TestSpecPartyStrandHoldsTheLeader, TestSpecPartyStrandTown,
		TestSpecPartyStrandWithdraws, TestSpecPartyTripGathersAtTheGatekeeper,
		TestSpecPartyTripRegroupsAtTheLanding, TestSpecPartyUnparty, TestSpecPickOrderClaims,
		TestSpecRaiseAfterTheFightEnds, TestSpecRaiseBreaksOffAQuietFight, TestSpecRaiseCorpseTooFar,
		TestSpecRaiseDoesNotBreakOffInDanger, TestSpecRaiseDoesNotWalkUnderAttack,
		TestSpecRaiseLeavesACorpseItFoundNothingAt, TestSpecRaiseNoRouteToACorpse,
		TestSpecRaiseWalksBackFromAQuietFight, TestSpecRaiseWalksBackToACorpseOutOfSight,
		TestSpecRaiseWalksBackToAFarCorpse, TestSpecRestAndSupport, TestSpecRestCauses, TestSpecRestCommanderHit,
		TestSpecRestLeaderEngages, TestSpecRestLevelsMemberKeepsRow, TestSpecRestPartyGap,
		TestSpecRestPartyGapAssistsUncast, TestSpecRestPartyGapCastsNothing, TestSpecRestPartyGapPullsNothing,
		TestSpecRestPartyGapReachesNobody, TestSpecRestPartyGapSummonsNothing, TestSpecRestPartyLeader,
		TestSpecRestPartyLeaderHealerRunsDry, TestSpecRestPartyMember, TestSpecRestPartyPvP,
		TestSpecRestPartyToggles, TestSpecRestPlainHitMeleePolicy, TestSpecRestStaleEngage,
		TestSpecSessionDeathInPartyWaits, TestSpecShopWantsRaiseScrolls, TestSpecSoloHealerTrait,
		TestSpecSpotTablePartyStay, TestSpecStatus, TestSpecSwitchPartyOrders, TestSpecSwitchPartyWhisper,
	)
}

// specPlain is the builder of a spec that plays the brain it runs on as the suite makes it
// and sets an option of the Bot's configuration (a preset, a project): newSpec has none.
// It replaces newSpecOf(t, cfg, botclient.NewBrain, opts...), which builds the present brain
// whatever brain the spec runs on.
func specPlain(w *botclient.World, q *botclient.Events, out botclient.Sender, clock botclient.Clock, cfg botclient.BrainConfig, brain func(botclient.Sender) botclient.Stepped) botclient.Stepped {
	return brain(out)
}

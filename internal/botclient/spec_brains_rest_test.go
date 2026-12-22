package botclient_test

// The specs of the rest feature the new brain passes: those tagged rest alone
// or with the kernel, combat and nothing else.
//
// Not registered, by the tag the new brain lacks:
//   - status: TestSpecRuleAttribution reads the status's latest rule, which
//     the status feature publishes (retagged: kernel, rest, status).
//   - party: TestSpecRestCauses (its member waiting for its leader),
//     TestSpecRestPartyPvP, the rest_party, rest_levels and rest_plain_hit
//     specs and the TestSpecRest specs of a leader or member
//     (RestAndSupport, LeaderEngages, StaleEngage, CommanderHit).
//   - farming: TestSpecRestWaitsForTheFight and the rest levels and plain hit
//     specs, which hold a spot.
//   - crafting, loot, partybuffer, servitor: TestSpecRestCrafter,
//     TestSpecRestWaitsForTheStance and the rebuff specs.
//
// TestSpecRestHoldsAgainstIdle is tagged rest and idle: the idle feature landed
// first, so it registers here.
func init() {
	registerSpecs(
		TestSpecFirstDecision,
		TestSpecSeatedStandsUpRecovered,
		TestSpecHunterRestSits,
		TestSpecHunterRestStands,
		TestSpecHunterRestWaitsForTheFight,
		TestSpecHunterRestSitsAfterTheWalk,
		TestSpecRestPerResource,
		TestSpecRestUnderMPReserve,
		TestSpecRestClassLevels,
		TestSpecRestToggleWaitsForTheServer,
		TestSpecRestHitStands,
		TestSpecRestSitsAfterTheWalk,
		TestSpecRestRecoveredStanding,
		TestSpecRestRelax,
		TestSpecRestTogglesOffFirst,
		TestSpecRestCausesByPreset,
		TestSpecRestTownSpell,
		TestSpecRestHoldsAgainstIdle,
	)
}

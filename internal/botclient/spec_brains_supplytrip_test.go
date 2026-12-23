package botclient_test

// The specs of the supply trip and the town preparation the new brain passes: the ones
// whose "Features:" tags are all on it, played through the rows "escape" and "supply"
// with the hooks of the features not written yet off (a bot with no party, gear,
// market, town hops, workshop or warehouse behind it). The four supply specs that
// named the walker (tag walk) are retagged: the walker is the kernel's, not a feature
// (docs/new-brain.md section 2), and the tag held them back with no feature missing.
// The others register with the last feature they name.
func init() {
	registerSpecs(
		TestSpecErrandStatusSupply,
		TestSpecOrderGatekeeperFlagBeforeTripEnd,
		TestSpecShopDueLoad,
		TestSpecSupplyCause,
		TestSpecSupplyCauseReagents,
		TestSpecSupplyCauseShots,
		TestSpecSupplyGap,
		TestSpecSupplyGatekeeper,
		TestSpecSupplyInCombat,
		TestSpecSupplyNoTeleport,
		TestSpecSupplySafeWait,
		TestSpecSupplyScroll,
		TestSpecSupplyStandsUp,
		TestSpecSupplyTeleportWithNoTrip,
		TestSpecSupplyWalk,
		TestSpecTownPrepArrival,
		TestSpecTownPrepLogin,
		TestSpecTownPrepOrder,
		TestSpecTownPrepRespawn,
		TestSpecTownPrepStatus,
	)
}

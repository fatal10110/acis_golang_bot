package botclient_test

// The specs of the shadow weapon rental and the gear exchange the new brain passes: the
// ones whose "Features:" tags are all on it once the multisell entry lands (multisell,
// with gear, inspect and supplytrip below it), registered unchanged. The exchange specs
// carry their crystals or expect "crystals_unpriced" with none anywhere, so none needs
// the market's price: the market's hook stays off here. The four that read the bot's log
// (TestSpecExchangeBlocked, TestSpecExchangeBlockedResting, TestSpecExchangeLogsTrade,
// TestSpecShadowLogsRental) build through newSpecLogged, which on the new brain sets the
// configuration's logger as the present one's LoggingBrain does; their assertions are
// the ones they had. TestSpecCrafterCrystalCExchange (crafting, multisell, workshop) is not
// due: crafting and the workshop have no entry yet.
func init() {
	registerSpecs(
		TestSpecExchangeBlocked,
		TestSpecExchangeBlockedResting,
		TestSpecExchangeDual,
		TestSpecExchangeEnds,
		TestSpecExchangeLogsTrade,
		TestSpecExchangeLuxury,
		TestSpecExchangeLuxuryDearer,
		TestSpecExchangeSilentDrop,
		TestSpecExchangeTownTrip,
		TestSpecGearShadowKeep,
		TestSpecMultisellLinks,
		TestSpecMultisellTeleported,
		TestSpecShadowInspection,
		TestSpecShadowLogsRental,
		TestSpecShadowRental,
		TestSpecShadowRentalDue,
		TestSpecShadowRentalEnds,
		TestSpecShadowTownTrip,
		TestSpecShadowTownTripVisit,
	)
}

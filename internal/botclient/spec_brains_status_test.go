package botclient_test

// The specs of the status feature the new brain passes: those whose tags are
// all the new brain's, status alone or with the kernel, rest and prompts.
//
// Not registered, by the tag the new brain lacks:
//   - trade, market, workshop, crafting, valuables: TestSpecStatusLater (the
//     carry trip's fare hold, the earn hour, the workshop's fields, the
//     priest's sign-ups, the demand's fields, the crafter, the ledger).
//     TestSpecStatus, the rest of the rows (the party, stranded and carried
//     fields among them), registers with the party
//     (spec_brains_party_test.go).
//   - demand: TestSpecStatusOrders (the demand fields the market plans a
//     party by).
//   - training, shop, supplytrip, store: TestSpecErrandStatusTrainer, ...Shop,
//     ...Supply and ...Store, which read Status.Errand while their visits run
//     (the hunter's, TestSpecErrandStatusHunter, registers with the trip; the
//     trainer's with training, spec_brains_training_test.go).
func init() {
	registerSpecs(
		TestSpecErrandStatusDyes,
		TestSpecErrandStatusEnchant,
		TestSpecErrandStatusExchange,
		TestSpecErrandStatusNewbie,
		TestSpecErrandStatusShadow,
		TestSpecErrandStatusSigns,
		TestSpecErrandStatusWarehouse,
		TestSpecStatusFields,
		TestSpecStatusReaders,
		TestSpecRuleAttribution,
		TestSpecSessionEnter,
	)
}

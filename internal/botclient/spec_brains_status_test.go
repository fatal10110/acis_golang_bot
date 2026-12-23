package botclient_test

// The specs of the status feature the new brain passes: those whose tags are
// all the new brain's, status alone or with the kernel, rest and prompts.
//
// Not registered, by the tag the new brain lacks:
//   - party: TestSpecStatus (the party, stranded and carried fields, the
//     errand and the party call).
//   - demand: TestSpecStatusOrders (the demand fields the market plans a
//     party by).
//   - training, shop, supplytrip, store: TestSpecErrandStatusTrainer, ...Shop,
//     ...Supply and ...Store, which read Status.Errand while their visits run
//     (the hunter's, TestSpecErrandStatusHunter, registers with the trip; the
//     trainer's with training, spec_brains_training_test.go).
func init() {
	registerSpecs(
		TestSpecStatusFields,
		TestSpecStatusReaders,
		TestSpecRuleAttribution,
		TestSpecSessionEnter,
	)
}

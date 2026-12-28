package botclient_test

// The specs of a bot shut in by closed doors (spec_shut_in_test.go).
func init() {
	registerSpecs(
		TestSpecShutInByDoorsAsksUnstuck,
		TestSpecShutInDoorOpenWalks,
		TestSpecShutInAsksUnderTheBreaker,
		TestSpecShutInKeepsItsPlace,
		TestSpecShutInSiegeKeepsItsPlace,
	)
}

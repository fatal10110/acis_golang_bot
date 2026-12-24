package botclient_test

// The workshop's stores with the store switch off, registered for the new brain (#1531).

func init() {
	registerSpecs(
		TestSpecStoreOffBuys,
		TestSpecStoreOffManufactureOpens,
		TestSpecStoreOffNoLootStore,
		TestSpecStoreOffSellsProducts,
	)
}

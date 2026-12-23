package botclient_test

// The specs of the warehouse and the half-speed stash the new brain passes: the ones
// whose "Features:" tags are all on it, played through the row "warehouse" with the
// hooks of the features above it (gear, project, crafting, valuables) off.
// TestSpecSupplyCauseSpell is split in two: the town bot's farming spell
// (TestSpecSupplyCauseTownSpell, tags supplytrip, townhops, spots, which the town hops'
// FarmOver wire of this change makes the new brain's) and the workshop's hunting spell
// (TestSpecSupplyCauseSpell, tags supplytrip, workshop, spots, still unregistered).
// The split's town half registers here for that reason: the warehouse's entry and the
// wire are one change.
func init() {
	registerSpecs(
		TestSpecStashArrival,
		TestSpecStashDeposit,
		TestSpecStashHold,
		TestSpecStashRows,
		TestSpecSupplyCauseTownSpell,
		TestSpecWarehouseChatPage,
		TestSpecWarehouseDeposit,
		TestSpecWarehouseDepositChecks,
		TestSpecWarehouseEmpty,
		TestSpecWarehouseKeeperWithoutLink,
		TestSpecWarehouseNoClan,
		TestSpecWarehouseNoKeeper,
		TestSpecWarehouseNotInCombat,
		TestSpecWarehousePrivate,
		TestSpecWarehousePrivateWithoutLink,
		TestSpecWarehouseRefused,
		TestSpecWarehouseSlots,
		TestSpecWarehouseTimeoutBackoff,
		TestSpecWarehouseWithdrawThenDeposit,
	)
}

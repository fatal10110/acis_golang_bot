package botclient_test

import "maps"

// The workshop's specs on the new brain (docs/new-brain/workshop.md): the specs whose tags are
// all the brain's once the workshop is on it, registered for it. The specs of the store sessions
// (the buy, products and manufacture kinds) wait for store-sessions-port: see newBrainWaiting in
// spec_brains_test.go.

// The specs that open a store session of the workshop's kinds (the manufacture store a claim
// holds and registers for, the buy store, the products sell store) wait for the store's sessions:
// the store's Hooks.Start, Packets and the kind pick are store-sessions-port's, and until it
// lands nothing the workshop's selector picks opens (docs/new-brain/workshop.md, "For
// store-sessions-port"). The lane that lands second takes the entries off.
const waitsForSessions = "the store's buy, products and manufacture sessions are store-sessions-port's"

func init() {
	for _, name := range []string{
		"TestSpecHandoverClaimEndsTheStore", "TestSpecHandoverCrafterClaims", "TestSpecHandoverCrafterRegisters",
		"TestSpecHandoverCrafterWaits", "TestSpecPartyLootWorkshopClaimsCraftHandOver",
		"TestSpecStoreBoughtGear", "TestSpecStoreBuys", "TestSpecStoreBuysGear", "TestSpecStoreManufactureIdle",
		"TestSpecStoreManufactureOpens", "TestSpecStoreProductAge", "TestSpecStoreSellsCrystals",
		"TestSpecStoreSellsProducts", "TestSpecStoreSessionForcedOnce", "TestSpecStoreSessionOrder",
		"TestSpecStoreWorkshopRows", "TestSpecStoreWorkshopRowsHandover",
	} {
		maps.Copy(newBrainWaiting, map[string]string{name: waitsForSessions})
	}
	registerSpecs(
		TestSpecCrafterCrystalCBuysSwords,
		TestSpecCrafterCrystalCExchange,
		TestSpecCrafterCrystalCNone,
		TestSpecCrafterCrystalDBoots,
		TestSpecHandoverCrafterCancels,
		TestSpecHandoverCrafterClaimExpires,
		TestSpecHandoverCrafterRetried,
		TestSpecHandoverCrafterTrade,
		TestSpecMarketDemandWorkshopWants,
		TestSpecPartyLootWorkshopKeeps,
		TestSpecPartyLootWorkshopTakes,
		TestSpecPartyLootWorkshopTakesCraftHandOver,
		TestSpecStatusLater,
		TestSpecSupplyCauseSpell,
		TestSpecWorkshopBookNeverComes,
		TestSpecWorkshopBreaker,
		TestSpecWorkshopBreakerOutlivesSession,
		TestSpecWorkshopCrafts,
		TestSpecWorkshopCrystallizes,
		TestSpecWorkshopFarms,
		TestSpecWorkshopKeeper,
		TestSpecWorkshopLearns,
		TestSpecWorkshopMissingMaterial,
		TestSpecWorkshopOpensBook,
		TestSpecWorkshopRoster,
		TestSpecWorkshopRotates,
		TestSpecWorkshopSaleCalls,
		TestSpecWorkshopStock,
		TestSpecWorkshopStockGear,
	)
}

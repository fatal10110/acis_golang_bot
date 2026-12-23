package botclient_test

import (
	"log/slog"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// The specs of the gear errand the new brain passes: the ones whose "Features:" tags
// are all on it once the gear entry lands, played through the row "gear", the any-town
// trip's hooks (the supply trip's GearPaid, the trip's GearTown) and the warehouse's
// set fetch, with the hooks of the features above gear (the shadow rental, the exchange,
// the market's listings, the clan's hold) off. They are registered unchanged; the specs
// that name a feature the new brain lacks (demand, multisell, enchant) stay unregistered.
func init() {
	registerSpecs(
		TestSpecCastCoolHoldsTheBot,
		TestSpecEscapeTownGearTrip,
		TestSpecGearKeepsToTheGradeItKnows,
		TestSpecGearLeavesWhatIsBetter,
		TestSpecGearLoopRecorded,
		TestSpecGearModelWearsTheSetThatPaysAMystic,
		TestSpecGearOtherArmor,
		TestSpecGearRetriesOnceThenRefuses,
		TestSpecGearRetryIsAPerPieceBound,
		TestSpecGearSetPieces,
		TestSpecGearSetsBySpot,
		TestSpecGearSwapsAPairOfRings,
		TestSpecGearTakesOffForTheGradePenalty,
		TestSpecGearTownFare,
		TestSpecGearWaitsForTheArrows,
		TestSpecGearWaitsWhileBusy,
		TestSpecGearWearsAFullArmorOverThePieces,
		TestSpecGearWearsAShieldByClass,
		TestSpecGearWearsATwoHander,
		TestSpecGearWearsJewelryByPolicy,
		TestSpecGearWearsTheBestFirst,
		TestSpecGearWearsTheBetterPiece,
		TestSpecGearWearsTheLightPairItsBuildMayWear,
		TestSpecGearWearsTheWeaponBeforeTheArmor,
		TestSpecGearWearsWhatTheClassWields,
		TestSpecGroundLootTakesBetterGear,
		TestSpecShopBowArrowsFirst,
		TestSpecShopPicksTheMerchantOfTheFirstWants,
		TestSpecSupplyCauseOfFeature,
		TestSpecSwingLastsByHeldWeapon,
	)
}

// newSpecLogged is newSpec over a brain whose diagnostics go to log: the present brain
// through botclient.LoggingBrain, the new one through the configuration's logger, which
// the driver gives the builder (newLogged, the ground-pile specs). TestSpecGearLoopRecorded
// built the present brain with LoggingBrain; its builder is this and its assertions are
// the ones it had.
func newSpecLogged(t *testing.T, cfg botclient.BrainConfig, log *slog.Logger) *spec {
	t.Helper()
	if !onNewBrain(t) {
		return newSpecOf(t, cfg, botclient.LoggingBrain(log))
	}
	return newSpecBuilt(t, cfg, func(w *botclient.World, q *botclient.Events, out botclient.Sender, clock botclient.Clock, cfg botclient.BrainConfig, _ func(botclient.Sender) botclient.Stepped) botclient.Stepped {
		cfg.SetLog(log)
		return brain.NewPartial(w, q, out, clock, cfg)
	})
}

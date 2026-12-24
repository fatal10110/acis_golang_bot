package e2e

import (
	"sync"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// The arms of the workshop's, the recipe project's and the scroll sale's scenarios (#1163, #1164):
// the new brain playing the scenario's own persona, the same steps and assertions as the zero arm
// (armPresent, the scenario's own persona on the present brain, its test unchanged), so a
// difference between the two is the brain's. No persona and no preset of its own: the workshop
// persona (WorkshopPersona cut by workshopPersona) and the project farmers' (DefaultPersona's
// cut) name only features the new brain has an entry for (TestWorkshopArmPersonasAreSupported).
// A new-brain arm's account is the scenario's group beside the arm's suffix, and an account name
// is at most 14 characters (a suffix is one); the workshop's account is the group's, shared by
// the arms, which run one at a time (marketTI, newbieSpots, giranCrystal) and park it again.
//
// The workshop of TestLiveMarketWorkshop takes an arm of its own beside the customer's: the
// customer's arms (armMarketPresent, armMarketNewBrain) keep the present brain's workshop, so
// those tests stay as market-live left them.
var (
	// armWorkshopNewBrain is the new brain playing every bot of the scenario: the workshop, and the
	// farmer of the project and the sale.
	armWorkshopNewBrain = supplyArm{suffix: "n", session: brain.Session}
	// armWorkshopCustomerPresent is the customer of the market scenario on the present brain with
	// DefaultPersona (the zero arm's), an account of its own beside the zero arm's, to play the
	// workshop on the new brain against it.
	armWorkshopCustomerPresent = supplyArm{suffix: "w"}
	// armDemandNewBrain is the new brain playing the demand scenarios' healer or customer (the
	// hunter at the market, as armMarketNewBrain) and their Scavenger, the party's leader and the
	// scroll's seller: its scroll sale is the new brain's (internal/brain/project/sale.go). An
	// account suffix of its own: armMarketNewBrain's keeps the present Scavenger.
	armDemandNewBrain = supplyArm{suffix: "s", persona: botclient.HunterMarketPersona, session: brain.Session}
)

// giranCrystal keeps the arms of TestLiveWorkshopCrystalC apart: each is one Warsmith at Giran's
// blacksmith, and a second one there would take its swords' exchange and its crystals' market.
var giranCrystal sync.Mutex

// TestWorkshopArmPersonasAreSupported checks the new brain accepts the personas the arms play, so
// a live run is not refused after its login (botclient.ErrBrainRefused).
func TestWorkshopArmPersonasAreSupported(t *testing.T) {
	for name, persona := range map[string]func() error{
		"workshop":       func() error { return brain.Supports(workshopPersona(marketSession)) },
		"projectFarm":    func() error { return brain.Supports(projectFarmerPersona()) },
		"saleFarm":       func() error { return brain.Supports(saleFarmerPersona()) },
		"marketClient":   func() error { return brain.Supports(armMarketNewBrain.customer()()) },
		"demandClient":   func() error { return brain.Supports(armDemandNewBrain.demandCustomer()()) },
		"demandHealer":   func() error { return brain.Supports(armDemandNewBrain.demandHealer()()) },
		"scavenger":      func() error { return brain.Supports(scavengerPersona()) },
		"partyScavenger": func() error { return brain.Supports(partyScavengerPersona()) },
	} {
		if err := persona(); err != nil {
			t.Errorf("%s persona: %v", name, err)
		}
	}
}

// TestLiveMarketWorkshopWorkshopNewBrain is TestLiveMarketWorkshop with the workshop on the new
// brain and the customer the zero arm's, on the present brain (#1164).
func TestLiveMarketWorkshopWorkshopNewBrain(t *testing.T) {
	t.Parallel()
	liveMarketWorkshopOn(t, "mkw", armWorkshopCustomerPresent, brain.Session)
}

// TestLiveMarketWorkshopAllNewBrain is TestLiveMarketWorkshop with the workshop and the customer,
// the hunter at the market, on the new brain (#1163, #1164).
func TestLiveMarketWorkshopAllNewBrain(t *testing.T) {
	t.Parallel()
	liveMarketWorkshopOn(t, "mkw", armMarketNewBrain, brain.Session)
}

// TestLiveMarketProjectNewBrain is TestLiveMarketProject with the workshop and the farmer on the
// new brain (#1163, #1164): the recipe project from scroll to product.
func TestLiveMarketProjectNewBrain(t *testing.T) {
	t.Parallel()
	liveMarketProject(t, armWorkshopNewBrain)
}

// TestLiveMarketScrollSaleNewBrain is TestLiveMarketScrollSale with the workshop and the farmer on
// the new brain (#1163, #1164): the Tower Shield scroll sold for adena.
func TestLiveMarketScrollSaleNewBrain(t *testing.T) {
	t.Parallel()
	liveMarketScrollSale(t, armWorkshopNewBrain)
}

// TestLiveWorkshopCrystalCNewBrain is TestLiveWorkshopCrystalC with the workshop on the new
// brain (#1164): the crystal supply C its crafting asks of the workshop's hook.
func TestLiveWorkshopCrystalCNewBrain(t *testing.T) {
	t.Parallel()
	liveWorkshopCrystalC(t, armWorkshopNewBrain)
}

// TestLiveDemandPartyScavengerNewBrain is TestLiveDemandParty with the Scavenger, the party's
// leader and the scroll's seller, and the healer on the new brain (#1163, #1164): the scroll sale
// that seats the Scavenger as the organizer's receiver (Status.Sells) and hands the scroll to the
// workshop. The workshop is the zero arm's, on the present brain (demandWorkshop).
func TestLiveDemandPartyScavengerNewBrain(t *testing.T) {
	t.Parallel()
	liveDemandParty(t, "dhp", armDemandNewBrain, armDemandNewBrain)
}

// TestLiveDemandScrollShotsScavengerNewBrain is TestLiveDemandScrollShots with the Scavenger and
// the customer on the new brain (#1163, #1164): the scroll found, sold to the workshop, and the
// shots the workshop crafts bought by the customer.
func TestLiveDemandScrollShotsScavengerNewBrain(t *testing.T) {
	t.Parallel()
	liveDemandScrollShots(t, "dhs", armDemandNewBrain, armDemandNewBrain)
}

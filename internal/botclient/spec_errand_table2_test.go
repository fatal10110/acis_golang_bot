package botclient_test

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// More rows of the tables of spec_errands_test.go (a to d): the class change's
// visit, one test for each errand and table so that a row registers with its own
// feature on the new brain (spec_brains_errands_test.go).

// classChangeRow is the visit to the class master with its page awaited (atMasterPage):
// a level 20 human mystic in a town (the trainer's travel map has a gatekeeper), the
// master 200 east, clicked and clicked again.
var classChangeRow = errandRow{
	name:   "classchange",
	config: classConfig,
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		return atMasterPage(t, cfg, me(botclient.ClassHumanMystic, 20, 200), leader)
	},
}

// Features: kernel, classchange, prompts, party, partyrooms.
//
// Table (a) for the class change's visit.
func TestSpecErrandPartyInvitationClassChange(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{{classChangeRow, false, false}})
}

// Features: kernel, classchange, trade.
//
// Table (b) for the class change's visit.
func TestSpecErrandTradeRequestClassChange(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{{classChangeRow, false}})
}

// Features: kernel, classchange, status.
//
// Table (c) for the class change's visit.
func TestSpecErrandStatusClassChange(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{{classChangeRow, "classchange"}})
}

// Features: kernel, classchange, party.
//
// Table (d) for the class change's visit.
func TestSpecErrandHoldsInTownClassChange(t *testing.T) {
	specErrandHoldsInTown(t, []holdsRow{{classChangeRow, 600, false}})
}

// gearRow is the gear errand's UseItem sent for the better sword, the server's
// answer awaited, in a town (EnchantTravel: the gear templates and a gatekeeper
// at X 100).
var gearRow = errandRow{
	name: "gear",
	config: func(*testing.T) botclient.BrainConfig {
		cfg := specConfig()
		cfg.Travel = botclient.EnchantTravel(botclient.Point{X: 100})
		return cfg
	},
	reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
		t.Helper()
		worn, better := gearItem(201, gearShortSword, gearRHand, true), gearItem(210, gearLongSword, gearRHand, false)
		s := gearBot(t, cfg, gearClassFighter, 0, worn, better)
		s.feed(leader)
		s.gearWantUse(gearRule, gearWithin, better.ObjectID)
		return s
	},
}

// Features: kernel, gear, prompts, party, partyrooms.
//
// Table (a) for the gear errand's wait for the server.
func TestSpecErrandPartyInvitationGear(t *testing.T) {
	specErrandPartyInvitation(t, []partyInvitationRow{{gearRow, false, false}})
}

// Features: kernel, gear, trade.
//
// Table (b) for the gear errand's wait for the server.
func TestSpecErrandTradeRequestGear(t *testing.T) {
	specErrandTradeRequest(t, []tradeRequestRow{{gearRow, false}})
}

// Features: kernel, gear, status.
//
// Table (c) for the gear errand: the status does not name it.
func TestSpecErrandStatusGear(t *testing.T) {
	specErrandStatus(t, []errandStatusRow{{gearRow, ""}})
}

// Features: kernel, gear, party.
//
// Table (d) for the gear errand's wait for the server.
func TestSpecErrandHoldsInTownGear(t *testing.T) {
	specErrandHoldsInTown(t, []holdsRow{{gearRow, 600, false}})
}

// inTown is row with a gatekeeper at X 100 added to the map of its history: the
// bot stands in a town, the one a member of a player's party holds its errand
// in (table (d)). The valuables round's, the crafter's and the customer's
// histories have no gatekeeper of their own, and adding one to their rows of
// tables (a) to (c) would put a gatekeeper trip in their history.
func inTown(row errandRow) errandRow {
	row.name += " in town"
	config := row.config
	row.config = func(t *testing.T) botclient.BrainConfig {
		t.Helper()
		cfg := config(t)
		botclient.AddGatekeeper(cfg.Travel, botclient.Point{X: 100})
		return cfg
	}
	return row
}

// Features: kernel, valuables, party.
//
// Table (d) for the merchant's look at the private warehouse: it holds no member.
// A party's leader calls the bot (called) and a bot called away ends its look and
// its round at once (docs/valuables/round-end.md "Cut-off"), so the member walks
// after its leader.
func TestSpecErrandHoldsInTownValuables(t *testing.T) {
	specErrandHoldsInTown(t, []holdsRow{{inTown(valuablesRow), 600, true}})
}

// Features: kernel, crafting, party.
//
// Table (d) for the crafter's cycle.
func TestSpecErrandHoldsInTownCraft(t *testing.T) {
	specErrandHoldsInTown(t, []holdsRow{{inTown(craftRow), 600, false}})
}

// Features: kernel, market, party.
//
// Table (d) for the customer's order at a workshop.
func TestSpecErrandHoldsInTownWorkshop(t *testing.T) {
	specErrandHoldsInTown(t, []holdsRow{{inTown(workshopRow), 600, false}})
}

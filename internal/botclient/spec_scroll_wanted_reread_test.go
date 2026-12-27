package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// A reading of the wanted scrolls is kept while nothing it reads changed (#1613): these specs change the
// board under a bot and ask the next reading to see it.
func init() {
	registerSpecs(TestSpecScrollWantedFollowsTheBoard)
}

// Features: valuables, market, project.
//
// A stored recipe scroll is a valuable until a workshop that does not know it wants it on the board, is
// one again once the want is gone, and follows a change of the workshop's listing: each within a second
// of the change, the time between two readings. The present brain holds it a valuable all along.
func TestSpecScrollWantedFollowsTheBoard(t *testing.T) {
	cfg, reg := valuablesConfig(t)
	cfg.Travel = botclient.ValuableScrollTravel()
	cfg.Persona.Project = botclient.DefaultProjectPolicy()
	cfg.Persona.Project.Enabled = false
	cfg.Market = cfg.Stores
	at := botclient.Point{X: 100}
	claim, ok := cfg.Market.Claim(at, true)
	if !ok {
		t.Fatal("the board refused a place")
	}
	publish := func(createItem int32, now time.Time) {
		t.Helper()
		if !cfg.Market.Publish(claim, botclient.ProjectBoardWorkshop(scrollSaleWorkshop, createItem), now) {
			t.Fatal("the board refused the listing")
		}
	}
	publish(botclient.SaleRecipeLvl, specStart)
	v := enterValuables(t, cfg, reg, botclient.ItemList{Items: []botclient.Item{stack(100, adenaItem, 100000)}})
	v.looks(botclient.WarehouseItem{ObjectID: valuablesSword, TemplateID: botclient.ValuableSword, Count: 1})
	held := func(step string, want int64) {
		t.Helper()
		v.played(2 * time.Second)
		if !onNewBrain(t) {
			want = 1
		}
		if got := v.snap().ValuablesHeld; got != want {
			t.Fatalf("%s: held %d valuables, want %d", step, got, want)
		}
	}
	held("no want", 1)
	botclient.BoardWant(cfg.Market, scrollSaleWorkshop, botclient.ValuableSword, 1, 60000, v.now)
	held("a want made", 0)
	publish(0, v.now)
	held("the workshop's level under the recipe's", 1)
	publish(botclient.SaleRecipeLvl, v.now)
	held("the workshop able again", 0)
	cfg.Market.SetWants(scrollSaleWorkshop, nil)
	held("the want gone", 1)
}

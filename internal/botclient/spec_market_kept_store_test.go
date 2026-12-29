package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() { registerSpecs(TestSpecMarketKeptMaterialToStore) }

// Features: market.
//
// A material the board wants at more than a merchant pays is kept for a
// customer sale. A bot on no supply trip has no town visit to post one, so a buy
// store that pays over the merchant takes the whole stack, also under the price
// the material is kept for (#1674). The present brain keeps by the ledger alone,
// which does not name it.
func TestSpecMarketKeptMaterialToStore(t *testing.T) {
	const workshop int32 = 0x10000009
	cfg, _ := marketMetered(marketSaleConfig(t))
	board := botclient.NewStoreRegistry([]botclient.Point{saleAt}, nil, 5, 150)
	var want botclient.WantPiece
	want.SetItem(animalSkin)
	want.SetUnits(1)
	want.SetPrice(10)
	board.SetWants(workshop, []botclient.WantPiece{want})
	cfg.Market = board
	l := newLogged(t, cfg)
	l.enter(me(botclient.ClassHumanMystic, 15, 0), marketItems(adena(10000), skins), marketBuyStore(marketBuyer, 80))
	l.marketClicks(marketBuyer)
	if onNewBrain(t) {
		if kept := l.record("demand: item kept for a buyer"); kept["item"] != float64(animalSkin) || kept["hunt"] != float64(10) {
			t.Fatalf("kept record %v, want the skin at the want's price", kept)
		}
	}
	l.feed(marketSkinList(marketBuyer, 7, 20))
	l.marketWantRaw(5*time.Second, botwire.EncodeRequestPrivateStoreSell(marketBuyer,
		[]botwire.SaleRow{{Object: skins.ObjectID, TemplateID: animalSkin, Count: skins.Count, Price: 7}}))
}

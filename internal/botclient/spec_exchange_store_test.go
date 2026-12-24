package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Features: market, multisell, gear.
//
// A bot short of the crystals of the luxury C sword, with the adena past the
// gear floor to pay them, buys them from a store: the market board lists a
// sell store in its town with both crystals, and the bot walks to the listed
// place: the exchange's store wants (exchangeStoreWants) are what takes it
// there. With no store listing them the market has nothing to buy.
func TestSpecExchangeLuxuryBuysCrystalsFromAStore(t *testing.T) {
	crystals := func() botclient.MarketListing {
		return botclient.BoardSellStore(marketSeller,
			botclient.BoardRow{Item: botclient.LuxuryCrystalC(1).TemplateID, Count: 100, Price: 1000},
			botclient.BoardRow{Item: botclient.DualCrystalStack(1).TemplateID, Count: 100, Price: 300})
	}
	enter := func(t *testing.T, listings ...botclient.MarketListing) *spec {
		cfg := msConfig(t, botclient.LuxuryTravel())
		cfg.Market = boardRegistry(t, listings...)
		s := newSpec(t, cfg)
		s.enter(me(0, 40, 0), msExpertise(2), botclient.ItemList{Items: []botclient.Item{msAdena(2000000)}})
		return s
	}
	t.Run("crystals listed", func(t *testing.T) {
		s := enter(t, crystals())
		s.marketWalk(time.Minute, boardPlace)
	})
	t.Run("none listed", func(t *testing.T) {
		s := enter(t)
		s.marketSilent(10 * time.Minute)
	})
}

package botclient_test

// A scroll a full workshop has no room for and two others know (#1614), seen from outside, on the
// new brain: its sell store of products lists it. The present brain keeps it.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() {
	registerSpecs(TestSpecWorkshopSellsSpareScroll)
}

// Features: store, workshop.
//
// A workshop whose full book lacks the recipe of a scroll it carries lists the scroll in its sell
// store beside its sword once two other workshops know the recipe; while one does, it keeps it.
func TestSpecWorkshopSellsSpareScroll(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the full book's rules are the new brain's")
	}
	const scrollObj int32 = 301
	sword := botclient.Item{ObjectID: 300, TemplateID: botclient.WorkshopSword, Count: 1}
	scroll := botclient.Item{ObjectID: scrollObj, TemplateID: botclient.SpareScroll, Count: 1}
	cands := []botclient.StoreItem{
		{ObjectID: sword.ObjectID, TemplateID: sword.TemplateID, Count: 1, Price: 5000, ReferencePrice: 5000},
		{ObjectID: scroll.ObjectID, TemplateID: scroll.TemplateID, Count: 1, Type2: 5, Price: botclient.SpareScrollPrice, ReferencePrice: botclient.SpareScrollPrice},
	}
	swordRow := botwire.StoreRow{Object: 300, Count: 1, Price: 5500}
	for _, tt := range []struct {
		name   string
		owners []int32
		rows   []botwire.StoreRow
	}{
		{name: "one knows it", owners: []int32{0x10000f21}, rows: []botwire.StoreRow{swordRow}},
		{name: "two know it", owners: []int32{0x10000f21, 0x10000f22}, rows: []botwire.StoreRow{swordRow, {Object: scrollObj, Count: 1, Price: 1100}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reg := botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
			rosterKnows(reg, botclient.SpareRecipe, tt.owners...)
			cfg := workshopConfig(nil)
			cfg.Market, cfg.Stores = reg, reg
			cfg.Persona.Gear.Equip = false
			cfg.Persona.Workshop.ProductMarkupMin, cfg.Persona.Workshop.ProductMarkupMax = 110, 110
			cfg.Travel = botclient.SpareScrollTravel()
			s := workshopEnter(t, cfg, workshopBook(), []botclient.Item{sword, scroll, adena(1000)},
				botclient.ExStorageMaxCount{DwarfRecipe: 2, CommonRecipe: 50})
			ask := botwire.EncodeRequestPrivateStoreManageSell()
			if _, ok := s.storePlayTo(time.Minute, ask); !ok {
				t.Fatal("the workshop never asked for its manage window")
			}
			s.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Adena: 1000, Candidates: cands})
			s.storeExpects(30*time.Second, "title", botwire.EncodeSetPrivateStoreMsgSell(storeWorkshopTitle))
			s.storeExpects(30*time.Second, "list", storeList(tt.rows...))
		})
	}
}

package botclient_test

// The spec of a workshop's shots past its own need as stock for sale (#1777,
// docs/new-brain/workshop.md "Shots for sale"), on the new brain: the present
// brain lists the carried stack whole.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() { registerSpecs(TestSpecWorkshopSellsSpareShots) }

// Features: store, workshop, shots.
//
// A workshop carrying more Soulshot D than its own weapon keeps (6551 for a D
// blunt of two soulshots), with a customer asking for it on the board, opens a
// sell store that lists the units past that; one carrying no more than that
// opens no sell store for it.
func TestSpecWorkshopSellsSpareShots(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the present brain lists the carried stack whole")
	}
	const kept, customer int32 = 6551, 0x10000099
	ask := botwire.EncodeRequestPrivateStoreManageSell()
	shop := func(t *testing.T, carried int32) (*spec, []botclient.Item) {
		t.Helper()
		weapon := stack(shotStockWeaponObj, botclient.ShotStockWeapon, 1)
		weapon.Equipped, weapon.BodySlot = true, 0x0080
		items := []botclient.Item{weapon, stack(shotStockShotObj, shotStockShot, carried), adena(1000)}
		return storeShopEnters(t, func(c *botclient.BrainConfig) {
			c.Travel = botclient.SaleShotTravel()
			c.Persona.Workshop.Budget = 5_000_000
			botclient.DemandUnits(c.Market, customer, shotStockShot, 156, 15)
		}, items...), items
	}
	book := botclient.RecipeBookItemList{
		Dwarven: true, MaxMP: 100,
		Recipes: []int32{botclient.WorkshopSwordRcp, botclient.WorkshopHelmRcp, botclient.SaleShotRcp},
	}
	t.Run("past its need", func(t *testing.T) {
		s, _ := shop(t, kept+449)
		s.feed(book)
		frames, ok := s.storePlayTo(time.Minute, ask)
		if !ok {
			t.Fatalf("the workshop never asked for its sell manage window, %d frames", len(frames))
		}
		s.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Adena: 1000, Candidates: []botclient.StoreItem{
			{ObjectID: shotStockShotObj, TemplateID: shotStockShot, Count: kept + 449, Price: 10, ReferencePrice: 10},
		}})
		s.storeExpects(30*time.Second, "title", botwire.EncodeSetPrivateStoreMsgSell(storeWorkshopTitle))
		s.storeExpects(30*time.Second, "list", storeList(botwire.StoreRow{Object: shotStockShotObj, Count: 449, Price: 10}))
	})
	t.Run("under its need", func(t *testing.T) {
		s, _ := shop(t, kept)
		s.feed(book)
		if _, asked := storeWrote(s.raw(10*time.Minute), ask); asked {
			t.Fatal("the workshop opened a sell store for the shots it keeps")
		}
	})
}

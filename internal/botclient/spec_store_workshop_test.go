package botclient_test

// The private store's specs of the workshop's three store kinds, the store
// half of them (docs/crafter-market.md section 5): the opening's frames, the
// list, the list the server refuses, and how the open store ends. Which kind
// the town spell picks, and the crafts, are the workshop's specs
// (spec_workshop_test.go). The server is scripted as in spec_store_test.go.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// storeWorkshopTitle is the workshop persona's title, which its buy store, its
// workshop and its sell store of products carry.
const storeWorkshopTitle = "Workshop"

// storeShop is a workshop of workshopConfig on a market board of one town,
// carrying items, its gear errand off (it would wear a product), played on
// until it asks for its first store's manage window of the frame ask.
func storeShop(t *testing.T, ask []byte, edit func(*botclient.BrainConfig), items ...botclient.Item) *spec {
	t.Helper()
	s := storeShopEnters(t, edit, items...)
	frames, ok := s.storePlayTo(time.Minute, ask)
	if !ok {
		t.Fatalf("the workshop never asked for its manage window, %d frames", len(frames))
	}
	if rule, _ := storeWrote(frames, ask); rule != storeRule {
		t.Fatalf("manage window asked by rule %q, want %q", rule, storeRule)
	}
	return s
}

// storeShopEnters is the workshop of storeShop, entered and not played.
func storeShopEnters(t *testing.T, edit func(*botclient.BrainConfig), items ...botclient.Item) *spec {
	t.Helper()
	reg := botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
	cfg := workshopConfig(nil)
	cfg.Market, cfg.Stores = reg, reg
	cfg.Persona.Gear.Equip = false
	cfg.Travel = botclient.StoreWorkshopTravel()
	if edit != nil {
		edit(&cfg)
	}
	return workshopEnter(t, cfg, workshopBook(), items)
}

// storeFees is the workshop's fee schedule of the specs, which tells the
// percent from the minimum: 4 percent of the sword's 5000 is 200, and of the
// helm's 3000 the 120 the minimum of 150 lifts.
func storeFees(c *botclient.BrainConfig) {
	c.Persona.Workshop.FeePercent, c.Persona.Workshop.FeeMin = 4, 150
}

// storeFeeOffers are the sword's and the helm's fees of storeFees, the more
// valuable product first.
func storeFeeOffers() []botwire.WorkshopOffer {
	return []botwire.WorkshopOffer{
		{RecipeID: botclient.WorkshopSwordRcp, Cost: 200}, {RecipeID: botclient.WorkshopHelmRcp, Cost: 150},
	}
}

// storeExpects plays s on up to within until it wrote want, by rule "store".
func (s *spec) storeExpects(within time.Duration, what string, want []byte) {
	s.t.Helper()
	frames, ok := s.storePlayTo(within, want)
	if !ok {
		s.t.Fatalf("no %s within %s", what, within)
	}
	if rule, _ := storeWrote(frames, want); rule != storeRule {
		s.t.Fatalf("%s written by rule %q, want %q", what, rule, storeRule)
	}
}

// storeShownAs has the server show the workshop seated in a store of type typ.
func (s *spec) storeShownAs(typ uint8) {
	s.t.Helper()
	self := me(botclient.DwarvenFighterID, 20, 0)
	self.StoreType = typ
	s.feed(self, botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
}

// Features: store, workshop.
//
// A workshop that opens a store of its recipes asks for the dwarven page (action
// 37), lists the recipes its manage list named, the most valuable product
// first, each at its fee (FeePercent of the product's value, at least FeeMin:
// storeFees), with the workshop's title, all by rule "store". A list the server answers
// with a second manage list is refused, and the workshop quits.
func TestSpecStoreManufactureOpens(t *testing.T) {
	ask := botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture)
	manage := botclient.RecipeShopManageList{
		OwnerID: selfID, Adena: 1000, Dwarven: true,
		Book: []botwire.WorkshopRecipe{{RecipeID: botclient.WorkshopSwordRcp, Index: 1}, {RecipeID: botclient.WorkshopHelmRcp, Index: 2}},
	}
	list := botwire.EncodeRequestRecipeShopListSet(storeFeeOffers())
	t.Run("opens", func(t *testing.T) {
		s := storeShop(t, ask, storeFees)
		s.feed(manage)
		s.storeExpects(30*time.Second, "title", botwire.EncodeRequestRecipeShopMessageSet(storeWorkshopTitle))
		s.storeExpects(30*time.Second, "list", list)
		s.storeShownAs(5)
		if frames := s.raw(time.Minute); storeSome(frames) {
			t.Fatalf("the open workshop wrote %d store frames", len(frames))
		}
	})
	t.Run("a list the server refuses", func(t *testing.T) {
		s := storeShop(t, ask, storeFees)
		s.feed(manage)
		s.storeExpects(30*time.Second, "list", list)
		s.feed(manage)
		s.storeExpects(storeReplyBound, "quit", botwire.EncodeRequestRecipeShopManageQuit())
	})
	t.Run("no manage list", func(t *testing.T) {
		s := storeShop(t, ask, storeFees)
		s.storeExpects(30*time.Second, "quit", botwire.EncodeRequestRecipeShopManageQuit())
	})
}

// Features: store, workshop.
//
// An open workshop with MP under its cheapest recipe's cost that took no order
// for Persona.Workshop.MPIdle quits, as no customer can order from it; an
// order (the crafter's system message, made or failed) restarts that clock, and
// MP enough for the cheapest recipe holds the store.
func TestSpecStoreManufactureIdle(t *testing.T) {
	ask := botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture)
	quit := botwire.EncodeRequestRecipeShopManageQuit()
	const idle = 5 * time.Minute
	open := func(t *testing.T, mp int32) *spec {
		s := storeShop(t, ask, storeFees)
		s.feed(botclient.RecipeShopManageList{
			OwnerID: selfID, Adena: 1000, Dwarven: true,
			Book: []botwire.WorkshopRecipe{{RecipeID: botclient.WorkshopSwordRcp, Index: 1}, {RecipeID: botclient.WorkshopHelmRcp, Index: 2}},
		})
		s.storeExpects(30*time.Second, "list", botwire.EncodeRequestRecipeShopListSet(storeFeeOffers()))
		s.storeShownAs(5)
		s.feed(vitals(100, mp))
		return s
	}
	t.Run("idle with too little MP", func(t *testing.T) {
		s := open(t, 20)
		if frames := s.raw(idle - 30*time.Second); storeSome(frames) {
			t.Fatalf("the workshop wrote %d store frames before its MP idle", len(frames))
		}
		s.storeExpects(time.Minute, "quit", quit)
	})
	for _, order := range []struct {
		name string
		id   int32
	}{{"made", botclient.MsgWorkshopMade}, {"made several", botclient.MsgWorkshopMadeMany}, {"failed", botclient.MsgWorkshopFailed}} {
		t.Run("an order "+order.name+" restarts the clock", func(t *testing.T) {
			s := open(t, 20)
			s.raw(3 * time.Minute)
			s.feed(botclient.SystemMessage{ID: order.id, Text: [2]string{"buyer"}})
			if frames := s.raw(idle - 30*time.Second); storeSome(frames) {
				t.Fatalf("the workshop wrote %d store frames within its MP idle of the order", len(frames))
			}
			s.storeExpects(time.Minute, "quit", quit)
		})
	}
	t.Run("MP for a recipe holds", func(t *testing.T) {
		s := open(t, 30)
		if frames := s.raw(idle + 2*time.Minute); storeSome(frames) {
			t.Fatalf("the workshop wrote %d store frames with MP enough for a craft", len(frames))
		}
	})
}

// Features: store, workshop.
//
// A workshop short of a material its learned targets need opens a buy store: it
// asks for the buy manage window, titles it, and lists the candidates it
// lacks, the units lacking at the session's markup of the reference price,
// and none the targets do not need. The server showing the shortfall met (an
// InventoryUpdate) ends the session: the buy quit by rule "store". A second
// manage list is the server refusing the list, and a manage list with
// nothing the workshop needs is quit.
func TestSpecStoreBuys(t *testing.T) {
	ask := botwire.EncodeRequestPrivateStoreManageBuy()
	quit := botwire.EncodeRequestPrivateStoreQuitBuy()
	one := botclient.Item{ObjectID: workshopOreObj, TemplateID: botclient.WorkshopOre, Count: 1, SubCategory: 5}
	gems := botclient.Item{ObjectID: workshopGemObj, TemplateID: botclient.WorkshopGem, Count: 3, SubCategory: 5}
	ore := botwire.BuyStoreItem{TemplateID: botclient.WorkshopOre, Count: 1, ReferencePrice: 10}
	gem := botwire.BuyStoreItem{TemplateID: botclient.WorkshopGem, Count: 1, ReferencePrice: 20}
	// The sword takes two ore and the bot carries one (the helm's three gems it
	// carries): one ore at 70 % of 10.
	list := botwire.EncodeSetPrivateStoreListBuy([]botwire.BuyListRow{{TemplateID: botclient.WorkshopOre, Count: 1, Price: 7}})
	manage := botclient.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 100000, Candidates: []botwire.BuyStoreItem{gem, ore}}
	asks := func(t *testing.T) *spec { return storeShop(t, ask, nil, one, gems, adena(100000)) }
	t.Run("opens", func(t *testing.T) {
		s := asks(t)
		s.feed(manage)
		s.storeExpects(30*time.Second, "title", botwire.EncodeSetPrivateStoreMsgBuy(storeWorkshopTitle))
		s.storeExpects(30*time.Second, "list", list)
		s.storeShownAs(3)
		if frames := s.raw(time.Minute); storeSome(frames) {
			t.Fatalf("the open buy store wrote %d store frames", len(frames))
		}
	})
	t.Run("the shortfall met ends it", func(t *testing.T) {
		s := asks(t)
		s.feed(manage)
		s.storeExpects(30*time.Second, "list", list)
		s.storeShownAs(3)
		s.raw(2 * time.Second) // it takes the store for open at its next decision
		s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{
			State: botclient.ItemModified, Item: botclient.Item{ObjectID: workshopOreObj, TemplateID: botclient.WorkshopOre, Count: 2, SubCategory: 5},
		}}})
		s.storeExpects(10*time.Second, "quit", quit)
	})
	t.Run("a list the server refuses", func(t *testing.T) {
		s := asks(t)
		s.feed(manage)
		s.storeExpects(30*time.Second, "list", list)
		s.feed(manage)
		s.storeExpects(storeReplyBound, "quit", quit)
	})
	t.Run("nothing the workshop needs", func(t *testing.T) {
		s := asks(t)
		s.feed(botclient.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 100000, Candidates: []botwire.BuyStoreItem{gem}})
		title := botwire.EncodeSetPrivateStoreMsgBuy(storeWorkshopTitle)
		frames, ok := s.storePlayTo(30*time.Second, quit)
		if !ok {
			t.Fatalf("no quit within 30 s, %d frames", len(frames))
		}
		// The title goes out and no list: the empty buy list is not sent.
		if _, titled := storeWrote(frames, title); !titled {
			t.Fatal("the workshop did not title a buy store with nothing to list")
		}
		storeOnly(t, frames, ask, title, quit)
	})
	t.Run("no manage list", func(t *testing.T) {
		s := asks(t)
		s.storeExpects(30*time.Second, "quit", quit)
	})
}

// Features: store, workshop.
//
// A workshop carrying a product opens a sell store of it, with the workshop's
// title: the sell manage window, then a list of the products only, each at the
// product markup of its reference price, within the workshop budget left; a
// material is not listed, and a budget short of one unit lists nothing. The
// markup is 110 percent and the budget 6000, which buys one of two swords of
// 5000 at 5500.
func TestSpecStoreSellsProducts(t *testing.T) {
	ask := botwire.EncodeRequestPrivateStoreManageSell()
	sword := botclient.Item{ObjectID: 300, TemplateID: botclient.WorkshopSword, Count: 2}
	ore := botclient.Item{ObjectID: workshopOreObj, TemplateID: botclient.WorkshopOre, Count: 5, SubCategory: 5}
	cands := []botclient.StoreItem{
		{ObjectID: ore.ObjectID, TemplateID: ore.TemplateID, Count: 5, Type2: 5, Price: 10, ReferencePrice: 10},
		{ObjectID: sword.ObjectID, TemplateID: sword.TemplateID, Count: 2, Price: 5000, ReferencePrice: 5000},
	}
	priced := func(budget int64) func(*botclient.BrainConfig) {
		return func(c *botclient.BrainConfig) {
			c.Persona.Workshop.ProductMarkupMin, c.Persona.Workshop.ProductMarkupMax = 110, 110
			c.Persona.Workshop.Budget = budget
		}
	}
	t.Run("lists the products", func(t *testing.T) {
		s := storeShop(t, ask, priced(6000), sword, ore, adena(1000))
		s.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Adena: 1000, Candidates: cands})
		s.storeExpects(30*time.Second, "title", botwire.EncodeSetPrivateStoreMsgSell(storeWorkshopTitle))
		s.storeExpects(30*time.Second, "list", storeList(botwire.StoreRow{Object: 300, Count: 1, Price: 5500}))
		s.storeShownAs(1)
		if frames := s.raw(time.Minute); storeSome(frames) {
			t.Fatalf("the open sell store wrote %d store frames", len(frames))
		}
	})
	t.Run("a budget short of a unit opens no sell store", func(t *testing.T) {
		s := storeShopEnters(t, priced(5000), sword, ore, adena(1000))
		if _, asked := storeWrote(s.raw(5*time.Minute), ask); asked {
			t.Fatal("the workshop asked for a sell store's manage window with a budget short of a unit")
		}
	})
}

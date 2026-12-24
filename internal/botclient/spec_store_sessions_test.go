package botclient_test

// The workshop's store sessions, the selector's side of them
// (docs/crafter-market.md section 5, "Which kind"): which store the town
// spell's sessions step opens next, the recipes the workshop lists, and the
// store kinds' rows of crystals and gear. The server is scripted as in
// spec_store_test.go; a store's frames are compared as bytes.

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// storeKindAsked names the manage window a frame asks for: the workshop's
// sell store of products, its buy store, its workshop.
func storeKindAsked(f []byte) string {
	switch {
	case bytes.Equal(f, botwire.EncodeRequestPrivateStoreManageSell()):
		return "sell"
	case bytes.Equal(f, botwire.EncodeRequestPrivateStoreManageBuy()):
		return "buy"
	case bytes.Equal(f, botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture)):
		return "workshop"
	}
	return ""
}

// storeOpenings plays s on, one second at a time, until it asked for n manage
// windows, and returns their kinds in order. It fails the spec when a window
// is not asked by rule "store", or a session does not go by within gap of the
// one before: an opening unanswered is quit after the reply timeout, and the
// next waits Retry.
func (s *spec) storeOpenings(n int, gap time.Duration) []string {
	s.t.Helper()
	var kinds []string
	last := s.now
	for len(kinds) < n {
		if s.now.Sub(last) > gap {
			s.t.Fatalf("no manage window within %s of the one before, asked so far: %v", gap, kinds)
		}
		for _, f := range s.raw(time.Second) {
			if k := storeKindAsked(f.Frame); k != "" {
				if f.Rule != storeRule {
					s.t.Fatalf("%s window asked by rule %q, want %q", k, f.Rule, storeRule)
				}
				kinds, last = append(kinds, k), s.now
			}
		}
	}
	return kinds
}

// Features: store, workshop.
//
// A workshop with work for all three store kinds opens them in turn, the sell
// store of its products, the buy store and the workshop, and round again: the
// kind after the last session's with work, so a product no customer buys
// keeps the sell store's work and never keeps the buy store or the workshop
// from opening. A kind without work is passed over. No manage list comes, so
// every opening is quit and waits Retry.
func TestSpecStoreSessionOrder(t *testing.T) {
	sword := botclient.Item{ObjectID: 300, TemplateID: botclient.WorkshopSword, Count: 1}
	ore := botclient.Item{ObjectID: workshopOreObj, TemplateID: botclient.WorkshopOre, Count: 1, SubCategory: 5}
	retry := func(c *botclient.BrainConfig) { c.Persona.Store.Retry = storeRetry }
	const gap = storeRetry + 30*time.Second
	for _, tt := range []struct {
		name  string
		items []botclient.Item
		want  []string
	}{
		{"every kind has work", []botclient.Item{sword, ore, adena(100000)}, []string{"sell", "buy", "workshop", "sell", "buy", "workshop"}},
		{"no buy store without adena to buy with", []botclient.Item{sword, ore}, []string{"sell", "workshop", "sell", "workshop"}},
		{"the workshop alone", nil, []string{"workshop", "workshop", "workshop"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := storeShopEnters(t, retry, tt.items...)
			if got := s.storeOpenings(len(tt.want), gap); !slices.Equal(got, tt.want) {
				t.Fatalf("openings %v, want %v", got, tt.want)
			}
		})
	}
	t.Run("a kind that gains work is next in turn", func(t *testing.T) {
		s := storeShopEnters(t, retry, sword, ore)
		if got, want := s.storeOpenings(3, gap), []string{"sell", "workshop", "sell"}; !slices.Equal(got, want) {
			t.Fatalf("openings %v, want %v", got, want)
		}
		s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: adena(100000)}}})
		if got, want := s.storeOpenings(2, gap), []string{"buy", "workshop"}; !slices.Equal(got, want) {
			t.Fatalf("openings %v after the adena came, want %v", got, want)
		}
	})
}

// storeRowsShop is a workshop of StoreRowsTravel(extra) that knows the sword,
// the helm, StoreRowsHigh's recipe and the extra recipes, carrying nothing,
// played on until it asks for its workshop's manage window. It returns the
// spec, the board and the recipes of the book. The recipes unlearned are
// named by the manage list and not by the character's book.
func storeRowsShop(t *testing.T, extra int, unlearned ...int32) (*spec, *botclient.StoreRegistry, []int32) {
	t.Helper()
	reg := botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
	cfg := workshopConfig(nil)
	cfg.Market, cfg.Stores = reg, reg
	cfg.Persona.Gear.Equip = false
	cfg.Travel = botclient.StoreRowsTravel(extra)
	storeFees(&cfg)
	book := []int32{
		botclient.WorkshopSwordRcp, botclient.WorkshopHelmRcp, botclient.StoreRowsHigh, botclient.StoreRowsGear, botclient.StoreRowsMid,
	}
	for i := range int32(extra) {
		book = append(book, botclient.StoreRowsFirst+i)
	}
	learned := slices.DeleteFunc(slices.Clone(book), func(id int32) bool { return slices.Contains(unlearned, id) })
	s := workshopEnter(t, cfg, []botclient.Event{
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: learned}, botclient.RecipeBookItemList{MaxMP: 100},
	}, nil)
	ask := botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture)
	if _, ok := s.storePlayTo(time.Minute, ask); !ok {
		t.Fatal("the workshop never asked for its manage window")
	}
	return s, reg, book
}

// storeFeeOf is a recipe's fee at storeFees: 4 percent of its product's value,
// at least 150.
func storeFeeOf(value int32) int32 { return max(value*4/100, 150) }

// listedRecipes feeds the workshop's manage list naming book, in reverse and with
// an id no game data knows, and expects the list it sends to be offers.
func (s *spec) listedRecipes(book []int32, offers []botwire.WorkshopOffer) {
	s.t.Helper()
	rows := []botwire.WorkshopRecipe{{RecipeID: 9999, Index: 1}}
	for i, id := range slices.Backward(book) {
		rows = append(rows, botwire.WorkshopRecipe{RecipeID: id, Index: int32(i + 2)})
	}
	s.feed(botclient.RecipeShopManageList{OwnerID: selfID, Adena: 1000, Dwarven: true, Book: rows})
	s.storeExpects(30*time.Second, "list", botwire.EncodeRequestRecipeShopListSet(offers))
}

// Features: store, workshop.
//
// A workshop lists the recipes its manage list names that the game data
// knows, the learned targets' first (the sword, the helm and a piece of gear,
// which the intermediate its recipe takes follows), then the rest
// by product value, the most valuable first, though one is worth more than a
// target's product; each at its fee. At most 20 go out, the 15 most valuable
// of the rest after the targets, the intermediate and the product worth 4000.
func TestSpecStoreWorkshopRows(t *testing.T) {
	offer := func(id, value int32) botwire.WorkshopOffer {
		return botwire.WorkshopOffer{RecipeID: id, Cost: storeFeeOf(value)}
	}
	extra := func(i int32) botwire.WorkshopOffer { return offer(botclient.StoreRowsFirst+i, 100*(i+1)) }
	// The targets and the intermediate the gear's recipe takes, then the
	// product worth 4000.
	head := []botwire.WorkshopOffer{
		offer(botclient.WorkshopSwordRcp, 5000), offer(botclient.WorkshopHelmRcp, 3000),
		offer(botclient.StoreRowsGear, 2500), offer(botclient.StoreRowsMid, 10), offer(botclient.StoreRowsHigh, 4000),
	}
	t.Run("targets, then the rest by value", func(t *testing.T) {
		s, _, book := storeRowsShop(t, 3)
		s.listedRecipes(book, append(head, extra(2), extra(1), extra(0)))
	})
	t.Run("a customer's demand before the rest", func(t *testing.T) {
		s, reg, book := storeRowsShop(t, 3)
		reg.DemandPays(handCustomer, botclient.StoreRowsFirst+100, 500)
		s.listedRecipes(book, []botwire.WorkshopOffer{head[0], head[1], head[2], head[3], extra(0), head[4], extra(2), extra(1)})
	})
	t.Run("a demand that names the recipe", func(t *testing.T) {
		s, reg, book := storeRowsShop(t, 3)
		reg.DemandRecipe(handCustomer, botclient.StoreRowsFirst, 500)
		s.listedRecipes(book, []botwire.WorkshopOffer{head[0], head[1], head[2], head[3], extra(0), head[4], extra(2), extra(1)})
	})
	t.Run("a target the character has not learned is not first", func(t *testing.T) {
		s, _, book := storeRowsShop(t, 3, botclient.StoreRowsGear)
		s.listedRecipes(book, []botwire.WorkshopOffer{head[0], head[1], head[4], head[2], extra(2), extra(1), extra(0), head[3]})
	})
	t.Run("another crafter's hand-over is not first", func(t *testing.T) {
		s, reg, book := storeRowsShop(t, 3)
		id := reg.PostHandoverFor(handCustomer, botclient.StoreRowsFirst, 0, []int32{handStranger}, 0, botclient.HandoverPostTTL, s.now)
		if !reg.ClaimHandover(id, handStranger, 0, s.now) {
			t.Fatal("the stranger's claim was refused")
		}
		s.listedRecipes(book, append(head, extra(2), extra(1), extra(0)))
	})
	t.Run("at most 20", func(t *testing.T) {
		s, _, book := storeRowsShop(t, 25)
		want := head
		for i := int32(24); len(want) < 20; i-- {
			want = append(want, extra(i))
		}
		s.listedRecipes(book, want)
	})
}

// Features: trade, workshop, market, store.
//
// A workshop that took a customer's scroll and registered the recipe lists
// that recipe first, the hand-over's, before the learned targets: the helm
// ahead of the sword, which the targets' order would put first.
func TestSpecStoreWorkshopRowsHandover(t *testing.T) {
	l, _ := handoverReady(t, storeFees)
	l.handoverOpen()
	l.feed(botclient.TradeOtherAdd{Item: handScroll})
	l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	l.feed(botclient.TradePressOwnOk{}, botclient.TradePressOtherOk{})
	l.feed(botclient.SendTradeDone{Success: true}, itemGained(handScrollID, botclient.WorkshopHelmScroll, 1))
	if rule, p := l.next(30 * time.Second); rule != "recipe" || p != botwire.ClientPacket(botwire.ClientUseItem{ObjectID: handScrollID}) {
		t.Fatalf("next frame = rule %q %#v, want the scroll used by rule recipe", rule, p)
	}
	l.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: handScrollID, TemplateID: botclient.WorkshopHelmScroll}}}},
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{botclient.WorkshopSwordRcp, botclient.WorkshopHelmRcp}})
	l.storeExpects(time.Minute, "workshop manage window", botwire.EncodeRequestActionUse(botwire.ActionDwarvenManufacture))
	l.feed(botclient.RecipeShopManageList{
		OwnerID: selfID, Adena: 1000, Dwarven: true,
		Book: []botwire.WorkshopRecipe{{RecipeID: botclient.WorkshopSwordRcp, Index: 1}, {RecipeID: botclient.WorkshopHelmRcp, Index: 2}},
	})
	l.storeExpects(30*time.Second, "list", botwire.EncodeRequestRecipeShopListSet([]botwire.WorkshopOffer{
		{RecipeID: botclient.WorkshopHelmRcp, Cost: 150}, {RecipeID: botclient.WorkshopSwordRcp, Cost: 200},
	}))
}

// Features: trade, workshop, market, store.
//
// A workshop that registered a customer's recipe opens its workshop once, ahead
// of the rotation, and then goes on in turn: with a sword to sell and the
// store's retry wait, its next two openings are the workshop, then the sell
// store, not the workshop again.
func TestSpecStoreSessionForcedOnce(t *testing.T) {
	l, _ := handoverReady(t, func(c *botclient.BrainConfig) { c.Persona.Store.Retry = storeRetry },
		botclient.Item{ObjectID: handProduct, TemplateID: botclient.WorkshopSword, Count: 1})
	l.handoverOpen()
	l.feed(botclient.TradeOtherAdd{Item: handScroll})
	l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	l.feed(botclient.TradePressOwnOk{}, botclient.TradePressOtherOk{})
	l.feed(botclient.SendTradeDone{Success: true}, itemGained(handScrollID, botclient.WorkshopHelmScroll, 1))
	if rule, p := l.next(30 * time.Second); rule != "recipe" || p != botwire.ClientPacket(botwire.ClientUseItem{ObjectID: handScrollID}) {
		t.Fatalf("next frame = rule %q %#v, want the scroll used by rule recipe", rule, p)
	}
	l.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: botclient.Item{ObjectID: handScrollID, TemplateID: botclient.WorkshopHelmScroll}}}},
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{botclient.WorkshopSwordRcp, botclient.WorkshopHelmRcp}})
	if got := l.storeOpenings(2, 2*time.Minute); !slices.Equal(got, []string{"workshop", "sell"}) {
		t.Fatalf("openings %v, want the workshop once and then the sell store", got)
	}
}

// The gear specs' cast: the buy store's price of the D weapon at 70 percent of
// its 644000, the weapon worn, and a unit a fighter sells.
const (
	storeGearPrice = 450800
	storeGearWorn  = 9510
	storeGearSold  = 9600
	// storeCrystalDPrice is Crystal D's price in the gear specs' game data.
	storeCrystalDPrice = 650
)

// storeGearEnters is a workshop of StoreGearTravel(crystalDPrice) that knows
// Create Item 1 and Crystallize 2 (Warsmith: C-grade gear too), on a market board of one town, with the gear
// errand off, a reserve floor of 1000 adena and edit applied last, carrying
// items. It is entered, not played.
func storeGearEnters(t *testing.T, crystalDPrice int32, edit func(*botclient.BrainConfig), items ...botclient.Item) *spec {
	t.Helper()
	return storeGearBookEnters(t, workshopBook(), crystalDPrice, edit, items...)
}

// storeGearBookEnters is storeGearEnters with the recipe book book.
func storeGearBookEnters(t *testing.T, book []botclient.Event, crystalDPrice int32, edit func(*botclient.BrainConfig), items ...botclient.Item) *spec {
	t.Helper()
	cfg, skills := storeGearConfig(nil, crystalDPrice, edit)
	return workshopEnter(t, cfg, book, items, skills)
}

// storeGearLooks is storeGearEnters with a keeper of the private warehouse in
// reach, played through the look at it, which holds stored.
func storeGearLooks(t *testing.T, stored []botclient.WarehouseItem, items ...botclient.Item) *spec {
	t.Helper()
	at := botclient.Point{X: 7000}
	cfg, skills := storeGearConfig(&at, storeCrystalDPrice, nil)
	return workshopLooks(t, cfg, at, items, stored, skills)
}

// storeGearConfig is the configuration of storeGearEnters, the keeper of the
// private warehouse at keeper if given, and the skills it knows.
func storeGearConfig(keeper *botclient.Point, crystalDPrice int32, edit func(*botclient.BrainConfig)) (botclient.BrainConfig, botclient.SkillList) {
	reg := botclient.NewStoreRegistry([]botclient.Point{{}}, nil, 5, 150)
	cfg := workshopConfig(keeper)
	cfg.Market, cfg.Stores = reg, reg
	cfg.Persona.Gear.Equip = false
	cfg.Persona.Shop.KeepAdena, cfg.Persona.Gear.KeepAdena = 0, 1000
	cfg.Persona.Store.Retry = storeRetry
	cfg.Persona.Store.SessionMin, cfg.Persona.Store.SessionMax = storeSession, storeSession
	cfg.Travel = botclient.StoreGearTravel(crystalDPrice)
	if keeper != nil {
		cfg.Travel.WithKeeper(*keeper)
	}
	if edit != nil {
		edit(&cfg)
	}
	return cfg, botclient.SkillList{Skills: []botclient.KnownSkill{
		{ID: botclient.CreateItemSkill, Level: 1}, {ID: botclient.CraftCrystallizeSkill, Level: 2},
	}}
}

// storeWornWeapon is the D weapon the workshop wears, which its buy store may
// buy more of: the server lists only what the owner holds, worn included.
func storeWornWeapon() botclient.Item {
	return botclient.Item{ObjectID: storeGearWorn, TemplateID: botclient.CraftWeapon, Count: 1, Equipped: true}
}

// Features: store, workshop.
//
// A workshop short of Crystal D (its sword takes one a craft, it holds none)
// that holds D-grade gear whose crystals are worth more than it and more than
// the price it would pay opens a buy store for more of it: the rows after the
// materials it lacks, one unit of each +0 candidate at the buy markup, the
// most valuable first and cut to the store's row limit, titled with the
// workshop's title. No row lists C-grade gear, gear a merchant sells or an
// enchanted candidate. The gear row is the rule's work alone, and the store
// does not open when the workshop holds Crystal D, when a customer asks for the
// gear, when only an enchanted piece is held, when the gear's crystals are
// worth less than it or than the price, when the price is not over the
// merchant's buy-back, or when the adena past the reserve floor covers no
// unit. A piece the adena left after the materials does not cover is not
// listed, and a piece a fighter sells fills its row and ends the session.
func TestSpecStoreBuysGear(t *testing.T) {
	ask := botwire.EncodeRequestPrivateStoreManageBuy()
	weapon := botwire.BuyStoreItem{TemplateID: botclient.CraftWeapon, Count: 1, ReferencePrice: 644000}
	ore := botwire.BuyStoreItem{TemplateID: botclient.WorkshopOre, Count: 1, ReferencePrice: 10}
	oreItem := botclient.Item{ObjectID: workshopOreObj, TemplateID: botclient.WorkshopOre, Count: 1, SubCategory: 5}
	gearRow := botwire.BuyListRow{TemplateID: botclient.CraftWeapon, Count: 1, Price: storeGearPrice}
	oreRow := botwire.BuyListRow{TemplateID: botclient.WorkshopOre, Count: 1, Price: 7}
	title := botwire.EncodeSetPrivateStoreMsgBuy(storeWorkshopTitle)
	opens := func(t *testing.T, edit func(*botclient.BrainConfig), items ...botclient.Item) *spec {
		t.Helper()
		s := storeGearEnters(t, storeCrystalDPrice, edit, items...)
		if _, ok := s.storePlayTo(time.Minute, ask); !ok {
			t.Fatal("the workshop never asked for its buy store's manage window")
		}
		return s
	}
	// never plays a workshop that must not open a buy store for five minutes
	// and fails if it asks for one.
	never := func(t *testing.T, crystalDPrice int32, edit func(*botclient.BrainConfig), items ...botclient.Item) {
		t.Helper()
		s := storeGearEnters(t, crystalDPrice, edit, items...)
		if _, asked := storeWrote(s.raw(5*time.Minute), ask); asked {
			t.Fatal("the workshop asked for a buy store's manage window")
		}
	}
	t.Run("the gear row after the materials", func(t *testing.T) {
		s := opens(t, nil, adena(1000000), oreItem, storeWornWeapon())
		s.feed(botclient.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 1000000, Candidates: []botwire.BuyStoreItem{weapon, ore}})
		s.storeExpects(30*time.Second, "title", title)
		s.storeExpects(30*time.Second, "list", botwire.EncodeSetPrivateStoreListBuy([]botwire.BuyListRow{oreRow, gearRow}))
	})
	t.Run("a piece sold fills the row and ends the session", func(t *testing.T) {
		s := opens(t, nil, adena(1000000), storeWornWeapon())
		s.feed(botclient.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 1000000, Candidates: []botwire.BuyStoreItem{weapon}})
		s.storeExpects(30*time.Second, "list", botwire.EncodeSetPrivateStoreListBuy([]botwire.BuyListRow{gearRow}))
		s.storeShownAs(3)
		s.raw(2 * time.Second)
		s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: adena(900000)}}})
		if frames := s.raw(10 * time.Second); storeSome(frames) {
			t.Fatalf("the buy store wrote %d frames before its gear row was filled", len(frames))
		}
		s.feed(itemGained(storeGearSold, botclient.CraftWeapon, 1))
		s.storeExpects(10*time.Second, "quit", botwire.EncodeRequestPrivateStoreQuitBuy())
	})
	t.Run("the adena left after the ore covers no unit of the gear", func(t *testing.T) {
		// 451800 less the floor of 1000 covers the gear row exactly, and the
		// ore row's 7 adena leave it short.
		s := opens(t, nil, adena(451800), oreItem, storeWornWeapon())
		s.feed(botclient.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 451800, Candidates: []botwire.BuyStoreItem{weapon, ore}})
		s.storeExpects(30*time.Second, "list", botwire.EncodeSetPrivateStoreListBuy([]botwire.BuyListRow{oreRow}))
	})
	// The gear the workshop holds besides the weapon: a second D piece, one a
	// spawned merchant sells and a C-grade weapon, all worn.
	piece := func(obj, template int32) botclient.Item {
		return botclient.Item{ObjectID: obj, TemplateID: template, Count: 1, Equipped: true}
	}
	cand := func(template, ref int32) botwire.BuyStoreItem {
		return botwire.BuyStoreItem{TemplateID: template, Count: 1, ReferencePrice: ref}
	}
	held := []botclient.Item{
		adena(1000000), storeWornWeapon(), piece(9511, botclient.StoreGearSecond), piece(9512, botclient.StoreGearMerchant), piece(9513, botclient.StoreCWeapon),
	}
	manage := botclient.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 1000000, Candidates: []botwire.BuyStoreItem{
		cand(botclient.StoreGearMerchant, 300000), cand(botclient.StoreGearSecond, 300000), cand(botclient.StoreCWeapon, 500000), weapon,
	}}
	second := botwire.BuyListRow{TemplateID: botclient.StoreGearSecond, Count: 1, Price: 210000}
	t.Run("a piece listed takes its price off the adena left", func(t *testing.T) {
		// 600000 less the floor covers the weapon (450800) and not the
		// second piece (210000) after it.
		s := opens(t, nil, adena(600000), storeWornWeapon(), piece(9511, botclient.StoreGearSecond))
		s.feed(botclient.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 600000, Candidates: []botwire.BuyStoreItem{cand(botclient.StoreGearSecond, 300000), weapon}})
		s.storeExpects(30*time.Second, "list", botwire.EncodeSetPrivateStoreListBuy([]botwire.BuyListRow{gearRow}))
	})
	t.Run("the most valuable first, no C-grade gear nor gear a merchant sells", func(t *testing.T) {
		s := opens(t, nil, held...)
		s.feed(manage)
		s.storeExpects(30*time.Second, "list", botwire.EncodeSetPrivateStoreListBuy([]botwire.BuyListRow{gearRow, second}))
	})
	t.Run("cut to the buy store's row limit", func(t *testing.T) {
		s := opens(t, nil, held...)
		s.feed(botclient.ExStorageMaxCount{BuyStore: 1}, manage)
		s.storeExpects(30*time.Second, "list", botwire.EncodeSetPrivateStoreListBuy([]botwire.BuyListRow{gearRow}))
	})
	t.Run("an enchanted candidate is no row", func(t *testing.T) {
		s := opens(t, nil, adena(1000000), storeWornWeapon())
		enchanted := weapon
		enchanted.Enchant = 3
		s.feed(botclient.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 1000000, Candidates: []botwire.BuyStoreItem{enchanted}})
		frames, ok := s.storePlayTo(30*time.Second, botwire.EncodeRequestPrivateStoreQuitBuy())
		if !ok {
			t.Fatalf("no quit within 30 s, %d frames", len(frames))
		}
		storeOnly(t, frames, ask, title, botwire.EncodeRequestPrivateStoreQuitBuy())
	})
	t.Run("Crystal D held", func(t *testing.T) {
		never(t, storeCrystalDPrice, nil, adena(1000000), storeWornWeapon(), stack(700, botclient.CraftCrystals, 1))
	})
	t.Run("Crystal D held: the materials only", func(t *testing.T) {
		s := opens(t, nil, adena(1000000), oreItem, storeWornWeapon(), stack(700, botclient.CraftCrystals, 1))
		s.feed(botclient.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 1000000, Candidates: []botwire.BuyStoreItem{weapon, ore}})
		s.storeExpects(30*time.Second, "list", botwire.EncodeSetPrivateStoreListBuy([]botwire.BuyListRow{oreRow}))
	})
	t.Run("Crystal D in the private warehouse", func(t *testing.T) {
		s := storeGearLooks(t, []botclient.WarehouseItem{{ObjectID: 9700, TemplateID: botclient.CraftCrystals, Count: 1}}, adena(1000000), storeWornWeapon())
		if _, asked := storeWrote(s.raw(5*time.Minute), ask); asked {
			t.Fatal("the workshop asked for a buy store's manage window with its Crystal D in the warehouse")
		}
	})
	t.Run("a candidate with no unit is no row", func(t *testing.T) {
		s := opens(t, nil, adena(1000000), storeWornWeapon())
		none := weapon
		none.Count = 0
		s.feed(botclient.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 1000000, Candidates: []botwire.BuyStoreItem{none}})
		frames, ok := s.storePlayTo(30*time.Second, botwire.EncodeRequestPrivateStoreQuitBuy())
		if !ok {
			t.Fatalf("no quit within 30 s, %d frames", len(frames))
		}
		storeOnly(t, frames, ask, title, botwire.EncodeRequestPrivateStoreQuitBuy())
	})
	t.Run("a customer asks for the gear", func(t *testing.T) {
		s := storeGearEnters(t, storeCrystalDPrice, func(c *botclient.BrainConfig) {
			c.Market.DemandPays(handCustomer, botclient.CraftWeapon, 600000)
		}, adena(1000000), storeWornWeapon())
		if _, asked := storeWrote(s.raw(5*time.Minute), ask); asked {
			t.Fatal("the workshop asked for a buy store's manage window")
		}
	})
	t.Run("only an enchanted piece held", func(t *testing.T) {
		worn := storeWornWeapon()
		worn.Enchant = 3
		never(t, storeCrystalDPrice, nil, adena(1000000), worn)
	})
	t.Run("gear whose crystals are worth less than it", func(t *testing.T) {
		never(t, 100, nil, adena(1000000), storeWornWeapon())
	})
	t.Run("a price over what its crystals are worth", func(t *testing.T) {
		// 150 percent of 644000 is over the 760500 of its 1170 Crystal D.
		never(t, storeCrystalDPrice, func(c *botclient.BrainConfig) {
			c.Persona.Workshop.BuyMarkupMin, c.Persona.Workshop.BuyMarkupMax = 150, 150
		}, adena(2000000), storeWornWeapon())
	})
	t.Run("a price not over the merchant's buy-back", func(t *testing.T) {
		never(t, storeCrystalDPrice, func(c *botclient.BrainConfig) {
			c.Persona.Workshop.BuyMarkupMin, c.Persona.Workshop.BuyMarkupMax = 40, 40
		}, adena(1000000), storeWornWeapon())
	})
	t.Run("the adena covers no unit", func(t *testing.T) {
		never(t, storeCrystalDPrice, nil, adena(450799), storeWornWeapon())
	})
}

// storeGearBook is the book of a workshop that makes the D weapon too: the
// sword, the helm and the weapon, so the weapon is a learned target's product.
func storeGearBook() []botclient.Event {
	return []botclient.Event{
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{botclient.WorkshopSwordRcp, botclient.WorkshopHelmRcp, botclient.StoreGearRcp}},
		botclient.RecipeBookItemList{MaxMP: 100},
	}
}

// storeCrystallizes plays s on up to within, a minute at a time, and returns
// which of objs it asked to crystallize (all of one unit), and the minutes in
// which it asked for the manage window of a sell store. It fails the spec on a
// crystallize by a rule other than "workshop".
func (s *spec) storeCrystallizes(within time.Duration, objs ...int32) (crystallized []int32, sells []int) {
	s.t.Helper()
	for minute := range int(within / time.Minute) {
		for _, f := range s.raw(time.Minute) {
			if storeKindAsked(f.Frame) == "sell" {
				sells = append(sells, minute)
			}
			for _, o := range objs {
				if bytes.Equal(f.Frame, botwire.EncodeRequestCrystallizeItem(o, 1)) {
					if f.Rule != workshopRule {
						s.t.Fatalf("crystallize of %d by rule %q, want %q", o, f.Rule, workshopRule)
					}
					crystallized = append(crystallized, o)
				}
			}
		}
	}
	return crystallized, sells
}

// Features: store, workshop.
//
// A piece a fighter sells the workshop's buy store, of the template of a
// product the workshop makes, is not a product: the sell store lists the
// workshop's own unit and not the bought one, and the next town spell's craft
// step crystallizes the bought piece, never the own unit.
func TestSpecStoreBoughtGear(t *testing.T) {
	own := botclient.Item{ObjectID: 9601, TemplateID: botclient.CraftWeapon, Count: 1}
	s := storeGearBookEnters(t, storeGearBook(), storeCrystalDPrice, nil, adena(1000000), own)
	s.storeExpects(2*time.Minute, "sell store's manage window", botwire.EncodeRequestPrivateStoreManageSell())
	s.storeExpects(2*time.Minute, "buy store's manage window", botwire.EncodeRequestPrivateStoreManageBuy())
	s.feed(botclient.PrivateStoreManageListBuy{OwnerID: selfID, Adena: 1000000, Candidates: []botwire.BuyStoreItem{{TemplateID: botclient.CraftWeapon, Count: 1, ReferencePrice: 644000}}})
	s.storeExpects(30*time.Second, "list", botwire.EncodeSetPrivateStoreListBuy([]botwire.BuyListRow{{TemplateID: botclient.CraftWeapon, Count: 1, Price: storeGearPrice}}))
	s.storeShownAs(3)
	s.raw(2 * time.Second)
	s.feed(itemGained(storeGearSold, botclient.CraftWeapon, 1))
	s.storeExpects(10*time.Second, "quit", botwire.EncodeRequestPrivateStoreQuitBuy())
	s.storeShownAs(0)
	s.storeExpects(10*time.Second, "stand", storeStand)
	s.feed(me(botclient.DwarvenFighterID, 20, 0), botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitStanding})
	s.storeExpects(5*time.Minute, "sell store's manage window", botwire.EncodeRequestPrivateStoreManageSell())
	cand := func(obj int32) botclient.StoreItem {
		return botclient.StoreItem{ObjectID: obj, TemplateID: botclient.CraftWeapon, Count: 1, Price: 644000, ReferencePrice: 644000}
	}
	s.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Candidates: []botclient.StoreItem{cand(storeGearSold), cand(own.ObjectID)}})
	s.storeExpects(30*time.Second, "list", storeList(botwire.StoreRow{Object: own.ObjectID, Count: 1, Price: 644000}))
	crystallized, _ := s.storeCrystallizes(80*time.Minute, storeGearSold, own.ObjectID)
	if !slices.Equal(crystallized, []int32{storeGearSold}) {
		t.Fatalf("crystallized objects %v, want only the bought piece %d", crystallized, storeGearSold)
	}
}

// Features: store, workshop.
//
// A D-grade gear product the sell store left unsold for Persona.Workshop.ProductAge
// is no product: its first sell opening past the age is dropped and the next
// town spell's craft step crystallizes it, while ProductAge 0 keeps it a
// product that is offered for good.
func TestSpecStoreProductAge(t *testing.T) {
	own := botclient.Item{ObjectID: 9601, TemplateID: botclient.CraftWeapon, Count: 1}
	noBuy := func(age time.Duration) func(*botclient.BrainConfig) {
		return func(c *botclient.BrainConfig) {
			c.Persona.Workshop.BuyMarkupMin, c.Persona.Workshop.BuyMarkupMax = 0, 0
			c.Persona.Workshop.ProductAge = age
		}
	}
	t.Run("aged", func(t *testing.T) {
		s := storeGearBookEnters(t, storeGearBook(), storeCrystalDPrice, noBuy(30*time.Minute), own)
		crystallized, sells := s.storeCrystallizes(80*time.Minute, own.ObjectID)
		if !slices.Equal(crystallized, []int32{own.ObjectID}) {
			t.Fatalf("crystallized objects %v, want the aged product %d", crystallized, own.ObjectID)
		}
		if len(sells) == 0 || sells[0] > 1 {
			t.Fatalf("sell store asked in minutes %v, want it offered from the start", sells)
		}
		if last := sells[len(sells)-1]; last >= 31 {
			t.Fatalf("sell store asked in minute %d, want none once the product aged (30 minutes)", last)
		}
	})
	t.Run("a customer asks for it", func(t *testing.T) {
		s := storeGearBookEnters(t, storeGearBook(), storeCrystalDPrice, func(c *botclient.BrainConfig) {
			noBuy(30 * time.Minute)(c)
			c.Market.DemandPays(handCustomer, botclient.CraftWeapon, 600000)
		}, own)
		crystallized, sells := s.storeCrystallizes(80*time.Minute, own.ObjectID)
		if len(crystallized) != 0 || len(sells) == 0 || sells[len(sells)-1] < 70 {
			t.Fatalf("crystallized %v, sell store asked in minutes %v, want the product a customer asks for offered to the end and never crystallized", crystallized, sells)
		}
	})
	t.Run("worn, it ages from the day it is carried", func(t *testing.T) {
		worn := own
		worn.Equipped = true
		s := storeGearBookEnters(t, storeGearBook(), storeCrystalDPrice, noBuy(30*time.Minute), worn)
		if crystallized, _ := s.storeCrystallizes(40*time.Minute, own.ObjectID); len(crystallized) != 0 {
			t.Fatalf("crystallized %v while worn", crystallized)
		}
		carried := own
		s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: carried}}})
		if crystallized, _ := s.storeCrystallizes(40*time.Minute, own.ObjectID); len(crystallized) != 0 {
			t.Fatalf("crystallized %v within ProductAge of being taken off", crystallized)
		}
		if crystallized, sells := s.storeCrystallizes(60*time.Minute, own.ObjectID); !slices.Equal(crystallized, []int32{own.ObjectID}) {
			t.Fatalf("sell store asked in minutes %v, crystallized %v, want the piece once it aged carried", sells, crystallized)
		}
	})
	t.Run("no age", func(t *testing.T) {
		s := storeGearBookEnters(t, storeGearBook(), storeCrystalDPrice, noBuy(0), own)
		crystallized, sells := s.storeCrystallizes(150*time.Minute, own.ObjectID)
		if len(crystallized) != 0 || len(sells) == 0 || sells[len(sells)-1] < 140 {
			t.Fatalf("crystallized %v, sell store asked in minutes %v, want the product offered to the end and never crystallized", crystallized, sells)
		}
	})
}

// Features: store, workshop.
//
// The sell store lists the crystals the workshop carries past what its
// learned targets' chains take of them: Crystal D less the one the sword
// takes, Crystal C whole, the more valuable first, each at the product
// markup of its reference price. A workshop holding no more Crystal D than
// the chain takes opens no sell store.
func TestSpecStoreSellsCrystals(t *testing.T) {
	ask := botwire.EncodeRequestPrivateStoreManageSell()
	crystals := func(d int32) []botclient.Item {
		return []botclient.Item{
			{ObjectID: 700, TemplateID: botclient.CraftCrystals, Count: d, SubCategory: 5},
			{ObjectID: 701, TemplateID: botclient.StoreCrystalC, Count: 5, SubCategory: 5},
		}
	}
	t.Run("past the chain", func(t *testing.T) {
		s := storeGearEnters(t, storeCrystalDPrice, nil, crystals(10)...)
		s.storeExpects(time.Minute, "manage window", ask)
		s.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Candidates: []botclient.StoreItem{
			{ObjectID: 700, TemplateID: botclient.CraftCrystals, Count: 10, Type2: 5, Price: storeCrystalDPrice, ReferencePrice: storeCrystalDPrice},
			{ObjectID: 701, TemplateID: botclient.StoreCrystalC, Count: 5, Type2: 5, Price: 3000, ReferencePrice: 3000},
		}})
		s.storeExpects(30*time.Second, "list", storeList(
			botwire.StoreRow{Object: 701, Count: 5, Price: 3000}, botwire.StoreRow{Object: 700, Count: 9, Price: storeCrystalDPrice},
		))
	})
	t.Run("the warehouse holds the chain's crystal", func(t *testing.T) {
		s := storeGearLooks(t, []botclient.WarehouseItem{{ObjectID: 9700, TemplateID: botclient.CraftCrystals, Count: 1}}, crystals(10)...)
		s.storeExpects(10*time.Minute, "manage window", ask)
		s.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Candidates: []botclient.StoreItem{
			{ObjectID: 700, TemplateID: botclient.CraftCrystals, Count: 10, Type2: 5, Price: storeCrystalDPrice, ReferencePrice: storeCrystalDPrice},
			{ObjectID: 701, TemplateID: botclient.StoreCrystalC, Count: 5, Type2: 5, Price: 3000, ReferencePrice: 3000},
		}})
		s.storeExpects(30*time.Second, "list", storeList(
			botwire.StoreRow{Object: 701, Count: 5, Price: 3000}, botwire.StoreRow{Object: 700, Count: 10, Price: storeCrystalDPrice},
		))
	})
	t.Run("only what the chain takes", func(t *testing.T) {
		s := storeGearEnters(t, storeCrystalDPrice, nil, crystals(1)[0])
		if _, asked := storeWrote(s.raw(5*time.Minute), ask); asked {
			t.Fatal("the workshop asked for a sell store's manage window with no crystal to spare")
		}
	})
}

// storeValuables is a merchant of valuablesConfig whose sword the round
// released: the default policy with one round, the store's markup fixed.
// It is played through the look and the round's lines, at its first
// decision to open a store.
func storeValuables(t *testing.T, edit func(*botclient.BrainConfig)) *valuablesSpec {
	t.Helper()
	cfg, reg := valuablesConfig(t)
	cfg.Persona.Valuables.MaxRounds = 1
	cfg.Persona.Store.MinMarkup, cfg.Persona.Store.MaxMarkup = storeMarkup, storeMarkup
	cfg.Persona.Store.Retry = storeRetry
	if edit != nil {
		edit(&cfg)
	}
	v := enterValuables(t, cfg, reg)
	v.looks()
	v.valuablesLines(8 * time.Minute)
	if s := v.snap(); s.ValuablesReleased != 1 {
		t.Fatalf("released %d, want the sword released", s.ValuablesReleased)
	}
	return v
}

// Features: store, valuables.
//
// A merchant whose valuables round released its sword opens its sell store
// for it: the manage window by rule store, and a list of the sword at its
// floor price (the greater of FloorPct of its reference price and the
// store's price of it). With the sword open in the store, a whisper that names
// it is answered with its price in the store.
func TestSpecStoreValuables(t *testing.T) {
	v := storeValuables(t, nil)
	floor := botclient.ValuableFloorPrice(botclient.DefaultValuablePolicy(), storeMarkup)
	v.storeExpects(5*time.Minute, "manage window", storeManage)
	v.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Candidates: []botclient.StoreItem{
		{ObjectID: valuablesSword, TemplateID: botclient.ValuableSword, Count: 1, Price: 136000, ReferencePrice: 136000},
	}})
	v.storeExpects(30*time.Second, "list", storeList(botwire.StoreRow{Object: valuablesSword, Count: 1, Price: int32(floor)}))
	self := me(0, 20, 0)
	self.StoreType = 1
	v.feed(self, botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
	v.played(5 * time.Second)
	v.whispers(valuablesBuyer, "buyer", "sword of watershadow?")
	v.wantReply(30*time.Second, "buyer", "Sword of Watershadow in my store "+botclient.ValuablePriceText(floor))
}

// Features: store, valuables.
//
// A whisper that names the sword, between the list going out and the server
// showing the store open, is answered "not now": the store lists it only once
// it is open.
func TestSpecStoreValuablesNotYetOpen(t *testing.T) {
	// The reply comes a second after the whisper, inside the five seconds the
	// store waits for the server to show it open.
	v := storeValuables(t, func(c *botclient.BrainConfig) {
		c.Persona.Chat.DelayMin, c.Persona.Chat.DelayMax = time.Second, time.Second
	})
	v.storeExpects(5*time.Minute, "manage window", storeManage)
	v.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Candidates: []botclient.StoreItem{
		{ObjectID: valuablesSword, TemplateID: botclient.ValuableSword, Count: 1, Price: 136000, ReferencePrice: 136000},
	}})
	floor := botclient.ValuableFloorPrice(botclient.DefaultValuablePolicy(), storeMarkup)
	v.storeExpects(30*time.Second, "list", storeList(botwire.StoreRow{Object: valuablesSword, Count: 1, Price: int32(floor)}))
	v.whispers(valuablesBuyer, "buyer", "sword of watershadow?")
	v.wantReply(30*time.Second, "buyer", "Sword of Watershadow not now, wts again soon")
}

// Features: store, valuables.
//
// The sword sold in the store is counted a store sale of valuables when the
// store closes, and leaves the ledger; a store that closes with the sword
// unsold counts none and leaves it released, to be listed again.
func TestSpecStoreValuablesSold(t *testing.T) {
	floor := botclient.ValuableFloorPrice(botclient.DefaultValuablePolicy(), storeMarkup)
	opens := func(t *testing.T) *valuablesSpec {
		t.Helper()
		v := storeValuables(t, nil)
		v.storeExpects(5*time.Minute, "manage window", storeManage)
		v.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Candidates: []botclient.StoreItem{
			{ObjectID: valuablesSword, TemplateID: botclient.ValuableSword, Count: 1, Price: 136000, ReferencePrice: 136000},
		}})
		v.storeExpects(30*time.Second, "list", storeList(botwire.StoreRow{Object: valuablesSword, Count: 1, Price: int32(floor)}))
		open := me(0, 20, 0)
		open.StoreType = 1
		v.feed(open, botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
		v.played(5 * time.Second)
		return v
	}
	closes := func(v *valuablesSpec) {
		v.feed(me(0, 20, 0), botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
		v.played(10 * time.Second)
	}
	t.Run("sold", func(t *testing.T) {
		v := opens(t)
		v.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
			{State: botclient.ItemModified, Item: adena(int32(100000 + floor))},
			{State: botclient.ItemRemoved, Item: valuablesSwordOf(valuablesSword)},
		}})
		closes(v)
		if got := v.snap().ValuablesSold[botmetrics.ViaStore]; got != 1 {
			t.Fatalf("%d store sales of valuables, want 1", got)
		}
		if got := v.ledger(); len(got) != 0 {
			t.Fatalf("ledger %+v, want the sold sword out of it", got)
		}
	})
	t.Run("unsold", func(t *testing.T) {
		v := opens(t)
		closes(v)
		if got := v.snap().ValuablesSold[botmetrics.ViaStore]; got != 0 {
			t.Fatalf("%d store sales of valuables, want none", got)
		}
		if got := v.ledger(); len(got) != 1 || !got[0].Released {
			t.Fatalf("ledger %+v, want the sword still released", got)
		}
	})
}

// Features: store, valuables.
//
// A merchant holds the sword back from its store until a round released it:
// past the hold a pending round puts on the store (StoreHold), the store opens
// for no valuable that is not released.
func TestSpecStoreValuablesUnreleased(t *testing.T) {
	cfg, reg := valuablesConfig(t)
	cfg.Persona.Store.Retry = storeRetry
	v := enterValuables(t, cfg, reg)
	v.looks()
	if _, asked := storeWrote(v.played(20*time.Minute), storeManage); asked {
		t.Fatal("the merchant asked for its sell store's manage window with its sword unreleased")
	}
}

// Features: store, valuables.
//
// A valuables budget under the sword's floor price still lists the unit, at
// that price: the row's units are the budget's left rounded up to whole
// units.
func TestSpecStoreValuablesBudget(t *testing.T) {
	v := storeValuables(t, func(c *botclient.BrainConfig) { c.Persona.Valuables.Budget = 1 })
	floor := botclient.ValuableFloorPrice(botclient.DefaultValuablePolicy(), storeMarkup)
	v.storeExpects(5*time.Minute, "manage window", storeManage)
	v.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Candidates: []botclient.StoreItem{
		{ObjectID: valuablesSword, TemplateID: botclient.ValuableSword, Count: 1, Price: 136000, ReferencePrice: 136000},
	}})
	v.storeExpects(30*time.Second, "list", storeList(botwire.StoreRow{Object: valuablesSword, Count: 1, Price: int32(floor)}))
}

// storeValuablesOpen plays v from its manage window through the list of its
// sword to the store open, and returns the floor price listed.
func storeValuablesOpen(v *valuablesSpec) int64 {
	v.t.Helper()
	floor := botclient.ValuableFloorPrice(botclient.DefaultValuablePolicy(), storeMarkup)
	v.storeExpects(5*time.Minute, "manage window", storeManage)
	v.feed(botclient.PrivateStoreManageListSell{OwnerID: selfID, Candidates: []botclient.StoreItem{
		{ObjectID: valuablesSword, TemplateID: botclient.ValuableSword, Count: 1, Price: 136000, ReferencePrice: 136000},
	}})
	v.storeExpects(30*time.Second, "list", storeList(botwire.StoreRow{Object: valuablesSword, Count: 1, Price: int32(floor)}))
	open := me(0, 20, 0)
	open.StoreType = 1
	v.feed(open, botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
	v.played(5 * time.Second)
	return floor
}

// storeValuablesSells has the open store sell the sword for floor and close,
// and the server give the merchant gained, as the sale of a valuable does.
func storeValuablesSells(v *valuablesSpec, floor int64, gained ...botclient.ItemChange) {
	v.t.Helper()
	v.feed(botclient.InventoryUpdate{Changes: append([]botclient.ItemChange{
		{State: botclient.ItemModified, Item: adena(int32(100000 + floor))},
		{State: botclient.ItemRemoved, Item: valuablesSwordOf(valuablesSword)},
	}, gained...)})
	v.feed(me(0, 20, 0), botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitStanding})
	v.played(10 * time.Second)
}

// Features: store, valuables.
//
// What a sold valuable earned counts against the valuables budget: with a
// budget of 1 adena the sword's sale spends it, and a second sword the merchant
// then carries and the ledger would release is never listed.
func TestSpecStoreValuablesBudgetSpent(t *testing.T) {
	v := storeValuables(t, func(c *botclient.BrainConfig) { c.Persona.Valuables.Budget = 1 })
	floor := storeValuablesOpen(v)
	storeValuablesSells(v, floor, botclient.ItemChange{State: botclient.ItemAdded, Item: valuablesSwordOf(valuablesSword + 50)})
	if _, asked := storeWrote(v.played(30*time.Minute), storeManage); asked {
		t.Fatal("the merchant asked for its sell store's manage window with its valuables budget spent")
	}
}

// Features: store, valuables.
//
// What a sold valuable earned does not count against the loot's store budget:
// a merchant whose store budget is a fraction of the sword's price, which
// sold the sword, still opens its store for loot it carries after.
func TestSpecStoreValuablesLootBudget(t *testing.T) {
	v := storeValuables(t, func(c *botclient.BrainConfig) {
		c.Persona.Store.Budget = 1000
		c.Travel = botclient.FixtureRoundLoot()
	})
	floor := storeValuablesOpen(v)
	storeValuablesSells(v, floor, botclient.ItemChange{State: botclient.ItemAdded, Item: botclient.SessionStoreGoods()[1]})
	if _, asked := storeWrote(v.played(5*time.Minute), storeManage); !asked {
		t.Fatal("the merchant never asked for its sell store's manage window for its loot after the sword sold")
	}
}

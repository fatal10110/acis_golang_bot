package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The spellbook seller of the book specs: merchant 30094, whose list 29 sells
// the books.
const (
	bookSellerNPC  int32 = 30094
	bookSellerID   int32 = 0x20000042
	bookSellerList int32 = 29
)

// bookConfig is trainerConfig and shopConfig's stock, with the trainer's skill
// needing a spellbook the book seller sells.
func bookConfig(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := trainerConfig()
	shop := shopConfig(t)
	cfg.Persona.AutoShots, cfg.Persona.Shop = false, shop.Persona.Shop
	cfg.Nav = shop.Nav
	botclient.AddShops(cfg.Travel, nil, grocerBuyList,
		datapack.BuyList{ID: bookSellerList, NPCID: bookSellerNPC, Products: []datapack.Product{{ItemID: healBook, Price: 110}}})
	return cfg
}

var (
	bookSellerInSight = botclient.NPCInfo{ObjectID: bookSellerID, NPCID: bookSellerNPC, Pos: botclient.Point{X: 150}}
	// bookCost is the trainer's cost of the skill that needs the book.
	bookCost = botclient.AcquireSkillInfo{
		ID: botclient.SkillHeal, Level: 1, Cost: 160,
		Requirements: []botclient.SkillRequirement{{Type: botclient.SpellbookRequirement, ItemID: healBook, Count: 1}},
	}
	book = stack(300, healBook, 1)
)

// asksBookSkill is a stocked bot of cfg, with sight in view, that asked its
// trainer for the skills and was answered that the one it can pay needs a
// spellbook it lacks.
func asksBookSkill(t *testing.T, cfg botclient.BrainConfig, sight ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(append([]botclient.Event{me(botclient.ClassHumanMystic, 15, 200), carrying(adena(2000), potions(20), spirits(100)), trainerInSight}, sight...)...)
	s.selectsTrainer()
	s.talksToTrainer()
	s.feed(trainerPage)
	s.want(10*time.Second, "train", botwire.ClientRequestBypassToServer{Command: skillList})
	s.feed(trainerList)
	s.want(10*time.Second, "train", botwire.ClientSkillRequest{Op: opcode.GameClientRequestAcquireSkillInfo, ID: botclient.SkillHeal, Level: 1})
	s.feed(bookCost)
	return s
}

// boughtBook is a bot that bought the spellbook its trainer asked for from
// the seller in sight, and clicked the trainer again.
func boughtBook(t *testing.T) *spec {
	t.Helper()
	s := asksBookSkill(t, bookConfig(t), bookSellerInSight)
	click := botwire.ClientAction{ObjectID: bookSellerID}
	s.want(10*time.Second, "shop", click)
	s.feed(botclient.MyTargetSelected{ObjectID: bookSellerID})
	s.wantShop(5*time.Second, click)
	s.feed(merchantPage(bookSellerID, bookSellerList))
	s.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: buyLink(bookSellerID, bookSellerList)})
	s.feed(buyWindow(2000, bookSellerList, datapack.Product{ItemID: healBook, Price: 110}))
	s.wantShop(5*time.Second, buy(bookSellerList, botwire.BuyRow{Item: healBook, Count: 1}))
	s.feed(carrying(adena(1890), potions(20), spirits(100), book))
	s.want(10*time.Second, "train", botwire.ClientAction{ObjectID: trainerID})
	return s
}

// Features: shop, training.
//
// A skill whose spellbook the bot lacks is not asked for: the book is bought
// at a merchant selling it and the trainer visited again. The bought book is
// no junk while the bot carries it.
func TestSpecShopBuysSpellbook(t *testing.T) {
	s := boughtBook(t)
	// The trainer gone and junk carried: the sale leaves the book out.
	listed := append(junk(5), book)
	s.feed(botclient.DeleteObject{ObjectID: trainerID}, grocerInSight,
		carrying(append([]botclient.Item{adena(5000), potions(20), spirits(100)}, listed...)...))
	if n := s.visits(botclient.ShopRetry - time.Second); n != 0 {
		t.Fatalf("%d frames of the shop before shopRetry, want none", n)
	}
	s.sells(listed, junk(5))
}

// Features: shop, training.
//
// Once a learn used the bought spellbook, another the bot loots is junk.
func TestSpecShopSellsTheSpellbookAfterTheLearn(t *testing.T) {
	s := boughtBook(t)
	s.talksToTrainer()
	s.feed(trainerPage)
	s.want(10*time.Second, "train", botwire.ClientRequestBypassToServer{Command: skillList})
	s.feed(trainerList)
	s.want(10*time.Second, "train", botwire.ClientSkillRequest{Op: opcode.GameClientRequestAcquireSkillInfo, ID: botclient.SkillHeal, Level: 1})
	s.feed(bookCost)
	s.want(10*time.Second, "train", botwire.ClientSkillRequest{Op: opcode.GameClientRequestAcquireSkill, ID: botclient.SkillHeal, Level: 1})
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: book}}},
		botclient.DeleteObject{ObjectID: trainerID})
	listed := append(junk(5), book)
	s.feed(grocerInSight, carrying(append([]botclient.Item{adena(5000), potions(20), spirits(100)}, listed...)...))
	if n := s.visits(botclient.ShopRetry - time.Minute); n != 0 {
		t.Fatalf("%d frames of the shop before shopRetry, want none", n)
	}
	s.sells(listed, listed)
}

// sells is a visit of the grocer in sight to sell, of a window listing listed,
// up to the sale of sold.
func (s *spec) sells(listed, sold []botclient.Item) {
	s.t.Helper()
	click := botwire.ClientAction{ObjectID: grocerID}
	s.wantShop(2*time.Minute, click)
	s.feed(botclient.MyTargetSelected{ObjectID: grocerID})
	s.wantShop(5*time.Second, click)
	s.feed(merchantPage(grocerID, grocerList))
	s.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: sellLink(grocerID)})
	s.feed(sellWindow(listed...))
	s.wantShop(5*time.Second, sale(sold...))
}

// Features: shop, training.
//
// A spellbook the bot looted, or held until a learn used it, is junk like any
// other once nothing wants it.
func TestSpecShopSellsAnUnwantedSpellbook(t *testing.T) {
	cfg := bookConfig(t)
	listed := append(junk(5), book)
	s := newSpec(t, cfg)
	s.enter(me(botclient.ClassHumanMystic, 15, 0), carrying(append([]botclient.Item{adena(5000), potions(20), spirits(100)}, listed...)...), grocerInSight)
	s.sells(listed, listed)
}

// Features: shop, training.
//
// With no book bought, or no merchant of it known, a wanted book makes no
// visit; a book the bot carries already is learned with.
func TestSpecShopSpellbookNotBought(t *testing.T) {
	for _, tt := range []struct {
		name  string
		books bool
		sight []botclient.Event
	}{
		{name: "books not bought", sight: []botclient.Event{bookSellerInSight}},
		{name: "its seller out of reach", books: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := bookConfig(t)
			cfg.Persona.Shop.Books = tt.books
			s := asksBookSkill(t, cfg, tt.sight...)
			if n := s.visits(30 * time.Second); n != 0 {
				t.Fatalf("%d frames of the shop, want no visit", n)
			}
		})
	}
	t.Run("the book carried", func(t *testing.T) {
		s := newSpec(t, bookConfig(t))
		s.enter(me(botclient.ClassHumanMystic, 15, 200), carrying(adena(2000), potions(20), spirits(100), book), trainerInSight)
		s.selectsTrainer()
		s.talksToTrainer()
		s.feed(trainerPage)
		s.want(10*time.Second, "train", botwire.ClientRequestBypassToServer{Command: skillList})
		s.feed(trainerList)
		s.want(10*time.Second, "train", botwire.ClientSkillRequest{Op: opcode.GameClientRequestAcquireSkillInfo, ID: botclient.SkillHeal, Level: 1})
		s.feed(bookCost)
		s.want(10*time.Second, "train", botwire.ClientSkillRequest{Op: opcode.GameClientRequestAcquireSkill, ID: botclient.SkillHeal, Level: 1})
	})
}

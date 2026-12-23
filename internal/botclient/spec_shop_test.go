package botclient_test

// The shop errand (rule "shop", #1094): the bot walks to a merchant, sells
// its junk through the page's sell link and buys through its buylist links,
// one request per window the server opened. The server answers most refusals
// with nothing (network/merchant.go requestBuyItem, network/sell.go
// requestSellItem), so each part of a visit has a time to be answered in.

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Items of the shop specs (aCis_datapack/data/xml/items).
const (
	adenaItem    int32 = 57
	spiritshot   int32 = 2509
	animalSkin   int32 = 1867
	leatherShirt int32 = 1146
	shortSword   int32 = 2369
	healBook     int32 = 1152
	woodenArrow  int32 = 17
)

// The body parts of the worn and carried pieces (the items' body part mask).
const (
	rightHand int32 = 0x0080
	leftHand  int32 = 0x0100
	chest     int32 = 0x0400
	legs      int32 = 0x0800
	bothHands int32 = 0x4000
)

// The gear of the specs of which merchant a visit goes to: the templates the
// gear seam (AddGear) knows.
const (
	gearSword     int32 = 1 // a no-grade one-handed sword
	gearShirt     int32 = 1146
	gearPants     int32 = 1147
	longSword     int32 = 2
	leatherArmor  int32 = 22
	woodenGaiters int32 = 2386
	leatherHelmet int32 = 44
	plainBow      int32 = 14
)

// stack is count of template id, carried as the item obj.
func stack(obj, id, count int32) botclient.Item {
	return botclient.Item{ObjectID: obj, TemplateID: id, Count: count, SubCategory: 5}
}

func adena(n int32) botclient.Item   { return stack(100, adenaItem, n) }
func potions(n int32) botclient.Item { return stack(101, botclient.LesserPotion, n) }
func spirits(n int32) botclient.Item { return stack(106, spiritshot, n) }

var (
	// sword is worn: the weapon the shots charge.
	sword = botclient.Item{ObjectID: 104, TemplateID: shortSword, Count: 1, Equipped: true, BodySlot: rightHand}
	skins = stack(102, animalSkin, 10)
)

// junk is n stacks of one item nobody keeps, each its own template from the
// animal skin on.
func junk(n int) []botclient.Item {
	var out []botclient.Item
	for i := range n {
		out = append(out, stack(200+int32(i), animalSkin+int32(i), 1))
	}
	return out
}

// carrying is the item list of a bot with its sword, plus items.
func carrying(items ...botclient.Item) botclient.ItemList {
	return botclient.ItemList{Items: append([]botclient.Item{sword}, items...)}
}

// sellWindow is the sell window listing items, and sale the rows that sell
// them whole.
func sellWindow(items ...botclient.Item) botclient.SellList {
	l := botclient.SellList{Money: 5000}
	for _, it := range items {
		l.Items = append(l.Items, botclient.ShopItem{Category: 5, ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: it.Count, SubCategory: 5, Price: 5})
	}
	return l
}

func sale(items ...botclient.Item) botwire.ClientRequestSellItem {
	var p botwire.ClientRequestSellItem
	for _, it := range items {
		p.Rows = append(p.Rows, botwire.SellRow{Object: it.ObjectID, Item: it.TemplateID, Count: it.Count})
	}
	return p
}

// buyWindow is the buy window of buylist list with what it sells.
func buyWindow(money int64, list int32, products ...datapack.Product) botclient.BuyList {
	l := botclient.BuyList{Money: int32(money), ListID: list}
	for _, p := range products {
		l.Items = append(l.Items, botclient.ShopItem{Category: 5, ObjectID: p.ItemID, TemplateID: p.ItemID, SubCategory: 5, Price: p.Price})
	}
	return l
}

func buy(list int32, rows ...botwire.BuyRow) botwire.ClientRequestBuyItem {
	return botwire.ClientRequestBuyItem{ListID: list, Rows: rows}
}

var potionWindow = buyWindow(5000, grocerList, datapack.Product{ItemID: 1060, Price: 103})

// shops is the shop's next frame. What the bot writes between under no rule
// (its position reports) or under another is passed over.
func (s *spec) shops(within time.Duration) botwire.ClientPacket {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		if rule, p := s.next(deadline.Sub(s.now)); rule == "shop" {
			return p
		}
	}
}

// wantShop fails the spec unless the shop's next frame, within the bound, is
// want.
func (s *spec) wantShop(within time.Duration, want botwire.ClientPacket) {
	s.t.Helper()
	if got := s.shops(within); !reflect.DeepEqual(got, want) {
		s.t.Fatalf("next frame of the shop = %#v, want %#v", got, want)
	}
}

// holds plays s on for d and fails the spec unless rule keeps deciding and
// writes nothing: the hold of a turn while an answer is awaited.
func (s *spec) holds(rule string, d time.Duration) {
	s.t.Helper()
	if len(s.sent) > 0 {
		s.t.Fatalf("holds: %d frames not read", len(s.sent))
	}
	deadline, decided := s.now.Add(d), false
	for due := s.d.Due(); !due.IsZero() && !due.After(deadline); due = s.d.Due() {
		s.now = due
		got, err := s.d.Wake(due)
		if err != nil {
			s.t.Fatalf("wake: %v", err)
		}
		for _, f := range s.d.Sent() {
			if f.Rule != "" {
				s.t.Fatalf("frame %x of rule %q while %q holds", f.Frame, f.Rule, rule)
			}
		}
		if got != "" && got != rule {
			s.t.Fatalf("decision = rule %q, want %q holding", got, rule)
		}
		decided = decided || got == rule
	}
	if !decided {
		s.t.Fatalf("rule %q never held within %s", rule, d)
	}
}

// visits counts the frames of the shop rule in the next d.
func (s *spec) visits(d time.Duration) int {
	s.t.Helper()
	return s.rulesFor(d)["shop"]
}

// placed puts the bot at at, as the server does when it moved there.
func placed(at botclient.Point) botclient.MoveToLocation {
	return botclient.MoveToLocation{ObjectID: selfID, Origin: at, Dest: at}
}

// walks is the next walk segment of the shop.
func (s *spec) walks(within time.Duration) botwire.ClientMoveBackwardToLocation {
	s.t.Helper()
	p := s.shops(within)
	walk, ok := p.(botwire.ClientMoveBackwardToLocation)
	if !ok {
		s.t.Fatalf("next frame of the shop = %#v, want a walk", p)
	}
	return walk
}

// Features: shop.
//
// A visit from the grocer's spawn to its end: the walk, the two clicks, the
// sale of the junk the window lists, the purchase the adena pays for.
func TestSpecShopVisit(t *testing.T) {
	quest := botclient.Item{ObjectID: 103, TemplateID: 1000, Count: 1, SubCategory: 3}
	shirt := botclient.Item{ObjectID: 105, TemplateID: leatherShirt, Count: 1, SubCategory: 1}
	s := newSpec(t, shopConfig(t))
	s.enter(me(botclient.ClassHumanMystic, 15, 0), carrying(adena(5000), potions(2), skins, quest, shirt))
	s.walks(5 * time.Second)
	near := botclient.Point{X: 4800}
	s.feed(placed(near), botclient.NPCInfo{ObjectID: grocerID, NPCID: grocerNPC, Pos: grocerSpawn})
	click := botwire.ClientAction{ObjectID: grocerID, Origin: botwire.Point(near)}
	s.wantShop(5*time.Second, click)
	s.feed(botclient.MyTargetSelected{ObjectID: grocerID})
	s.wantShop(5*time.Second, click)
	s.holds("shop", 3*time.Second) // for the page
	page := merchantPage(grocerID, grocerList)
	s.feed(page)
	s.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: sellLink(grocerID)})
	s.holds("shop", 3*time.Second) // for the window
	// The quest item and the worn sword are never offered; the window leaves
	// the shirt out and lists the potions, which the bot keeps.
	s.feed(sellWindow(skins, potions(2)))
	s.wantShop(5*time.Second, sale(skins))
	s.holds("shop", 3*time.Second) // for the sale
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemModified, Item: adena(5050)}, {State: botclient.ItemRemoved, Item: skins},
	}}, botclient.NpcHtmlMessage{ObjectID: grocerID, HTML: `<html><body>Thank you.</body></html>`})
	s.wantShop(5*time.Second, click) // the sold page has no links: talk again
	s.feed(page)
	s.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: buyLink(grocerID, grocerList)})
	// 4050 adena past the 1000 kept: 18 potions (1854), then 129 spiritshots
	// of the 200 wanted. No soulshots for a mystic.
	s.feed(buyWindow(5050, grocerList, grocerBuyList.Products...))
	s.wantShop(5*time.Second, buy(grocerList, botwire.BuyRow{Item: botclient.LesserPotion, Count: 18}, botwire.BuyRow{Item: spiritshot, Count: 129}))
	s.holds("shop", 3*time.Second) // for the purchase
	s.feed(carrying(adena(1003), potions(20), spirits(129), quest, shirt))
	if n := s.visits(time.Second); n != 0 {
		t.Fatalf("%d frames of the shop after the purchase, want the visit over", n)
	}
	// Potions low again at once: the next visit is shopRetry after the end,
	// to the same grocer, and offers the shirt the window left out no more.
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: potions(0)}, {State: botclient.ItemModified, Item: adena(5000)}}})
	if n := s.visits(botclient.ShopRetry - 3*time.Second); n != 0 {
		t.Fatalf("%d frames of the shop before shopRetry, want none", n)
	}
	s.wantShop(10*time.Second, click) // the grocer still selected: the talk
	s.feed(page)
	s.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: buyLink(grocerID, grocerList)})
}

// Features: shop.
//
// When a visit starts: what is low, what the adena pays, what is junk, how
// full the bag is and where a merchant is.
func TestSpecShopDue(t *testing.T) { shopDue(t, false) }

// Features: shop, supplytrip.
//
// When a visit starts for the load: the half-speed band and the load past
// ReturnLoad with enough to shed send the bot home to shed it, which the supply
// trip decides (loadSendsHome), so a visit sells the junk under SellAt then. The
// rows of TestSpecShopDue the supply trip's answer decides.
func TestSpecShopDueLoad(t *testing.T) { shopDue(t, true) }

// shopDue plays the rows of the visit's due table that the supply trip decides
// (load) or that it does not.
func shopDue(t *testing.T, trip bool) {
	const (
		none = iota
		walk
		click
	)
	stocked := []botclient.Item{adena(5000), potions(20), spirits(100)}
	with := func(items []botclient.Item, more ...botclient.Item) []botclient.Item {
		return append(append([]botclient.Item(nil), items...), more...)
	}
	// loaded carries load of a 100000 limit, the skin weighing weight.
	loaded := func(load, weight int32) (func(*botclient.UserInfo), func(*botclient.BrainConfig)) {
		return func(u *botclient.UserInfo) { u.Load, u.MaxLoad = load, 100000 },
			func(cfg *botclient.BrainConfig) {
				botclient.SetWeights(cfg.Travel, map[int32]int32{animalSkin: weight})
			}
	}
	// limit is the inventory limit free slots past the items carried.
	limit := func(free int32) func(*botclient.UserInfo) {
		return func(u *botclient.UserInfo) { u.InvLimit = int32(len(stocked)) + 2 + free }
	}
	type row struct {
		name  string
		items []botclient.Item
		self  func(*botclient.UserInfo)
		cfg   func(*botclient.BrainConfig)
		sight []botclient.Event
		want  int
		// load marks a row the supply trip's loadSendsHome decides.
		load bool
	}
	beside := func(npcID int32) []botclient.Event {
		return []botclient.Event{botclient.NPCInfo{ObjectID: grocerID, NPCID: npcID, Pos: botclient.Point{X: 200}}}
	}
	noReach := func(cfg *botclient.BrainConfig) { cfg.Persona.Shop.Reach = 0 }
	load := func(name string, l, weight int32, want int) row {
		self, cfg := loaded(l, weight)
		return row{name: name, items: with(stocked, junk(1)...), self: self, cfg: cfg, want: want, load: true}
	}
	rows := []row{
		{name: "stocked", items: stocked},
		{name: "potions low", items: []botclient.Item{adena(5000), potions(4), spirits(100)}, want: walk},
		{name: "potions at the minimum", items: []botclient.Item{adena(5000), potions(5), spirits(100)}},
		{name: "spiritshots low", items: []botclient.Item{adena(5000), potions(20), spirits(49)}, want: walk},
		{name: "a fighter wants soulshots", items: stocked, self: func(u *botclient.UserInfo) { u.BaseClass, u.ClassID = 0, 0 }, want: walk},
		{name: "adena all kept", items: []botclient.Item{adena(1000), potions(0), spirits(0)}},
		{name: "adena all kept, junk to sell", items: with([]botclient.Item{adena(1000), potions(0), spirits(100)}, junk(1)...), want: walk},
		{name: "junk at SellAt", items: with(stocked, junk(5)...), want: walk},
		{name: "junk under SellAt", items: with(stocked, junk(4)...)},
		{name: "junk under SellAt, the bag near its slot limit", items: with(stocked, junk(1)...), self: limit(botclient.BagNear), want: walk},
		{name: "junk under SellAt, the bag short of it", items: with(stocked, junk(1)...), self: limit(botclient.BagNear + 1)},
		{name: "no junk, the bag full", items: stocked, self: func(u *botclient.UserInfo) { u.InvLimit = int32(len(stocked)) + 1 }},
		load("junk under SellAt, the load in the half-speed band", 67000, 10, walk),
		load("junk under SellAt, past ReturnLoad with enough to shed", 62000, 10000, walk),
		load("junk under SellAt, past ReturnLoad with too little to shed", 62000, 10, none),
		load("junk under SellAt, the load under ReturnLoad", 59000, 10000, none),
		{
			name: "junk at SellAt, a want no merchant sells", items: with(stocked, junk(5)...), want: walk,
			cfg: func(cfg *botclient.BrainConfig) {
				cfg.Persona.Shop.Restock = append(cfg.Persona.Shop.Restock, botclient.Restock{Item: 9999, Min: 1, Max: 1})
			},
		},
		{name: "never sells", items: with(stocked, junk(5)...), cfg: func(cfg *botclient.BrainConfig) { cfg.Persona.Shop.SellAt = 0 }},
		{name: "the spawn beyond reach", items: []botclient.Item{adena(5000)}, cfg: func(cfg *botclient.BrainConfig) { cfg.Persona.Shop.Reach = 4999 }},
		{name: "no travel map", items: []botclient.Item{adena(5000)}, cfg: func(cfg *botclient.BrainConfig) { cfg.Travel = nil }},
		{name: "a merchant in sight beyond reach", items: []botclient.Item{adena(5000)}, cfg: noReach, sight: beside(grocerNPC), want: click},
		{name: "another NPC in sight", items: []botclient.Item{adena(5000)}, cfg: noReach, sight: beside(30005)},
		{name: "in combat", items: []botclient.Item{adena(5000)}, sight: []botclient.Event{botclient.AutoAttackStart{ObjectID: selfID}}},
	}
	for _, tt := range rows {
		if tt.load != trip {
			continue
		}
		t.Run(tt.name, func(t *testing.T) {
			cfg := shopConfig(t)
			if tt.cfg != nil {
				tt.cfg(&cfg)
			}
			self := me(botclient.ClassHumanMystic, 15, 0)
			if tt.self != nil {
				tt.self(&self)
			}
			s := newSpec(t, cfg)
			s.enter(append([]botclient.Event{self, carrying(tt.items...)}, tt.sight...)...)
			switch tt.want {
			case walk:
				s.walks(5 * time.Second)
			case click:
				s.wantShop(5*time.Second, botwire.ClientAction{ObjectID: grocerID})
			default:
				if n := s.visits(10 * time.Second); n != 0 {
					t.Fatalf("%d frames of the shop, want no visit", n)
				}
			}
		})
	}
}

// Features: shop.
//
// A part of a visit the server leaves unanswered, or the merchant does not
// offer, is not tried again before shopRetry; a merchant whose page has none
// of the links needed is left alone for longer.
func TestSpecShopGivesUp(t *testing.T) {
	low := []botclient.Item{adena(5000), potions(0), spirits(100)}
	junked := append([]botclient.Item{adena(5000), potions(20), spirits(100)}, junk(5)...)
	sell := botwire.ClientRequestBypassToServer{Command: sellLink(grocerID)}
	buyPage := botwire.ClientRequestBypassToServer{Command: buyLink(grocerID, grocerList)}
	click := botwire.ClientAction{ObjectID: grocerID}
	potionBuy := buy(grocerList, botwire.BuyRow{Item: botclient.LesserPotion, Count: 20})
	for _, tt := range []struct {
		name  string
		items []botclient.Item
		// play takes s from the merchant's page to the step left unanswered.
		play func(s *spec)
		// again is how long after the step the next visit may click the
		// grocer; 0 for never.
		again time.Duration
	}{
		{
			name: "the sell window never opens", items: junked,
			play:  func(s *spec) { s.wantShop(5*time.Second, sell) },
			again: botclient.ShopReplyTimeout + botclient.ShopRetry,
		},
		{
			name: "the sale is not answered", items: junked,
			play: func(s *spec) {
				s.wantShop(5*time.Second, sell)
				s.feed(sellWindow(junk(5)...))
				s.wantShop(5*time.Second, sale(junk(5)...))
			},
			again: botclient.ShopReplyTimeout + botclient.ShopRetry,
		},
		{
			name: "the sale is not answered, then the buy list is not either", items: append([]botclient.Item{adena(5000), potions(0), spirits(100)}, junk(5)...),
			play: func(s *spec) {
				s.wantShop(5*time.Second, sell)
				s.feed(sellWindow(junk(5)...))
				s.wantShop(5*time.Second, sale(junk(5)...))
				s.holds("shop", botclient.ShopReplyTimeout-time.Second)
				s.wantShop(5*time.Second, click) // the sale given up: the buy list
				s.feed(merchantPage(grocerID, grocerList))
				s.wantShop(5*time.Second, buyPage)
			},
			again: botclient.ShopReplyTimeout + botclient.ShopRetry,
		},
		{
			name: "the purchase is not answered", items: low,
			play: func(s *spec) {
				s.wantShop(5*time.Second, buyPage)
				s.feed(potionWindow)
				s.wantShop(5*time.Second, potionBuy)
			},
			again: botclient.ShopReplyTimeout + botclient.ShopRetry,
		},
		{
			name: "the buy window never opens", items: low,
			play: func(s *spec) {
				s.wantShop(5*time.Second, buyPage)
				s.feed(botclient.BuyList{ListID: 15}) // another list's window changes nothing
				s.holds("shop", 3*time.Second)
			},
			again: botclient.ShopReplyTimeout - 3*time.Second + botclient.ShopRetry,
		},
		{
			name: "nothing sellable", items: junked,
			play: func(s *spec) {
				s.wantShop(5*time.Second, sell)
				// The -empty page: the junk is unsellable, and makes no visit.
				s.feed(botclient.NpcHtmlMessage{ObjectID: grocerID, HTML: "<html><body>Nothing to buy.</body></html>"})
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := atMerchantPage(t, shopConfig(t), carrying(tt.items...))
			tt.play(s)
			if tt.again == 0 {
				if n := s.visits(botclient.ShopRetry + time.Minute); n != 0 {
					t.Fatalf("%d frames of the shop, want no more", n)
				}
				return
			}
			if n := s.visits(tt.again - 2*time.Second); n != 0 {
				t.Fatalf("%d frames of the shop before shopRetry, want none", n)
			}
			s.wantShop(10*time.Second, click)
		})
	}

	t.Run("the page without the links", func(t *testing.T) {
		s := newSpec(t, shopConfig(t))
		s.meetsMerchant(carrying(low...))
		s.selectsMerchant()
		s.talksToMerchant()
		s.feed(merchantPage(grocerID, 15))
		if n := s.visits(botclient.VisitShunFor - 2*time.Second); n != 0 {
			t.Fatalf("%d frames of the shop while the grocer is left alone, want none", n)
		}
		s.wantShop(10*time.Second, click)
	})
	t.Run("the grocer not at its spawn", func(t *testing.T) {
		s := newSpec(t, shopConfig(t))
		s.enter(me(botclient.ClassHumanMystic, 15, 0), carrying(low...))
		s.walks(5 * time.Second)
		s.feed(placed(botclient.Point{X: 4800}))
		if n := s.visits(10 * time.Second); n != 0 {
			t.Fatalf("%d frames of the shop at an empty spawn, want the visit over", n)
		}
		s.feed(placed(botclient.Point{}))
		if n := s.visits(botclient.VisitShunFor - time.Minute); n != 0 {
			t.Fatalf("%d frames of the shop while the grocer is left alone, want none", n)
		}
		s.walks(2 * time.Minute)
	})
}

// Features: shop.
//
// What the persona's keep hook keeps (Persona.Holds) is no junk: it is not
// sold, and alone makes no visit.
func TestSpecShopKeepsWhatItsHookKeeps(t *testing.T) {
	cfg := shopConfig(t)
	cfg.Persona.Holds = func(_ *botclient.World, it botclient.Item) botclient.Hold {
		return botclient.Hold{Keep: it.TemplateID == animalSkin}
	}
	listed := junk(6)
	s := newSpec(t, cfg)
	s.enter(me(botclient.ClassHumanMystic, 15, 0), carrying(append([]botclient.Item{adena(5000), potions(20), spirits(100)}, listed...)...), grocerInSight)
	s.sells(listed, listed[1:])
}

// The merchants of the specs of which merchant a visit goes to.
const (
	armorerNPC int32 = 30001
	armorerID  int32 = 0x20000041
)

func armorer(at int32) botclient.NPCInfo {
	return botclient.NPCInfo{ObjectID: armorerID, NPCID: armorerNPC, Pos: botclient.Point{X: at}}
}

// Features: shop.
//
// A visit that leaves a want the bot affords and another merchant sells is
// followed at once by a visit to that merchant, and the merchant just
// visited is left alone for shopRetry (#441).
func TestSpecShopGoesOnForWantsSoldElsewhere(t *testing.T) {
	cfg := specConfig()
	cfg.Persona.AutoShots = false
	cfg.Persona.Shop.Restock = []botclient.Restock{{Item: botclient.LesserPotion, Min: 10000, Max: 10000}, {Item: woodenArrow, Min: 100, Max: 100}}
	cfg.Persona.Shop.KeepAdena = 19000
	cfg.Nav = botclient.FixtureNav(t)
	cfg.Travel = &botclient.TravelMap{}
	botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{armorerNPC: {{X: 300}}, grocerNPC: {grocerSpawn}},
		datapack.BuyList{ID: 13, NPCID: armorerNPC, Products: []datapack.Product{{ItemID: woodenArrow, Price: 2}}},
		datapack.BuyList{ID: grocerList, NPCID: grocerNPC, Products: []datapack.Product{{ItemID: botclient.LesserPotion, Price: 103}}})
	s := newSpec(t, cfg)
	s.enter(me(botclient.ClassHumanMystic, 15, 0), botclient.ItemList{Items: []botclient.Item{adena(39004), potions(993)}}, armorer(300))
	click := botwire.ClientAction{ObjectID: armorerID}
	s.wantShop(5*time.Second, click)
	s.feed(botclient.MyTargetSelected{ObjectID: armorerID})
	s.wantShop(5*time.Second, click)
	s.feed(merchantPage(armorerID, 13))
	s.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: buyLink(armorerID, 13)})
	s.feed(buyWindow(39004, 13, datapack.Product{ItemID: woodenArrow, Price: 2}))
	s.wantShop(5*time.Second, buy(13, botwire.BuyRow{Item: woodenArrow, Count: 100}))
	s.feed(botclient.ItemList{Items: []botclient.Item{adena(38804), potions(993), stack(107, woodenArrow, 100)}})
	s.walks(5 * time.Second) // to the grocer's spawn, for the potions

	// The GM's recall drops that visit, and the arrows are gone too: the
	// armorer in sight is still left alone.
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{}},
		botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: stack(107, woodenArrow, 100)}}},
		armorer(300))
	s.walks(10 * time.Second)
}

// Features: shop, gear.
//
// Which merchant a due visit goes to: the nearest that sells a want of the
// first tier wanted, the grocer's potions before a nearer armorer's gear
// (#441), else the nearest that sells any want.
func TestSpecShopPicksTheMerchantOfTheFirstWants(t *testing.T) {
	gear := func() *botclient.BrainConfig {
		cfg := shopConfig(t)
		cfg.Persona.Shop.Soulshots, cfg.Persona.Shop.Spiritshots = botclient.ShotStock{}, botclient.ShotStock{}
		cfg.Persona.Supply = botclient.SupplyPolicy{}
		cfg.Persona.Gear.Classes = append([]botclient.GearClass{{Classes: []int32{botclient.ClassHumanMystic}, Armor: "MAGIC"}}, cfg.Persona.Gear.Classes...)
		return &cfg
	}
	worn := func(obj, id, slot int32) botclient.Item {
		return botclient.Item{ObjectID: obj, TemplateID: id, Count: 1, Equipped: true, BodySlot: slot}
	}
	// A mystic in a short sword, a squire's shirt and pants.
	dressed := []botclient.Item{worn(201, gearSword, rightHand), worn(202, gearShirt, chest), worn(203, gearPants, legs), adena(300000)}
	const armorerList int32 = 1
	for _, tt := range []struct {
		name    string
		potions int32
		reach   int32
		npc     int32
		lists   int32
	}{
		{name: "supplies first", potions: 1, npc: grocerID, lists: grocerList},
		{name: "no supplies wanted", potions: 20, npc: armorerID, lists: armorerList},
		{name: "the grocer beyond reach", potions: 1, reach: 6000, npc: armorerID, lists: armorerList},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := gear()
			if tt.reach > 0 {
				cfg.Persona.Shop.Reach = tt.reach
			}
			cfg.Travel = &botclient.TravelMap{}
			botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{armorerNPC: {{X: 5000}}, grocerNPC: {{X: 8000}}},
				datapack.BuyList{ID: armorerList, NPCID: armorerNPC, Products: []datapack.Product{
					{ItemID: longSword, Price: 136000}, {ItemID: leatherArmor, Price: 2430}, {ItemID: woodenGaiters, Price: 4970}, {ItemID: leatherHelmet, Price: 10200},
				}},
				datapack.BuyList{ID: grocerList, NPCID: grocerNPC, Products: []datapack.Product{{ItemID: botclient.LesserPotion, Price: 103}}})
			botclient.AddGear(cfg.Travel)
			s := newSpec(t, *cfg)
			s.enter(me(botclient.ClassHumanMystic, 15, 0), botclient.ItemList{Items: append(dressed, potions(tt.potions))})
			s.walks(5 * time.Second)
			// Both merchants show up beside the bot: the one it went for is
			// the one it clicks, and whose list it asks.
			s.feed(placed(botclient.Point{}), grocerInSight, armorer(150))
			s.wantShop(5*time.Second, botwire.ClientAction{ObjectID: tt.npc})
			s.feed(botclient.MyTargetSelected{ObjectID: tt.npc})
			s.wantShop(5*time.Second, botwire.ClientAction{ObjectID: tt.npc})
			s.feed(merchantPage(tt.npc, armorerList, grocerList))
			s.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: buyLink(tt.npc, tt.lists)})
		})
	}
}

// Features: shop, gear.
//
// An archer carrying a bow it keeps off for want of arrows goes for the
// arrows first: to the grocer selling them, past a nearer armorer selling
// only gear (#370). With arrows carried, or the grocer out of reach, the
// armorer's gear is not held back.
func TestSpecShopBowArrowsFirst(t *testing.T) {
	const armorerList int32 = 2
	carriedBow := botclient.Item{ObjectID: 303, TemplateID: plainBow, Count: 1, BodySlot: bothHands}
	arrows := botclient.Item{ObjectID: 310, TemplateID: woodenArrow, Count: 500, BodySlot: leftHand}
	for _, tt := range []struct {
		name  string
		items []botclient.Item
		reach int32
		// sight puts the grocer in sight, behind the armorer.
		sight bool
		npc   int32 // 0: it walks to the grocer's spawn
	}{
		{name: "the grocer within reach", items: []botclient.Item{carriedBow, adena(30000)}},
		{name: "the grocer in sight", items: []botclient.Item{carriedBow, adena(30000)}, sight: true, npc: grocerID},
		{name: "arrows carried", items: []botclient.Item{carriedBow, arrows, adena(30000)}, sight: true, npc: armorerID},
		{name: "the grocer beyond reach", items: []botclient.Item{carriedBow, adena(30000)}, reach: 6000, npc: armorerID},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := shopConfig(t)
			cfg.Persona.Shop.Restock = nil
			cfg.Persona.Shop.Soulshots, cfg.Persona.Shop.Spiritshots = botclient.ShotStock{}, botclient.ShotStock{}
			cfg.Persona.Supply = botclient.SupplyPolicy{}
			if tt.reach > 0 {
				cfg.Persona.Shop.Reach = tt.reach
			}
			botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{armorerNPC: {{X: 100}}, grocerNPC: {{X: 7000}}},
				datapack.BuyList{ID: armorerList, NPCID: armorerNPC, Products: []datapack.Product{{ItemID: leatherArmor, Price: 2430}, {ItemID: woodenGaiters, Price: 4970}}},
				datapack.BuyList{ID: grocerList, NPCID: grocerNPC, Products: []datapack.Product{{ItemID: woodenArrow, Price: 2}}})
			botclient.AddGear(cfg.Travel)
			s := newSpec(t, cfg)
			const hawkeye int32 = 9
			burst := []botclient.Event{me(hawkeye, 15, 0), botclient.ItemList{Items: tt.items}, armorer(100)}
			if tt.sight {
				burst = append(burst, botclient.NPCInfo{ObjectID: grocerID, NPCID: grocerNPC, Pos: botclient.Point{X: 200}})
			}
			s.enter(burst...)
			if tt.npc == 0 {
				// A walk, past the armorer in sight: the grocer it is for
				// once he shows up.
				s.walks(5 * time.Second)
				s.feed(placed(botclient.Point{}), grocerInSight)
				s.wantShop(5*time.Second, botwire.ClientAction{ObjectID: grocerID})
				return
			}
			s.wantShop(5*time.Second, botwire.ClientAction{ObjectID: tt.npc})
		})
	}
}

// Features: shop.
//
// A loading-screen teleport drops the visit under way, through no fault of
// its merchant: the next visit, to a merchant near the landing, is due at
// once, and the merchant left behind is not left alone. A fast teleport
// corrects the position in place, and the visit goes on (#732).
func TestSpecShopTeleported(t *testing.T) {
	// The grocer is west of the wall of the split ground, the landing and
	// trader Poesia (30315, list 68) east of it.
	const poesiaNPC int32 = 30315
	poesia, landing := botclient.Point{X: 9400, Y: 1000}, botclient.Point{X: 9000, Y: 1000}
	nav, _, _ := botclient.FixtureGateTrip(t) // the split ground
	// heads follows the walk until it ends beside to.
	heads := func(s *spec, to botclient.Point) {
		s.t.Helper()
		s.walksTo(botwire.ClientMoveBackwardToLocation{}, func(end botclient.Point) bool {
			dx, dy := int64(end.X-to.X), int64(end.Y-to.Y)
			return dx*dx+dy*dy <= 300*300
		})
	}
	walking := func(t *testing.T) *spec {
		t.Helper()
		cfg := shopConfig(t)
		cfg.Nav = nav
		botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{grocerNPC: {grocerSpawn}, poesiaNPC: {poesia}},
			grocerBuyList, datapack.BuyList{ID: 68, NPCID: poesiaNPC, Products: []datapack.Product{{ItemID: botclient.LesserPotion, Price: 103}}})
		s := newSpec(t, cfg)
		s.enter(me(botclient.ClassHumanMystic, 15, 0), carrying(adena(5000), potions(2), skins))
		s.walks(5 * time.Second)
		return s
	}
	t.Run("recalled across the wall", func(t *testing.T) {
		s := walking(t)
		s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: landing})
		heads(s, poesia)
		// Recalled back: the grocer was not left alone.
		s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{}})
		heads(s, grocerSpawn)
	})
	t.Run("corrected in place", func(t *testing.T) {
		s := walking(t)
		s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: 100}, Fast: true})
		heads(s, grocerSpawn)
	})
}

// The shop's rows of the errand tables (spec_errands_test.go): the errand in
// each state a history here reaches.

// shopRowConfig is shopConfig on the fixture travel map, whose gatekeeper
// makes the origin a town.
func shopRowConfig(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := shopConfig(t)
	cfg.Travel = botclient.FixtureTravelMap()
	botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{grocerNPC: {grocerSpawn}}, grocerBuyList)
	return cfg
}

// shopRow is a visit of the grocer beside a bot carrying items, stopped by
// play.
func shopRow(name string, items []botclient.Item, play func(s *spec)) errandRow {
	return errandRow{
		name:   name,
		config: shopRowConfig,
		reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
			t.Helper()
			s := newSpec(t, cfg)
			s.meetsMerchant(leader, carrying(items...))
			play(s)
			return s
		},
	}
}

var (
	shopLow  = []botclient.Item{adena(5000), potions(0), spirits(100)}
	shopJunk = append([]botclient.Item{adena(5000), potions(20), spirits(100)}, junk(5)...)

	// The grocer is at his spawn, out of sight.
	shopWalking = errandRow{
		name:   "shop: walking to the grocer's spawn",
		config: shopRowConfig,
		reach: func(t *testing.T, cfg botclient.BrainConfig) *spec {
			t.Helper()
			s := newSpec(t, cfg)
			s.enter(me(botclient.ClassHumanMystic, 15, 0), leader, carrying(shopLow...))
			s.walks(5 * time.Second)
			return s
		},
	}
	shopSelecting = shopRow("shop: selecting the grocer", shopLow, (*spec).selectsMerchant)
	shopTalking   = shopRow("shop: awaiting his page", shopLow, func(s *spec) {
		s.selectsMerchant()
		s.talksToMerchant()
	})
	shopAsksSell = shopRow("shop: awaiting the sell window", shopJunk, (*spec).asksSellWindow)
	shopSelling  = shopRow("shop: awaiting the sale", shopJunk, func(s *spec) {
		s.asksSellWindow()
		s.feed(sellWindow(junk(5)...))
		s.wantShop(5*time.Second, sale(junk(5)...))
	})
	shopAsksBuy = shopRow("shop: awaiting the buy window", shopLow, (*spec).asksBuyWindow)
	shopBuying  = shopRow("shop: awaiting the purchase", shopLow, func(s *spec) {
		s.asksBuyWindow()
		s.feed(potionWindow)
		s.wantShop(5*time.Second, buy(grocerList, botwire.BuyRow{Item: botclient.LesserPotion, Count: 20}))
	})
)

func (s *spec) asksSellWindow() {
	s.t.Helper()
	s.selectsMerchant()
	s.talksToMerchant()
	s.feed(merchantPage(grocerID, grocerList))
	s.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: sellLink(grocerID)})
}

func (s *spec) asksBuyWindow() {
	s.t.Helper()
	s.selectsMerchant()
	s.talksToMerchant()
	s.feed(merchantPage(grocerID, grocerList))
	s.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: buyLink(grocerID, grocerList)})
}

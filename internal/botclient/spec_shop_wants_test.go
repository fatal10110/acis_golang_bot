package botclient_test

// What the shop buys and keeps, with the hunter plus supplies as the
// configuration (#1160): the budget the visit spends in tiers (supplies, then
// comfort), the Extra supplies, the reagents of the kit's skills, the arrows
// of the wielded bow and what the loadout never sells. The shop's visit is
// in spec_shop_test.go; here a visit is played up to the frame that buys.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Items and skills of the wants specs (aCis_datapack/data/xml).
const (
	wantsEscape   int32 = 736  // Scroll of Escape
	wantsAntidote int32 = 1831 // an Extra supply
	wantsOre      int32 = 3031 // Spirit Ore, the reagent of the Major Heals
	wantsRes      int32 = 737  // Scroll of Resurrection
	wantsBlessed  int32 = 3936 // Blessed Scroll of Resurrection

	wantsMajorHeal      int32 = 1401
	wantsMajorGroupHeal int32 = 1402
	wantsGreaterHeal    int32 = 1217
)

var (
	// wantsStock is what the grocer sells: potions at 100 and Scrolls of
	// Escape at 400 adena.
	wantsStock = []datapack.Product{{ItemID: botclient.LesserPotion, Price: 100}, {ItemID: wantsEscape, Price: 400}}
	// wantsUnspawned is a merchant with no spawn on the travel map, whose list
	// the bot knows only from the datapack.
	wantsUnspawned = datapack.BuyList{ID: 5720, NPCID: 31075}
)

// unspawnedInSight is the merchant of wantsUnspawned, in sight of the bot.
var unspawnedInSight = botclient.NPCInfo{ObjectID: 0x20000050, NPCID: 31075, Pos: botclient.Point{X: 200}}

// hunterSupplies is the configuration of the wants specs: the hunter's
// persona (the hunting core, the damage role) and the supplies part (the
// shop and the supply trip) with no errand of the town (no gear, training,
// dyes). It differs from shopConfig, the default persona with every part:
// the shots and the potion are sized by the use meter and the shots are
// toggled by the persona's AutoShots, but for the one Restock row the specs
// set (5 to 20 potions). The travel map is empty but for the grocer and the
// seller with no spawn of the given products, so no spot, no town and no
// gatekeeper lets another rule compete with the shop.
func hunterSupplies(t *testing.T, sells, unspawned []datapack.Product) botclient.BrainConfig {
	t.Helper()
	p := botclient.ComposePersona(botclient.HuntingPart, botclient.SuppliesPart)
	p.Role = botclient.RoleDamage
	p.IdleChance = 0
	p.Emotes = nil
	p.Chat.Replies = nil
	p.Shop.Restock = []botclient.Restock{{Item: botclient.LesserPotion, Min: 5, Max: 20}}
	cfg := botclient.BrainConfig{Persona: p, Nav: botclient.FixtureNav(t), Travel: &botclient.TravelMap{}}
	lists := []datapack.BuyList{{ID: grocerList, NPCID: grocerNPC, Products: sells}}
	if unspawned != nil {
		other := wantsUnspawned
		other.Products = unspawned
		lists = append(lists, other)
	}
	botclient.AddShops(cfg.Travel, map[int32][]botclient.Point{grocerNPC: {grocerSpawn}}, lists...)
	return cfg
}

// wantsRow is a bot of the hunter plus supplies carrying items, and what it
// buys at the grocer (buys) or whether a visit is due at all (due).
type wantsRow struct {
	name string
	// self edits the level 20 fighter; events are what else it knows or sees.
	self   func(*botclient.UserInfo)
	events []botclient.Event
	// items are carried; adena is the first of them.
	items []botclient.Item
	// sells is what the grocer's list sells (wantsStock when nil), unspawned
	// what a merchant with no spawn sells.
	sells, unspawned []datapack.Product
	// stock is the count of the potions the window has left; 0 is no limit.
	stock int32
	cfg   func(*botclient.BrainConfig)
	buys  []botwire.BuyRow
	due   bool
}

func (r wantsRow) config(t *testing.T) botclient.BrainConfig {
	t.Helper()
	sells := r.sells
	if sells == nil {
		sells = wantsStock
	}
	cfg := hunterSupplies(t, sells, r.unspawned)
	if r.cfg != nil {
		r.cfg(&cfg)
	}
	return cfg
}

func (r wantsRow) bot() botclient.UserInfo {
	self := hunter()
	if r.self != nil {
		r.self(&self)
	}
	return self
}

// money is the adena the row carries.
func (r wantsRow) money() int64 {
	for _, it := range r.items {
		if it.TemplateID == adenaItem {
			return int64(it.Count)
		}
	}
	return 0
}

// atWindow is the bot of the row, with the grocer in sight, that asked for
// the grocer's buy window: it is open, and the next frame of the shop is the
// purchase.
func (r wantsRow) atWindow(t *testing.T) *spec {
	t.Helper()
	s := newSpec(t, r.config(t))
	burst := append([]botclient.Event{r.bot(), botclient.ItemList{Items: r.items}}, r.events...)
	s.enter(append(burst, grocerInSight)...)
	s.selectsMerchant()
	s.talksToMerchant()
	s.feed(merchantPage(grocerID, grocerList))
	s.wantShop(5*time.Second, botwire.ClientRequestBypassToServer{Command: buyLink(grocerID, grocerList)})
	sells := r.sells
	if sells == nil {
		sells = wantsStock
	}
	window := buyWindow(r.money(), grocerList, sells...)
	for i := range window.Items {
		if window.Items[i].TemplateID == botclient.LesserPotion {
			window.Items[i].Count = r.stock
		}
	}
	s.feed(window)
	return s
}

// wantsBuys plays the rows to the purchase and fails each spec unless the
// bot buys what the row says.
func wantsBuys(t *testing.T, rows []wantsRow) {
	t.Helper()
	for _, tt := range rows {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.atWindow(t)
			s.wantShop(5*time.Second, buy(grocerList, tt.buys...))
		})
	}
}

// wantsDue plays the rows to the first thing the shop does: a walk to the
// grocer's spawn for a due visit, nothing for one that is not due.
func wantsDue(t *testing.T, rows []wantsRow) {
	t.Helper()
	for _, tt := range rows {
		t.Run(tt.name, func(t *testing.T) {
			s := newSpec(t, tt.config(t))
			s.enter(append([]botclient.Event{tt.bot(), botclient.ItemList{Items: tt.items}}, tt.events...)...)
			if tt.due {
				s.walks(5 * time.Second)
				return
			}
			if n := s.visits(10 * time.Second); n != 0 {
				t.Fatalf("%d frames of the shop, want no visit", n)
			}
		})
	}
}

func escapes(n int32) botclient.Item   { return stack(110, wantsEscape, n) }
func antidotes(n int32) botclient.Item { return stack(111, wantsAntidote, n) }

func row(item, count int32) botwire.BuyRow { return botwire.BuyRow{Item: item, Count: count} }

// Features: shop.
//
// A visit's purchase from the adena past the reserve (KeepAdena, and the
// price of a Scroll of Escape when that is more): the supplies tier first,
// the potions before the Scrolls of Escape, then the comfort tier tops a
// trip supply up that the supplies tier left, with what the supplies spent
// gone.
func TestSpecShopWantsBudget(t *testing.T) {
	keep := func(adena int32) func(*botclient.BrainConfig) {
		return func(cfg *botclient.BrainConfig) { cfg.Persona.Shop.KeepAdena = adena }
	}
	rowsOf := []wantsRow{
		{
			name: "potions from the adena past the reserve", items: []botclient.Item{adena(2000)},
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 10)},
		},
		{
			name: "potions before the Scrolls of Escape", items: []botclient.Item{adena(3500)},
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20), row(wantsEscape, 1)},
		},
		{
			name: "both in full", items: []botclient.Item{adena(3800)},
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20), row(wantsEscape, 2)},
		},
		{
			name: "the price of a Scroll of Escape is in the reserve", items: []botclient.Item{adena(1000)}, cfg: keep(100),
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 6)},
		},
		{
			name: "no Scroll of Escape on sale, KeepAdena alone", items: []botclient.Item{adena(1000)}, cfg: keep(100),
			sells: wantsStock[:1],
			buys:  []botwire.BuyRow{row(botclient.LesserPotion, 9)},
		},
		{
			name: "KeepAdena over the price of a Scroll of Escape", items: []botclient.Item{adena(1000)}, cfg: keep(500),
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 5)},
		},
		{
			name: "the comfort tier tops a trip supply up", items: []botclient.Item{adena(3400), escapes(1)},
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20), row(wantsEscape, 1)},
		},
		{
			name: "the comfort tier is left what the supplies leave", items: []botclient.Item{adena(3399), escapes(1)},
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20)},
		},
		{
			name: "the window's stock limits a row", items: []botclient.Item{adena(5000), escapes(2)}, stock: 7,
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 7)},
		},
		{
			name: "the comfort tier off", items: []botclient.Item{adena(3400), escapes(1)},
			cfg:  func(cfg *botclient.BrainConfig) { cfg.Persona.Shop.Comfort = false },
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20)},
		},
	}
	wantsBuys(t, rowsOf)
}

// Features: shop.
//
// When a visit is due for the supplies tier: a trip supply carried under its
// target makes one, comfort never does, and the adena past the reserve must
// buy one unit of what is wanted at a merchant the bot can go to.
func TestSpecShopWantsDue(t *testing.T) {
	extra := func(cfg *botclient.BrainConfig) {
		cfg.Persona.Supply.Extra = func(*botclient.World) map[int32]int32 { return map[int32]int32{wantsAntidote: 10} }
	}
	keep := func(adena int32) func(*botclient.BrainConfig) {
		return func(cfg *botclient.BrainConfig) { cfg.Persona.Shop.KeepAdena = adena }
	}
	sells := []datapack.Product{wantsStock[0], wantsStock[1], {ItemID: wantsAntidote, Price: 50}}
	wantsDue(t, []wantsRow{
		{name: "stocked", items: []botclient.Item{adena(5000), potions(20), escapes(2)}},
		{name: "a Scroll of Escape under its target, the comfort tier alone", items: []botclient.Item{adena(5000), potions(20), escapes(1)}},
		{name: "no Scroll of Escape", items: []botclient.Item{adena(5000), potions(20)}, due: true},
		{name: "no Scroll of Escape, the adena past the reserve short of its price", items: []botclient.Item{adena(1399), potions(20)}},
		{name: "no Scroll of Escape, the adena past the reserve its price", items: []botclient.Item{adena(1400), potions(20)}, due: true},
		{
			name: "no Scroll of Escape, sold by no spawned merchant, one in sight", items: []botclient.Item{adena(5000), potions(20)},
			sells: wantsStock[:1], unspawned: wantsStock[1:], events: []botclient.Event{unspawnedInSight},
		},
		{name: "potions low, the adena at the reserve", items: []botclient.Item{adena(1000), escapes(2)}},
		{name: "potions low, the adena a potion past the reserve", items: []botclient.Item{adena(1100), escapes(2)}, due: true},
		{name: "the reserve is the price of a Scroll of Escape, short of a potion past it", items: []botclient.Item{adena(499), escapes(2)}, cfg: keep(100)},
		{name: "the reserve is the price of a Scroll of Escape, a potion past it", items: []botclient.Item{adena(500), escapes(2)}, cfg: keep(100), due: true},
		{name: "an extra under its target", items: []botclient.Item{adena(5000), potions(20), escapes(2), antidotes(2)}, sells: sells, cfg: extra, due: true},
		{name: "an extra at Refill percent of its target", items: []botclient.Item{adena(5000), potions(20), escapes(2), antidotes(3)}, sells: sells, cfg: extra},
		{
			name: "an extra sold by no spawned merchant, one in sight", items: []botclient.Item{adena(5000), potions(20), escapes(2)},
			sells: wantsStock, unspawned: sells[2:], cfg: extra, events: []botclient.Event{unspawnedInSight},
		},
	})
}

// Features: shop.
//
// The Extra supplies of the persona (SupplyPolicy.Extra) are bought after the
// bot's own, at a spawned merchant, up to their target once under Refill
// percent of it.
func TestSpecShopWantsExtras(t *testing.T) {
	extra := func(cfg *botclient.BrainConfig) {
		cfg.Persona.Supply.Escapes = 0
		cfg.Persona.Supply.Extra = func(*botclient.World) map[int32]int32 { return map[int32]int32{wantsAntidote: 10} }
	}
	sells := []datapack.Product{wantsStock[0], {ItemID: wantsAntidote, Price: 50}}
	wantsBuys(t, []wantsRow{
		{
			name: "after the potions", items: []botclient.Item{adena(3500)}, sells: sells, cfg: extra,
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20), row(wantsAntidote, 10)},
		},
		{
			name: "the adena past the potions", items: []botclient.Item{adena(3200)}, sells: sells, cfg: extra,
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20), row(wantsAntidote, 4)},
		},
		{
			name: "carried under Refill percent of the target", items: []botclient.Item{adena(5000), antidotes(2)}, sells: sells, cfg: extra,
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20), row(wantsAntidote, 8)},
		},
		{
			name: "carried at Refill percent of the target", items: []botclient.Item{adena(5000), antidotes(3)}, sells: sells, cfg: extra,
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20)},
		},
	})
}

// bishop makes the bot a level 60 bishop, a class whose kit heals with Major
// Heal and Major Group Heal.
func bishop(u *botclient.UserInfo) { u.BaseClass, u.ClassID, u.Level = classBishop, classBishop, 60 }

// reagentSkills are the reagents of the skills the reagent specs use: a cast
// of Major Heal consumes one Spirit Ore, one of Major Group Heal four.
var reagentSkills = map[datapack.SkillRef]datapack.Skill{
	{ID: wantsMajorHeal, Level: 1}:      {ItemConsumeID: wantsOre, ItemConsumeCount: 1},
	{ID: wantsMajorGroupHeal, Level: 1}: {ItemConsumeID: wantsOre, ItemConsumeCount: 4},
}

// withReagents puts the reagent skills on the travel map.
func withReagents(cfg *botclient.BrainConfig) { botclient.AddReagents(cfg.Travel, reagentSkills) }

func ore(n int32) botclient.Item { return stack(112, wantsOre, n) }

// Features: shop.
//
// The reagents of the skills the bot knows are bought at a spawned merchant:
// per skill ReagentCastsMin to ReagentCastsMax casts of the level it knows,
// summed per item, up to the most once under the least, after the potions and
// from the adena past the reserve.
func TestSpecShopWantsReagents(t *testing.T) {
	sells := append([]datapack.Product{wantsStock[0]}, datapack.Product{ItemID: wantsOre, Price: 400})
	heal := []botclient.Event{knows(wantsMajorHeal)}
	both := []botclient.Event{knows(wantsMajorHeal, wantsMajorGroupHeal)}
	stocked := []botclient.Item{adena(50000), potions(20), escapes(2)}
	with := func(items []botclient.Item, more ...botclient.Item) []botclient.Item {
		return append(append([]botclient.Item(nil), items...), more...)
	}
	setup := func(cfg *botclient.BrainConfig) { withReagents(cfg) }
	wantsBuys(t, []wantsRow{
		{
			name: "none carried: up to 100 casts", self: bishop, events: heal, items: stocked, sells: sells, cfg: setup,
			buys: []botwire.BuyRow{row(wantsOre, 100)},
		},
		{
			name: "under the 20 casts", self: bishop, events: heal, items: with(stocked, ore(19)), sells: sells, cfg: setup,
			buys: []botwire.BuyRow{row(wantsOre, 81)},
		},
		{
			name: "two skills of one reagent: 5 per cast of each", self: bishop, events: both, items: []botclient.Item{adena(200000), potions(20), escapes(2), ore(50)}, sells: sells, cfg: setup,
			buys: []botwire.BuyRow{row(wantsOre, 450)},
		},
		{
			name: "after the potions, from the adena past the reserve", self: bishop, events: heal, items: []botclient.Item{adena(3800), escapes(2)}, sells: sells, cfg: setup,
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20), row(wantsOre, 2)},
		},
	})
	wantsDue(t, []wantsRow{
		{name: "at the 20 casts", self: bishop, events: heal, items: with(stocked, ore(20)), sells: sells, cfg: setup},
		{name: "none carried", self: bishop, events: heal, items: stocked, sells: sells, cfg: setup, due: true},
		{name: "under the 20 casts", self: bishop, events: heal, items: with(stocked, ore(19)), sells: sells, cfg: setup, due: true},
		{name: "the skill unknown", self: bishop, items: stocked, sells: sells, cfg: setup},
		{name: "a class with no skill of the reagent", items: stocked, sells: sells, cfg: setup},
		{
			name: "no reagent castsmax", self: bishop, events: heal, items: stocked, sells: sells,
			cfg: func(cfg *botclient.BrainConfig) { withReagents(cfg); cfg.Persona.Shop.ReagentCastsMax = 0 },
		},
		{
			name: "sold by no spawned merchant, one in sight", self: bishop, events: append(heal, unspawnedInSight), items: stocked, sells: wantsStock[:1], unspawned: sells[1:], cfg: setup,
		},
	})
}

// Features: shop, combat.
//
// A bot casts no skill it lacks the reagent of: with no Spirit Ore, a bishop
// that is hurt in a fight heals with Greater Heal; with one, with Major Heal
// (a failed cast the server would refuse with a system message, 113).
func TestSpecShopWantsCastNeedsTheReagent(t *testing.T) {
	for _, tt := range []struct {
		name  string
		items []botclient.Item
		skill int32
	}{
		{name: "no Spirit Ore", skill: wantsGreaterHeal},
		{name: "one Spirit Ore", items: []botclient.Item{ore(1)}, skill: wantsMajorHeal},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := hunterSupplies(t, wantsStock, nil)
			withReagents(&cfg)
			s := newSpec(t, cfg)
			s.enter(me(classBishop, 60, 0), wolf(wolfID, 30), knows(wantsMajorHeal, wantsGreaterHeal), botclient.ItemList{Items: tt.items})
			s.feed(hitsFrom(wolfID, 30, 5, 50)...)
			s.want(5*time.Second, "heal", attack(selfID))
			s.feed(botclient.MyTargetSelected{ObjectID: selfID})
			rule, p := s.next(5 * time.Second)
			if cast, ok := p.(botwire.ClientRequestMagicSkillUse); !ok || rule != "heal" || cast.SkillID != tt.skill {
				t.Fatalf("frame = rule %q %#v, want the cast of skill %d by the heal rule", rule, p, tt.skill)
			}
		})
	}
}

// Features: shop.
//
// What the visit's sale never offers: the reagents of the skills the bot
// knows (one it does not use is junk like any item).
func TestSpecShopWantsReagentsAreNoJunk(t *testing.T) {
	for _, tt := range []struct {
		name   string
		skills []botclient.Event
		sold   func(listed []botclient.Item) []botclient.Item
	}{
		{name: "the skill known", skills: []botclient.Event{knows(wantsMajorHeal)}, sold: func(l []botclient.Item) []botclient.Item { return l[:5] }},
		{name: "the skill unknown", sold: func(l []botclient.Item) []botclient.Item { return l }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := hunterSupplies(t, wantsStock, nil)
			withReagents(&cfg)
			listed := append(junk(5), ore(30))
			s := newSpec(t, cfg)
			s.enter(append([]botclient.Event{me(classBishop, 60, 0), botclient.ItemList{Items: append([]botclient.Item{adena(5000), potions(20), escapes(2)}, listed...)}, grocerInSight}, tt.skills...)...)
			s.sells(listed, tt.sold(listed))
		})
	}
}

// bow is a bow worn, and arrows n arrows carried, of the bow the gear
// fixtures know (plainBow shoots woodenArrow).
var bow = botclient.Item{ObjectID: 303, TemplateID: plainBow, Count: 1, Equipped: true, BodySlot: bothHands}

func arrows(n int32) botclient.Item { return stack(310, woodenArrow, n) }

// Features: shop.
//
// The arrows of the bow the bot wields are bought up to ArrowsMax once under
// ArrowsMin carried, after the potions, from the adena past the reserve; none
// for a bot with no bow.
func TestSpecShopWantsArrows(t *testing.T) {
	sells := append([]datapack.Product{wantsStock[0]}, datapack.Product{ItemID: woodenArrow, Price: 2})
	gear := func(cfg *botclient.BrainConfig) { botclient.AddGear(cfg.Travel) }
	stocked := []botclient.Item{adena(5000), potions(20), escapes(2), bow}
	with := func(more ...botclient.Item) []botclient.Item {
		return append(append([]botclient.Item(nil), stocked...), more...)
	}
	wantsBuys(t, []wantsRow{
		{name: "none carried: up to 1000", items: stocked, sells: sells, cfg: gear, buys: []botwire.BuyRow{row(woodenArrow, 1000)}},
		{name: "under the 200", items: with(arrows(199)), sells: sells, cfg: gear, buys: []botwire.BuyRow{row(woodenArrow, 801)}},
		{
			name: "the adena past the reserve", items: []botclient.Item{adena(1500), potions(20), escapes(2), bow}, sells: sells, cfg: gear,
			buys: []botwire.BuyRow{row(woodenArrow, 250)},
		},
		{
			name: "after the potions", items: []botclient.Item{adena(3030), escapes(2), bow}, sells: sells, cfg: gear,
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20), row(woodenArrow, 15)},
		},
		{
			name: "ArrowsMax over the minimum", items: with(arrows(150)), sells: sells,
			cfg: func(cfg *botclient.BrainConfig) {
				gear(cfg)
				cfg.Persona.Shop.ArrowsMin, cfg.Persona.Shop.ArrowsMax = 160, 300
			},
			buys: []botwire.BuyRow{row(woodenArrow, 150)},
		},
	})
	wantsDue(t, []wantsRow{
		{name: "at the 200", items: with(arrows(200)), sells: sells, cfg: gear},
		{name: "none carried", items: stocked, sells: sells, cfg: gear, due: true},
		{name: "under the 200", items: with(arrows(199)), sells: sells, cfg: gear, due: true},
		{name: "no bow", items: []botclient.Item{adena(5000), potions(20), escapes(2)}, sells: sells, cfg: gear},
		{
			name: "ArrowsMax 0", items: stocked, sells: sells,
			cfg: func(cfg *botclient.BrainConfig) { gear(cfg); cfg.Persona.Shop.ArrowsMax = 0 },
		},
		{
			name: "ArrowsMin 0", items: stocked, sells: sells,
			cfg: func(cfg *botclient.BrainConfig) { gear(cfg); cfg.Persona.Shop.ArrowsMin = 0 },
		},
	})
	t.Run("the wielded bow's arrows are no junk", func(t *testing.T) {
		for _, tt := range []struct {
			name string
			bow  bool
			sold int
		}{{"bow wielded", true, 5}, {"no bow", false, 6}} {
			t.Run(tt.name, func(t *testing.T) {
				cfg := hunterSupplies(t, sells, nil)
				gear(&cfg)
				listed := append(junk(5), arrows(500))
				items := []botclient.Item{adena(5000), potions(20), escapes(2)}
				if tt.bow {
					items = append(items, bow)
				}
				s := newSpec(t, cfg)
				s.enter(hunter(), botclient.ItemList{Items: append(items, listed...)}, grocerInSight)
				s.sells(listed, listed[:tt.sold])
			})
		}
	})
}

// Features: shop.
//
// The keep set, what a bot buys beyond its trip targets and never sells: the
// Scroll of Escape, the resurrection scrolls and the build's buff potion are
// not junk, whatever is on the sale window; an item nothing keeps is.
func TestSpecShopWantsKeepSet(t *testing.T) {
	const buffPotion int32 = 9999
	for _, tt := range []struct {
		name string
		item botclient.Item
		kept bool
	}{
		{"Scroll of Escape", stack(120, wantsEscape, 3), true},
		{"Scroll of Resurrection", stack(121, wantsRes, 1), true},
		{"Blessed Scroll of Resurrection", stack(122, wantsBlessed, 1), true},
		{"the build's buff potion", stack(123, buffPotion, 2), true},
		{"an item nothing keeps", stack(124, 9998, 2), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// The scrolls are no trip target here, or the supply would keep
			// them: only the keep set does.
			cfg := hunterSupplies(t, wantsStock, nil)
			cfg.Persona.Supply.Escapes, cfg.Persona.Supply.RaiseScrolls = 0, 0
			cfg.Persona.Gear.Classes = []botclient.GearClass{{Classes: []int32{0}, BuffPotion: buffPotion}}
			listed := append(junk(5), tt.item)
			sold := listed
			if tt.kept {
				sold = listed[:5]
			}
			s := newSpec(t, cfg)
			s.enter(hunter(), botclient.ItemList{Items: append([]botclient.Item{adena(5000), potions(20)}, listed...)}, grocerInSight)
			s.sells(listed, sold)
		})
	}
}

// Features: shop, buffs.
//
// The comfort tier's buff potion: a trip's worth of the build's buff potion
// (72 minutes of a 20-minute effect, 4 potions) from a spawned merchant, less
// what the bot carries, after the potions; none with the comfort tier off.
func TestSpecShopWantsBuffPotion(t *testing.T) {
	sells := []datapack.Product{wantsStock[0], wantsStock[1], {ItemID: alacrity, Price: 1000}}
	potion := func(cfg *botclient.BrainConfig) {
		cfg.Persona.Gear.Classes = []botclient.GearClass{{Classes: []int32{0}, BuffPotion: alacrity}}
		botclient.SetBuffPotions(cfg.Travel,
			map[int32]datapack.EtcItem{alacrity: {Kind: datapack.EtcPotion, Skills: []datapack.SkillRef{{ID: alacritySkill, Level: 1}}}},
			map[datapack.SkillRef]datapack.Skill{{ID: alacritySkill, Level: 1}: {Effects: []datapack.Effect{{Name: "Buff", StackType: "attack_time_down", StackOrder: 1, Time: 1200}}}})
	}
	drunk := stack(130, alacrity, 3)
	wantsBuys(t, []wantsRow{
		{
			name: "a trip's worth after the potions", items: []botclient.Item{adena(20000), escapes(2)}, sells: sells, cfg: potion,
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20), row(alacrity, 4)},
		},
		{
			name: "less what it carries", items: []botclient.Item{adena(20000), escapes(2), drunk}, sells: sells, cfg: potion,
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20), row(alacrity, 1)},
		},
		{
			name: "the adena past the reserve", items: []botclient.Item{adena(4000), escapes(2)}, sells: sells, cfg: potion,
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20), row(alacrity, 1)},
		},
		{
			name: "the comfort tier off", items: []botclient.Item{adena(20000), escapes(2)}, sells: sells,
			cfg:  func(cfg *botclient.BrainConfig) { potion(cfg); cfg.Persona.Shop.Comfort = false },
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20)},
		},
	})
}

// partied is a party the bot is in, led by another.
var partied = botclient.PartySmallWindowAll{LeaderID: abelID, Members: []botclient.PartyMember{member(abelID, "Abel")}}

// Features: shop, party.
//
// The supplies tier's rider, the party's resurrection scrolls (RaiseScrolls):
// bought with a purchase the potions or the Scrolls of Escape make due, never
// a visit of their own, and only in a party.
func TestSpecShopWantsRaiseScrolls(t *testing.T) {
	sells := append(append([]datapack.Product(nil), wantsStock...), datapack.Product{ItemID: wantsRes, Price: 50})
	inParty := []botclient.Event{partied}
	// The scrolls are the party's want on the new brain (the party's package provides it on the
	// list of needs), so the hunter plus supplies names the party's feature, as a bot that raises
	// does: the rows' assertions are as they were.
	playsParty := func(c *botclient.BrainConfig) { c.Persona.Features |= 1 << botclient.FeatureParty }
	wantsBuys(t, []wantsRow{
		{
			name: "in a party, with a purchase due", events: inParty, items: []botclient.Item{adena(5000), escapes(2)}, sells: sells, cfg: playsParty,
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20), row(wantsRes, 2)},
		},
		{
			name: "in a party, less what it carries", events: inParty, items: []botclient.Item{adena(5000), escapes(2), stack(131, wantsRes, 1)}, sells: sells, cfg: playsParty,
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20), row(wantsRes, 1)},
		},
		{
			name: "not in a party", items: []botclient.Item{adena(5000), escapes(2)}, sells: sells, cfg: playsParty,
			buys: []botwire.BuyRow{row(botclient.LesserPotion, 20)},
		},
	})
	wantsDue(t, []wantsRow{
		{name: "in a party, stocked: no visit for the scrolls alone", events: inParty, items: []botclient.Item{adena(5000), potions(20), escapes(2)}, sells: sells, cfg: playsParty},
		{name: "in a party, potions low", events: inParty, items: []botclient.Item{adena(5000), escapes(2)}, sells: sells, cfg: playsParty, due: true},
	})
}

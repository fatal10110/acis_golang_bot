package botclient_test

// The market's specs of the gear peek and the workshop orders (docs/new-brain.md
// section 2, package market; docs/crafter-market.md sections 7.1 and 7.3), seen
// from outside. A workshop order (RequestRecipeShopMakeItem, 0xb6) and the
// order's info request (RequestRecipeShopMakeInfo, 0xb5) have no decoder in the
// suite, so a spec reads them raw and compares them with the encoder's bytes,
// which round-trip against the shared module's decoders (botwire
// client_fields_test.go), as the store specs do.

import (
	"bytes"
	"maps"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

const (
	// The slots of the worn gear: the body slots of MarketWornGear.
	chainCrafter int32 = 0x10000070
	chainSeller  int32 = 0x10000071
	// chainMailPrice is what the stores of the specs list the mail at: under
	// 1.5 times its reference price, 429000.
	chainMailPrice int32 = 500000
	chainMailObj   int32 = 901
)

// chainConfig is a level 15 mystic of Expertise D that wears what no merchant
// piece beats (MarketWornGear), with nothing to restock or supply: the
// Salamander Mail, a D-grade full armor no merchant sells, is the only thing
// it can improve on.
func chainConfig(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	p := &cfg.Persona
	p.AutoShots, p.Potions, p.Supply = false, nil, botclient.SupplyPolicy{}
	p.Shop.Restock, p.Shop.Soulshots, p.Shop.Spiritshots = nil, botclient.ShotStock{}, botclient.ShotStock{}
	// The class entry lists no weapon type, so the worn sword is matched by its
	// type only, and its armor type is magic, as the gear specs' bot's.
	p.Gear.Classes = []botclient.GearClass{{Classes: []int32{botclient.ClassHumanMystic}, Armor: "MAGIC"}}
	cfg.Nav = botclient.FixtureNav(t)
	cfg.Travel = botclient.MarketChainTravel()
	return cfg
}

// chainBot enters a chainConfig bot at the origin wearing MarketWornGear and
// carrying adena and items, with sight in view.
func chainBot(t *testing.T, cfg botclient.BrainConfig, money int32, items []botclient.Item, sight ...botclient.Event) *spec {
	t.Helper()
	carried := append(botclient.MarketWornGear(), adena(money))
	s := newSpec(t, cfg)
	s.enter(append([]botclient.Event{
		me(botclient.ClassHumanMystic, 15, 0),
		botclient.SkillList{Skills: []botclient.KnownSkill{{ID: botclient.ExpertiseSkill, Level: 1, Passive: true}}},
		marketItems(append(carried, items...)...),
	}, sight...)...)
	return s
}

// chainMailList is owner's sell store window listing the mail at price, to a
// buyer of the million adena of chainBot.
func chainMailList(owner, price int32) botclient.PrivateStoreListSell {
	l := marketList(owner, botclient.StoreItem{ObjectID: chainMailObj, TemplateID: botclient.MarketMail, Count: 1, Price: price, ReferencePrice: 429000})
	l.BuyerAdena = 1000000
	return l
}

// Features: market.
//
// A bot that wears the best gear merchants sell reads the list of a sell store
// in sight, a peek, and buys the Salamander Mail it lists under the price cap
// at the listed price.
func TestSpecMarketPeekBuysStoreGear(t *testing.T) {
	s := chainBot(t, chainConfig(t), 1000000, nil, marketStore(chainSeller, 80))
	s.marketClicks(chainSeller)
	s.feed(chainMailList(chainSeller, chainMailPrice))
	s.marketWantRaw(5*time.Second, botwire.EncodeRequestPrivateStoreBuy(chainSeller, []botwire.StoreRow{{Object: chainMailObj, Count: 1, Price: chainMailPrice}}))
}

// The chain's stacks the bot carries, by object id, and what the crafts make.
var (
	chainCarriedX = botclient.Item{ObjectID: 801, TemplateID: botclient.ChainX, Count: 2}
	chainCarriedY = botclient.Item{ObjectID: 802, TemplateID: botclient.ChainY, Count: 1}
	chainCarriedZ = botclient.Item{ObjectID: 803, TemplateID: botclient.ChainZ, Count: 1}
	chainMadeA    = botclient.Item{ObjectID: 804, TemplateID: botclient.ChainA, Count: 1}
	chainMadeB    = botclient.Item{ObjectID: 805, TemplateID: botclient.ChainB, Count: 1}
	chainMadeMail = botclient.Item{ObjectID: 806, TemplateID: botclient.MarketMail, Count: 1}
)

// chainWorkshop is the crafter's open workshop at x on the x axis.
func chainWorkshop(x int32) botclient.CharInfo {
	return botclient.CharInfo{ObjectID: chainCrafter, Name: "crafter", Pos: botclient.Point{X: x}, StoreType: 5}
}

// chainWindow is the workshop window of the crafter at mp of 500: it lists
// the chain's three recipes at 100, 100 and 1000 adena.
func chainWindow(mp int32) botclient.RecipeShopSellList {
	return botclient.RecipeShopSellList{CrafterID: chainCrafter, MP: mp, MaxMP: 500, CustomerAdena: 300000, Offered: []botclient.WorkshopOffer{
		{RecipeID: botclient.ChainLow, Cost: 100}, {RecipeID: botclient.ChainMid, Cost: 100}, {RecipeID: botclient.ChainTop, Cost: 1000},
	}}
}

// chainInfo is the crafter's answer to an order of recipe: its MP afterwards.
func chainInfo(recipe, mp int32) botclient.RecipeShopItemInfo {
	return botclient.RecipeShopItemInfo{CrafterID: chainCrafter, RecipeID: recipe, MP: mp, MaxMP: 500}
}

// chainOrder is the order of recipe at the crafter's workshop.
func chainOrder(recipe int32) []byte {
	return botwire.EncodeRequestRecipeShopMakeItem(chainCrafter, recipe)
}

// chainCrafted is the server's answer to an order that succeeded: the craft's
// notice, the inventory it changed (made added, gone removed) and the crafter's
// 0xda with its MP afterwards.
func chainCrafted(recipe, mp int32, made botclient.Item, gone ...botclient.Item) []botclient.Event {
	changes := []botclient.ItemChange{{State: botclient.ItemAdded, Item: made}}
	for _, g := range gone {
		changes = append(changes, botclient.ItemChange{State: botclient.ItemRemoved, Item: g})
	}
	return []botclient.Event{
		botclient.SystemMessage{ID: botclient.MsgS1CreatedS2ForS3Adena}, botclient.InventoryUpdate{Changes: changes}, chainInfo(recipe, mp),
	}
}

// chainHistory is chainBot carrying the chain's materials, its adena short of
// the mail (a store's list gives it no purchase) and the mail's store in sight
// at first: the list read, the store closed. The goal is still the mail, whose
// price is held, and no store offers it.
func chainHistory(t *testing.T, cfg botclient.BrainConfig, money int32) *spec {
	t.Helper()
	s := chainBot(t, cfg, money, []botclient.Item{chainCarriedX, chainCarriedY, chainCarriedZ}, marketStore(chainSeller, 80))
	s.marketClicks(chainSeller)
	s.feed(chainMailList(chainSeller, chainMailPrice))
	closed := marketStore(chainSeller, 80)
	closed.StoreType = 0
	s.feed(closed)
	return s
}

// chainOrdering is chainHistory then the crafter's workshop coming into sight
// once the peek gap has passed, clicked twice, its window read with mp.
func chainOrdering(t *testing.T, cfg botclient.BrainConfig, money int32, mp int32) *spec {
	t.Helper()
	s := chainHistory(t, cfg, money)
	s.marketSilent(cfg.Persona.Market.PeekGap)
	s.feed(chainWorkshop(80))
	s.marketClicks(chainCrafter)
	s.feed(chainWindow(mp))
	return s
}

// Features: market.
//
// A customer carrying the chain's materials, at a workshop that lists its
// three recipes, orders them bottom-up, each once the crafter's answer to the
// last is in and its inventory update has come, and leaves the crafter alone
// when the chain is done.
func TestSpecMarketOrdersChain(t *testing.T) {
	cfg := chainConfig(t)
	s := chainOrdering(t, cfg, 300000, 300)
	s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainLow))
	s.feed(chainCrafted(botclient.ChainLow, 290, chainMadeA, chainCarriedX)...)
	s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainMid))
	s.feed(chainCrafted(botclient.ChainMid, 270, chainMadeB, chainMadeA, chainCarriedY)...)
	s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainTop))
	s.feed(chainCrafted(botclient.ChainTop, 220, chainMadeMail, chainMadeB, chainCarriedZ)...)
	s.marketSilent(time.Minute)
}

// The server's messages of a refused order that the specs feed
// (network/recipe.go sendCraftNotices, craft.MakeFor) and the gate
// (botclient.CraftGap) the orders keep.
const (
	chainMsgMissing  int32 = 854
	chainMsgNoAdena  int32 = 279
	chainMsgCombat   int32 = 1135
	chainMakeInfoGap       = 10 * time.Second
)

// chainGiveUps are the give-ups of a chainOrdering history and then those of
// extra: the mail's store closed on the visit that read its list.
func chainGiveUps(extra map[string]uint64) map[string]uint64 {
	out := map[string]uint64{"market/list/lost": 1}
	maps.Copy(out, extra)
	return out
}

// marketOrders are the orders the bot placed so far, by outcome.
func marketOrders(reg *botmetrics.Registry, now time.Time) map[string]uint64 {
	out := map[string]uint64{}
	for k, n := range reg.Collect(now).MarketOrders {
		if n > 0 {
			out[k] = n
		}
	}
	return out
}

// marketWantOrders fails the spec unless the orders so far are want.
func (s *spec) marketWantOrders(reg *botmetrics.Registry, want map[string]uint64) {
	s.t.Helper()
	if got := marketOrders(reg, s.now); !maps.Equal(got, want) {
		s.t.Fatalf("orders by outcome = %v, want %v", got, want)
	}
}

// Features: market.
//
// The orders of a visit keep the server's gate and the crafter's pace: the next
// comes no sooner than the craft gap and 200 ms after the last, nor before the
// crafter's answer to the last and 400 ms after it, and the craft's inventory
// update is waited for, up to the reply timeout, before the next step is chosen.
func TestSpecMarketOrderPacing(t *testing.T) {
	tests := []struct {
		name   string
		before time.Duration // from the order to the crafter's answer
		after  time.Duration // from the answer to the inventory update
	}{
		{name: "answered at once", after: 0},
		{name: "answered late", before: 3 * time.Second},
		{name: "inventory update late", after: time.Second},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// The brain's tick and reaction are short, so that the market's own
			// spacing is what the frames show.
			cfg := chainConfig(t)
			cfg.Tick, cfg.TickJitter = 10*time.Millisecond, time.Millisecond
			cfg.ReactMin, cfg.ReactMax = time.Millisecond, time.Millisecond
			s := chainOrdering(t, cfg, 300000, 300)
			first := s.marketFrame(5 * time.Second)
			if !bytes.Equal(first.Frame, chainOrder(botclient.ChainLow)) {
				t.Fatalf("first frame %x, want the order of the low recipe", first.Frame)
			}
			if tc.before > 0 {
				s.marketSilent(tc.before)
			}
			answered := s.now
			s.feed(botclient.SystemMessage{ID: botclient.MsgS1CreatedS2ForS3Adena}, chainInfo(botclient.ChainLow, 290))
			if tc.after > 0 {
				s.marketSilent(tc.after)
			}
			updated := s.now
			s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
				{State: botclient.ItemAdded, Item: chainMadeA}, {State: botclient.ItemRemoved, Item: chainCarriedX},
			}})
			second := s.marketFrame(5 * time.Second)
			if !bytes.Equal(second.Frame, chainOrder(botclient.ChainMid)) {
				t.Fatalf("second frame %x, want the order of the middle recipe", second.Frame)
			}
			if gap := second.At.Sub(first.At); gap < botclient.CraftGap+200*time.Millisecond {
				t.Fatalf("orders %s apart, want at least the craft gap plus 200 ms", gap)
			}
			if wait := second.At.Sub(answered); wait < 400*time.Millisecond {
				t.Fatalf("the next order %s after the crafter's answer, want at least 400 ms", wait)
			}
			if second.At.Before(updated) {
				t.Fatalf("the next order at %s, before the inventory update at %s", second.At, updated)
			}
		})
	}
}

// Features: market.
//
// A customer whose crafter lacks the MP for the step asks for it with a
// RequestRecipeShopMakeInfo, at most once per 10 seconds, and orders once the
// crafter's answer shows the MP.
func TestSpecMarketOrderWaitsForMP(t *testing.T) {
	s := chainOrdering(t, chainConfig(t), 300000, 5)
	info := botwire.EncodeRequestRecipeShopMakeInfo(chainCrafter, botclient.ChainLow)
	s.marketWantRaw(5*time.Second, info)
	s.feed(chainInfo(botclient.ChainLow, 5))
	s.marketSilent(chainMakeInfoGap - time.Second)
	s.marketWantRaw(5*time.Second, info)
	s.feed(chainInfo(botclient.ChainLow, 300))
	s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainLow))
}

// Features: market.
//
// A crafter whose MP does not come back within the MP wait is given up on as
// timed out, the visit ends and its owner is left alone for the cooldown.
func TestSpecMarketOrderMPTimeout(t *testing.T) {
	cfg, reg := marketMetered(chainConfig(t))
	s := chainOrdering(t, cfg, 300000, 5)
	info := botwire.EncodeRequestRecipeShopMakeInfo(chainCrafter, botclient.ChainLow)
	last := time.Time{}
	for _, f := range s.played(cfg.Persona.Market.MPWait - time.Second) {
		if f.Rule != "market" || !bytes.Equal(f.Frame, info) {
			t.Fatalf("frame %x of rule %q while the crafter's MP is awaited, want its info request", f.Frame, f.Rule)
		}
		if !last.IsZero() && f.At.Sub(last) < chainMakeInfoGap {
			t.Fatalf("info requests %s apart, want at least %s", f.At.Sub(last), chainMakeInfoGap)
		}
		last = f.At
	}
	s.marketWantGiveUps(reg, chainGiveUps(nil))
	s.marketSilent(15 * time.Second)
	s.marketWantGiveUps(reg, chainGiveUps(map[string]uint64{"market/list/timeout": 1}))
	s.marketSilent(cfg.Persona.Market.Cooldown - 20*time.Second)
	s.marketClick(time.Minute, chainCrafter)
}

// Features: market.
//
// A refusal for MP (NotEnoughMP) is waited out like a short crafter: the
// customer asks for the MP and orders again when it is back.
func TestSpecMarketOrderNotEnoughMP(t *testing.T) {
	s := chainOrdering(t, chainConfig(t), 300000, 300)
	s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainLow))
	s.feed(botclient.SystemMessage{ID: 24}, chainInfo(botclient.ChainLow, 5))
	s.marketWantRaw(15*time.Second, botwire.EncodeRequestRecipeShopMakeInfo(chainCrafter, botclient.ChainLow))
	s.feed(chainInfo(botclient.ChainLow, 300))
	s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainLow))
}

// Features: market.
//
// Where the crafter's answer to an order says it did not go through, or never
// comes, the visit ends, counted by outcome and given up on by reason, and the
// crafter is left alone for the cooldown: no answer in the reply timeout, a
// bare answer, a payment refused, a fight (no answer follows it), a craft
// whose inventory update never comes, and a failed roll that loses the
// materials (no give-up: nothing is left to order).
func TestSpecMarketOrderEnds(t *testing.T) {
	tests := []struct {
		name   string
		events []botclient.Event
		orders map[string]uint64
		gaveUp map[string]uint64
	}{
		{name: "no answer", gaveUp: map[string]uint64{"market/request/unanswered": 1}},
		{name: "a bare answer", events: []botclient.Event{chainInfo(botclient.ChainLow, 300)}, orders: map[string]uint64{"silent": 1}, gaveUp: map[string]uint64{"market/request/unanswered": 1}},
		{
			name: "not enough adena", events: []botclient.Event{botclient.SystemMessage{ID: chainMsgNoAdena}, chainInfo(botclient.ChainLow, 300)},
			orders: map[string]uint64{"no_adena": 1}, gaveUp: map[string]uint64{"market/request/unaffordable": 1},
		},
		{name: "a fight", events: []botclient.Event{botclient.SystemMessage{ID: chainMsgCombat}}, gaveUp: map[string]uint64{"market/request/refused": 1}},
		{
			name: "the craft's inventory update never comes", events: []botclient.Event{botclient.SystemMessage{ID: botclient.MsgS1CreatedS2ForS3Adena}, chainInfo(botclient.ChainLow, 300)},
			orders: map[string]uint64{"made": 1}, gaveUp: map[string]uint64{"market/request/unanswered": 1},
		},
		{
			name: "a failed roll", orders: map[string]uint64{"failed": 1}, events: []botclient.Event{
				botclient.SystemMessage{ID: botclient.MsgS1FailedToCreateS2ForS3Adena},
				botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: chainCarriedX}}},
				chainInfo(botclient.ChainLow, 290),
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, reg := marketMetered(chainConfig(t))
			s := chainOrdering(t, cfg, 300000, 300)
			s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainLow))
			s.feed(tc.events...)
			s.marketSilent(15 * time.Second)
			s.marketWantGiveUps(reg, chainGiveUps(tc.gaveUp))
			s.marketWantOrders(reg, tc.orders)
			s.marketSilent(cfg.Persona.Market.Cooldown - 30*time.Second)
		})
	}
}

// Features: market.
//
// A recipe the server says it lacks a material for (MissingS2S1, answered
// before it destroys anything) is ordered once more after the chain is planned
// again; a second refusal of the same step ends the visit as refused.
func TestSpecMarketOrderMissingTwice(t *testing.T) {
	cfg, reg := marketMetered(chainConfig(t))
	s := chainOrdering(t, cfg, 300000, 300)
	s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainLow))
	s.feed(botclient.SystemMessage{ID: chainMsgMissing}, chainInfo(botclient.ChainLow, 300))
	s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainLow))
	s.marketWantGiveUps(reg, chainGiveUps(nil))
	s.feed(botclient.SystemMessage{ID: chainMsgMissing}, chainInfo(botclient.ChainLow, 300))
	s.marketSilent(15 * time.Second)
	s.marketWantGiveUps(reg, chainGiveUps(map[string]uint64{"market/request/refused": 1}))
	s.marketWantOrders(reg, map[string]uint64{"missing": 2})
}

// Features: market.
//
// A refusal for a material the bot no longer has (the server shows less than
// the bot's view) ends the visit when the inventory update that comes with it
// leaves no step to order, and the bot never orders for the stack it lost.
func TestSpecMarketOrderMissingGone(t *testing.T) {
	s := chainOrdering(t, chainConfig(t), 300000, 300)
	s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainLow))
	s.feed(
		botclient.SystemMessage{ID: chainMsgMissing},
		botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: chainCarriedX}}},
		chainInfo(botclient.ChainLow, 300),
	)
	s.marketSilent(time.Minute)
}

// Features: market.
//
// A visit orders at most MarketPolicy.MaxOrders crafts: with two, the top
// step is left, and the crafter is left alone for the cooldown.
func TestSpecMarketOrderMax(t *testing.T) {
	cfg := chainConfig(t)
	cfg.Persona.Market.MaxOrders = 2
	s := chainOrdering(t, cfg, 300000, 300)
	s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainLow))
	s.feed(chainCrafted(botclient.ChainLow, 290, chainMadeA, chainCarriedX)...)
	s.marketWantRaw(5*time.Second, chainOrder(botclient.ChainMid))
	s.feed(chainCrafted(botclient.ChainMid, 270, chainMadeB, chainMadeA, chainCarriedY)...)
	s.marketSilent(cfg.Persona.Market.Cooldown - 30*time.Second)
}

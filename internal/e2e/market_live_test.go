package e2e

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The crafter market scenarios (#799, docs/crafter-market.md): a workshop
// bot and its customers share one market board, as the bots of one
// process do (D53).
//
// TestLiveMarketWorkshop's recipes, both dwarven of Create Item level 1
// (recipes.xml): Leather Shoes (recipe 11, scroll 1795) makes Leather Shoes
// (37) of two Leather Shoes Textures (1921, a drop no merchant sells),
// eight Animal Skins (1867) and a Suede (1866) for 45 MP; Leather Gloves
// (recipe 15, scroll 1799) makes Leather Gloves (50) of three Leather
// Gloves Textures (1925), 24 Animal Skins and three Suede for 60 MP. A
// merchant sells both products, so the workshop's sell store lists the
// shoes under the merchant's price (3047).
const (
	shoesRecipe   int32 = 11
	shoesScroll   int32 = 1795
	leatherShoes  int32 = 37
	shoesTexture  int32 = 1921
	glovesRecipe  int32 = 15
	glovesScroll  int32 = 1799
	leatherGloves int32 = 50
	glovesTexture int32 = 1925
	animalSkin    int32 = 1867
	suede         int32 = 1866
	// marketPerTown is the board's places per town: two, so one is
	// reserved for workshops (D57 Q10), as bots swarm -workshops builds it.
	marketPerTown = 2
	// workshopLevel gives the workshop the max MP of the gloves (60).
	workshopLevel = 18
	// workshopAdena pays the buy store a texture past the floor (10000).
	workshopAdena int32 = 20000
	// customerAdena pays the shoes past the gear floor (10000) and the
	// gloves' fee (100) past the reserve; under it a merchant's shoes
	// would be no buy either way, as the customer visits none.
	customerAdena int32 = 15000
	// The GM's view of a private store's mode (CharInfo.StoreType).
	storeModeSell, storeModeBuy, storeModeCraft uint8 = 1, 3, 5
	// opMakeItem is RequestRecipeShopMakeItem, a workshop order.
	opMakeItem = botwire.OpGameRequestRecipeShopMakeItem
)

// marketTI keeps the market scenarios that open bot stores in Talking
// Island village from running at once: a customer peeks at any store in
// sight.
var marketTI sync.Mutex

// marketBoard is the process's market board: the store registry every bot
// of a scenario shares as both its store places and its market (cmd/bots
// storeOptions.registry).
func marketBoard(travel *botclient.TravelMap) *botclient.StoreRegistry {
	return botclient.NewStoreRegistry(travel.Towns(), marketPerTown, storeSpacing)
}

// onBoard gives the bot the travel map and the board, with no spots: it
// runs its town errands where it stands.
func onBoard(travel *botclient.TravelMap, board *botclient.StoreRegistry) func(*botclient.BrainConfig) {
	return func(cfg *botclient.BrainConfig) {
		cfg.Travel, cfg.Stores, cfg.Market = travel, board, board
	}
}

// workshopPersona is the workshop preset (WorkshopPersona) shortened for a
// scenario: one town spell longer than the scenario, store sessions of
// session, and Retry short between them. The GM sets Create Item, so it
// needs no trainer; it buys nothing at a merchant and wears nothing new,
// so the products it is given stay products. Every value is a persona
// default (D6), not a safety limit.
func workshopPersona(session time.Duration) botclient.Persona {
	p := botclient.WorkshopPersona()
	p.LearnSkills, p.Trainers = map[int32][]int32{}, map[int32][]int32{}
	p.Shop, p.Gear, p.Newbie = botclient.ShopPolicy{}, botclient.GearPolicy{Classes: []botclient.GearClass{}}, botclient.NewbiePolicy{}
	p.IdleChance = 0
	p.Workshop.TownMin, p.Workshop.TownMax = time.Hour, time.Hour
	p.Store.SessionMin, p.Store.SessionMax, p.Store.Retry = session, session, 20*time.Second
	return p
}

// customerPersona is a customer of the market: DefaultPersona with no
// merchant visit (Shop.Reach 0: a merchant in sight only, and the scenario
// keeps it out of sight of one), no trainer, newbie buffs or idle drift.
// It buys gear at stores and orders at workshops at the defaults.
func customerPersona(p *botclient.Persona) {
	p.Shop.Reach = 0
	p.LearnSkills, p.Trainers = map[int32][]int32{}, map[int32][]int32{}
	p.Newbie = botclient.NewbiePolicy{}
}

// runWorkshop runs the workshop of account, a Dwarven Fighter on board,
// recalled to at with the GM, and teaches it recipes: the GM sets its level
// and Create Item level, gives it adena, then, once its town spell read
// the recipe book, the scroll of every recipe the book lacks, and waits
// until the book holds them all. An earlier run's carried items of trim
// are destroyed first.
func runWorkshop(t *testing.T, ctx context.Context, tg *Target, gm *GMClient, account string, s workshopSetup) *farmer {
	t.Helper()
	trimCarried(t, ctx, tg, account, &botclient.DwarvenFighter, s.trim)
	f := runWatched(t, ctx, tg, account, botSetup{
		class:   &botclient.DwarvenFighter,
		persona: func() botclient.Persona { return workshopPersona(s.session) },
		brain:   onBoard(s.travel, s.board),
	})
	gmTeleport(t, ctx, gm, s.at)
	recallBot(t, ctx, tg, gm, f.name)
	cmds := []string{fmt.Sprintf("skill set %d %d", createItem, s.createItem)}
	if s.level > 0 {
		cmds = append(cmds, fmt.Sprintf("set level %d", s.level))
	}
	gmOn(t, ctx, gm, f, cmds...)
	if s.adena > 0 {
		gmGiveAdena(t, ctx, gm, f, s.adena)
	}
	book := func() ([]int32, bool) {
		var last []int32
		read := false
		for _, e := range f.watch.Seen(0) {
			if l, ok := e.Event.(botclient.RecipeBookItemList); ok && l.Dwarven {
				last, read = l.Recipes, true
			}
		}
		return last, read
	}
	waitFor(t, ctx, f.name+" reads its recipe book", func() bool {
		_, read := book()
		return read
	})
	known, _ := book()
	for _, r := range s.recipes {
		if !slices.Contains(known, r.id) {
			gmGive(t, ctx, gm, f, r.scroll, 1)
		}
	}
	waitFor(t, ctx, f.name+" registers its recipes", func() bool {
		known, _ := book()
		return !slices.ContainsFunc(s.recipes, func(r workshopRecipe) bool { return !slices.Contains(known, r.id) })
	})
	t.Logf("%s works at %v with recipes %v", f.name, f.bot.Status().Position, s.recipes)
	return f
}

// workshopSetup is how runWorkshop readies a workshop.
type workshopSetup struct {
	travel  *botclient.TravelMap
	board   *botclient.StoreRegistry
	at      botclient.Point
	session time.Duration
	// level, when above 0, and createItem are the levels the GM sets.
	level, createItem int32
	adena             int32
	recipes           []workshopRecipe
	trim              map[int32]int
}

// workshopRecipe is a recipe the workshop registers and its scroll.
type workshopRecipe struct{ id, scroll int32 }

// storeModes is the store modes f's own UserInfo showed open, in order,
// one entry per opening (sell 1, buy 3, workshop 5).
func storeModes(f *farmer) []uint8 {
	var modes []uint8
	var last uint8
	for _, e := range f.watch.Seen(0) {
		u, ok := e.Event.(botclient.UserInfo)
		if !ok || u.StoreType == last {
			continue
		}
		last = u.StoreType
		if last == storeModeSell || last == storeModeBuy || last == storeModeCraft {
			modes = append(modes, last)
		}
	}
	return modes
}

// awaitStore waits, for at most d, until the workshop ws has opened a
// store of mode as its opening after the first after ones.
func awaitStore(t *testing.T, ctx context.Context, ws *farmer, mode uint8, after int, d time.Duration) {
	t.Helper()
	waitForBy(t, ctx, fmt.Sprintf("%s opens a store of mode %d", ws.name, mode), time.Now().Add(d), func() bool {
		m := storeModes(ws)
		return slices.Contains(m[min(after, len(m)):], mode)
	})
	t.Logf("%s opened a store of mode %d at %v (stores %s)", ws.name, mode, ws.bot.Status().Position, modeNames(storeModes(ws)))
}

// orderRefused fails a workshop order to crafter the server answered with
// a refusal the customer reads: short of adena, or not allowed to deal.
// A missing material re-plans and the crafter's own failures are silent to
// the customer.
func orderRefused(w *Watch, crafter int32) RefusalCheck {
	return RefusalCheck{
		From:     len(w.Sent()),
		Packet:   func(s Sent) bool { return s.Op == opMakeItem && s.Target == crafter },
		Messages: []int32{msgNotAuthorized, msgNotEnoughAdena},
	}
}

// TestLiveMarketWorkshop plays a workshop's three store kinds with a
// customer bot on the same board (#799 scenario 1, docs/crafter-market.md
// sections 5 and 7). The GM teaches a Dwarven Fighter workshop the shoes
// and gloves recipes and gives it one pair of shoes and one shoes texture
// of the two the shoes take. Its town spell opens, in turn: a sell store
// listing the shoes (a learned target's product), which a Human Fighter
// customer with no boots buys and wears; a buy store wanting the missing
// texture, which the customer, given one as junk, sells it; and a workshop
// listing both recipes, where the customer, given the gloves' materials,
// orders its gloves and wears them. Store sessions are four minutes and the
// buy and sell stores close once served, so it takes about ten.
func TestLiveMarketWorkshop(t *testing.T) {
	t.Parallel()
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &marketTI)
	ctx := scenarioCtx(t, 14*time.Minute)
	travel, items := townData(t, tg)
	board := marketBoard(travel)
	gm := enterGM(t, ctx, tg)
	wsAcc, _ := tg.Account("mkw", 1)
	custAcc, _ := tg.Account("mkw", 2)
	mats := []int32{shoesTexture, glovesTexture, animalSkin, suede, leatherShoes, leatherGloves}
	strip(t, ctx, tg, gm, with(items, append(slices.Clone(consumables), mats...)...), custAcc, &botclient.HumanFighter,
		stripEnd{adena: customerAdena}, squiresSword, squiresShirt, squiresPants)

	ws := runWorkshop(t, ctx, tg, gm, wsAcc, workshopSetup{
		travel: travel, board: board, at: nearKeeper, session: 4 * time.Minute,
		level: workshopLevel, createItem: 1, adena: workshopAdena,
		recipes: []workshopRecipe{{shoesRecipe, shoesScroll}, {glovesRecipe, glovesScroll}},
		trim:    map[int32]int{leatherShoes: 0, leatherGloves: 0, shoesTexture: 0, glovesTexture: 0, animalSkin: 0, suede: 0, shoesScroll: 0, glovesScroll: 0},
	})
	gmGive(t, ctx, gm, ws, leatherShoes, 1)
	gmGive(t, ctx, gm, ws, shoesTexture, 1)
	cust := marketCustomer(t, ctx, tg, gm, custAcc, travel, board, ws)

	// 1. The sell store: the customer buys the shoes and wears them.
	awaitStore(t, ctx, ws, storeModeSell, 0, 6*time.Minute)
	untilServed(t, ctx, cust.name+" buys the workshop's shoes", cust.watch, storeBuyRefused(cust.watch, ws.id), func() string {
		switch {
		case len(sentOf(cust.watch.Sent(), botclient.OpRequestPrivateStoreBuy)) == 0:
			return fmt.Sprintf("no RequestPrivateStoreBuy (rule %q)", cust.bot.Status().Rule)
		case !cust.wields(leatherShoes):
			return fmt.Sprintf("shoes not worn (carried %d)", cust.carries(leatherShoes))
		}
		return ""
	})
	for _, p := range sentOf(cust.watch.Sent(), botclient.OpRequestPrivateStoreBuy) {
		if p.Target != ws.id {
			t.Errorf("%s bought from %d, want %s's store %d", cust.name, p.Target, ws.name, ws.id)
		}
	}

	// 2. The buy store: the customer sells it the texture it lacks.
	gmGive(t, ctx, gm, cust, shoesTexture, 1)
	awaitStore(t, ctx, ws, storeModeBuy, 1, 5*time.Minute)
	untilServed(t, ctx, cust.name+" sells the workshop a texture", cust.watch, storeSellRefused(cust.watch, ws.id), func() string {
		switch {
		case len(sentOf(cust.watch.Sent(), botclient.OpRequestPrivateStoreSell)) == 0:
			return fmt.Sprintf("no RequestPrivateStoreSell (rule %q)", cust.bot.Status().Rule)
		case cust.carries(shoesTexture) != 0:
			return fmt.Sprintf("texture still carried (%d)", cust.carries(shoesTexture))
		}
		return ""
	})
	waitFor(t, ctx, ws.name+" holds both textures", func() bool { return ws.carries(shoesTexture) == 2 })

	// 3. The workshop: the customer orders its gloves with its own
	// materials.
	awaitStore(t, ctx, ws, storeModeCraft, 2, 5*time.Minute)
	gmGive(t, ctx, gm, cust, glovesTexture, 3)
	gmGive(t, ctx, gm, cust, animalSkin, 24)
	gmGive(t, ctx, gm, cust, suede, 3)
	untilServed(t, ctx, cust.name+" orders its gloves", cust.watch, orderRefused(cust.watch, ws.id), func() string {
		switch {
		case len(sentOf(cust.watch.Sent(), opMakeItem)) == 0:
			return fmt.Sprintf("no RequestRecipeShopMakeItem (rule %q)", cust.bot.Status().Rule)
		case !cust.wields(leatherGloves):
			return fmt.Sprintf("gloves not worn (carried %d, textures %d)", cust.carries(leatherGloves), cust.carries(glovesTexture))
		}
		return ""
	})
	for _, p := range sentOf(cust.watch.Sent(), opMakeItem) {
		if p.Target != ws.id {
			t.Errorf("%s ordered at %d, want %s's workshop %d", cust.name, p.Target, ws.name, ws.id)
		}
	}
	if got := modeNames(storeModes(ws)); !strings.HasPrefix(got, "sell,buy,workshop") {
		t.Errorf("%s opened stores %s, want sell, buy, then workshop", ws.name, got)
	}
}

// marketCustomer runs a customer of account, a Human Fighter on board,
// recalled next to the workshop ws.
func marketCustomer(t *testing.T, ctx context.Context, tg *Target, gm *GMClient, account string, travel *botclient.TravelMap, board *botclient.StoreRegistry, ws *farmer) *farmer {
	t.Helper()
	f := runWatched(t, ctx, tg, account, botSetup{
		class: &botclient.HumanFighter,
		persona: func() botclient.Persona {
			p := botclient.DefaultPersona()
			p.IdleChance = 0
			customerPersona(&p)
			return p
		},
		brain: onBoard(travel, board),
	})
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(f.visits())
		}
	})
	gmTo(t, ctx, gm, ws)
	recallBot(t, ctx, tg, gm, f.name)
	return f
}

// modeNames names store modes for a failure.
func modeNames(m []uint8) string {
	var s []string
	for _, x := range m {
		switch x {
		case storeModeSell:
			s = append(s, "sell")
		case storeModeBuy:
			s = append(s, "buy")
		case storeModeCraft:
			s = append(s, "workshop")
		default:
			s = append(s, fmt.Sprint(x))
		}
	}
	return strings.Join(s, ",")
}

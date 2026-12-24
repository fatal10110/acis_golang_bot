package e2e

import (
	"context"
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The crafter market scenarios (#799, docs/crafter-market.md): a workshop
// bot and its customers share one market board, as the bots of one
// process do (D53).
//
// TestLiveMarketWorkshop's recipes, both dwarven of Create Item level 1
// (recipes.xml): Hard Leather Shirt (recipe 66, scroll 2173) makes a Hard
// Leather Shirt (27) of three Hard Leather Shirt Textures (1927, a drop no
// merchant sells), 110 Animal Skins (1867) and 55 Animal Bones (1868) for
// 72 MP; Hard Leather Gaiters (recipe 67, scroll 2174) makes Hard Leather
// Gaiters (33) of three Hard Leather Gaiters Textures (1929), 55 Animal
// Skins and 55 Animal Bones for 72 MP. A merchant sells the shirt at 40590
// and the gaiters at 25300, so the workshop's sell store lists the shirt
// under 40590.
const (
	shirtRecipe    int32 = 66
	shirtScroll    int32 = 2173
	hardShirt      int32 = 27
	shirtTexture   int32 = 1927
	gaitersRecipe  int32 = 67
	gaitersScroll  int32 = 2174
	hardGaiters    int32 = 33
	gaitersTexture int32 = 1929
	animalSkin     int32 = 1867
	animalBone     int32 = 1868
	boneShield     int32 = 625
	// marketSession is a workshop store session: the sell, buy and
	// workshop sessions of one town spell, in turn, fit a scenario.
	marketSession = 150 * time.Second
	// marketPerTown is the board's places per town: two, so one is
	// reserved for workshops (D57 Q10), as bots swarm -workshops builds it.
	marketPerTown = 2
	// workshopLevel gives the workshop the max MP of both recipes (72).
	workshopLevel = 20
	// workshopAdena pays the town spell's warehouse visits and the buy
	// store two textures past the floor (10000).
	workshopAdena int32 = 20000
	// customerLevel and the worn Falchion, Bone Shield, Squire's Shirt and
	// Squire's Pants make the shirt the customer's gear goal, then the
	// gaiters once it wears the shirt (TestMarketScenarioGoals).
	customerLevel int32 = 15
	// productMarkup is the workshop's sell store markup, in percent of a
	// product's reference price (D57 bounds it to 90-120): the shirt's
	// 40590 is the merchant's price, so the store lists it at 40589.
	productMarkup = 110
	// customerAdena is exactly the gear floor (10000) and the store's shirt
	// price (40589): the shirt is bought at the store or nowhere, and what
	// it leaves pays no merchant's piece, only the workshop's fee for the
	// gaiters (2 % of their reference price 23000) past the reserve.
	customerAdena int32 = 50589
	// customerCooldown is the customers' MarketPolicy.Cooldown, a persona
	// default (D6): each visit's clicks still pass the frame pacer.
	customerCooldown = 30 * time.Second
	// The GM's view of a private store's mode (CharInfo.StoreType).
	storeModeSell, storeModeBuy, storeModeCraft uint8 = 1, 3, 5
	// opMakeItem is RequestRecipeShopMakeItem, a workshop order.
	opMakeItem = opcode.GameClientRequestRecipeShopMakeItem
	// opRecipeBookDestroy is RequestRecipeBookDestroy: the recipe id, an
	// int32, leaves the book (clientpackets/recipe.go).
	opRecipeBookDestroy byte = opcode.GameClientRequestRecipeBookDestroy
	// forgetAnswer bounds the wait for the book page a deleted recipe's
	// RequestRecipeBookDestroy brings.
	forgetAnswer = 15 * time.Second
)

// marketTI keeps the market scenarios that open bot stores in Talking
// Island village from running at once: a customer peeks at any store in
// sight.
var marketTI sync.Mutex

// marketBoard is the process's market board: the store registry every bot
// of a scenario shares as both its store places and its market (cmd/bots
// storeOptions.registry).
func marketBoard(travel *botclient.TravelMap) *botclient.StoreRegistry {
	return botclient.NewStoreRegistry(travel.Towns(), travel, marketPerTown, storeSpacing)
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
// session, and Retry short between them; its products sell at one markup,
// productMarkup. The GM sets Create Item, so it
// needs no trainer; it buys nothing at a merchant and wears nothing new,
// so the products it is given stay products. Every value is a persona
// default (D6), not a safety limit. It buys no supplies either: no shots
// spend the adena its warehouse visits and buy store need.
func workshopPersona(session time.Duration) botclient.Persona {
	p := botclient.WorkshopPersona()
	p.LearnSkills, p.Trainers = map[int32][]int32{}, map[int32][]int32{}
	p.Shop, p.Gear, p.Newbie = botclient.ShopPolicy{}, botclient.GearPolicy{Classes: []botclient.GearClass{}}, botclient.NewbiePolicy{}
	p.Supply = botclient.SupplyPolicy{}
	p.IdleChance = 0
	p.Workshop.ProductMarkupMin, p.Workshop.ProductMarkupMax = productMarkup, productMarkup
	p.Workshop.TownMin, p.Workshop.TownMax = time.Hour, time.Hour
	p.Store.SessionMin, p.Store.SessionMax, p.Store.Retry = session, session, 20*time.Second
	return p
}

// customerPersona is a customer of the market: DefaultPersona with no
// supplies to buy (no restock, shots or trip targets), so the adena past
// its gear floor is what the market errand spends, no merchant walk
// (Shop.Reach 0: a merchant in sight only), no trainer, newbie buffs,
// class change or idle drift. A merchant in sight still sells it the gear
// its adena past the floor pays.
// It buys gear at stores and orders at workshops at the defaults, but leaves
// a store's owner alone for customerCooldown, not ten minutes, after a
// visit: the scenario's three stores are one owner's, minutes apart.
func customerPersona(p *botclient.Persona) {
	p.Market.Cooldown = customerCooldown
	p.Shop.Reach = 0
	p.LearnSkills, p.Trainers = map[int32][]int32{}, map[int32][]int32{}
	p.Newbie = botclient.NewbiePolicy{}
	p.ClassChange.Builds = map[int32]int32{}
	p.Shop.Restock, p.Shop.Soulshots, p.Shop.Spiritshots = nil, botclient.ShotStock{}, botclient.ShotStock{}
	p.Supply = botclient.SupplyPolicy{}
}

// runWorkshop runs the workshop of account, a Dwarven Fighter on board,
// recalled to at with the GM, and teaches it recipes: the GM sets its level
// and Create Item level, gives it adena, then, once its town spell read
// the recipe book, the scroll of every recipe the book lacks, and waits
// until the book holds them all. An earlier run's carried items of trim
// are destroyed first.
func runWorkshop(t *testing.T, ctx context.Context, tg *Target, gm *GMClient, account string, s workshopSetup) *farmer {
	t.Helper()
	// Its adena and shots too: an earlier run's sales and buys.
	trim := maps.Clone(s.trim)
	trim[adena], trim[soulshotNG] = 0, 0
	trimCarried(t, ctx, tg, account, &botclient.DwarvenFighter, trim)
	parkAt(t, ctx, tg, gm, account, &botclient.DwarvenFighter, s.at, s.forget...)
	f := runWatched(t, ctx, tg, account, botSetup{
		class:   &botclient.DwarvenFighter,
		persona: func() botclient.Persona { return workshopPersona(s.session) },
		brain:   onBoard(s.travel, s.board),
		session: s.sessionBrain,
	})
	gmTeleport(t, ctx, gm, s.at)
	recallBot(t, ctx, tg, gm, f.name)
	// The level first: a level up rewards the Create Item level of the new
	// level, which would undo a higher one set before it.
	var cmds []string
	if s.level > 0 {
		cmds = append(cmds, fmt.Sprintf("set level %d", s.level))
	}
	cmds = append(cmds, fmt.Sprintf("skill set %d %d", createItem, s.createItem))
	gmOn(t, ctx, gm, f, cmds...)
	if s.adena > 0 {
		gmGiveAdena(t, ctx, gm, f, s.adena)
	}
	waitFor(t, ctx, f.name+" reads its recipe book", func() bool {
		_, read := dwarvenBook(f)
		return read
	})
	known, _ := dwarvenBook(f)
	for _, r := range s.recipes {
		if !slices.Contains(known, r.id) {
			gmGive(t, ctx, gm, f, r.scroll, 1)
		}
	}
	waitFor(t, ctx, f.name+" registers its recipes", func() bool {
		known, _ := dwarvenBook(f)
		return !slices.ContainsFunc(s.recipes, func(r workshopRecipe) bool { return !slices.Contains(known, r.id) })
	})
	t.Logf("%s works at %v with recipes %v", f.name, f.bot.Status().Position, s.recipes)
	return f
}

// dwarvenBook is the dwarven recipe book f last read, and whether it read
// one.
func dwarvenBook(f *farmer) ([]int32, bool) {
	var last []int32
	read := false
	for _, e := range f.watch.Seen(0) {
		if l, ok := e.Event.(botclient.RecipeBookItemList); ok && l.Dwarven {
			last, read = l.Recipes, true
		}
	}
	return last, read
}

// parkAt enters account's character of class as a scripted client before
// its bot does, has the GM recall it to at and logs it out there: a bot's
// town spell begins where it logs in (its private requests' anchor), so
// the workshop's must begin at its scenario's place, not where an earlier
// run left it. It first deletes the recipes of forget from its book
// (RequestRecipeBookDestroy), which an earlier run taught it.
func parkAt(t *testing.T, ctx context.Context, tg *Target, gm *GMClient, account string, class *botclient.StartingClass, at botclient.Point, forget ...int32) {
	t.Helper()
	c, err := tg.EnterWhenFree(ctx, account, character(t, account, class), nil)
	if err != nil {
		t.Fatal(err)
	}
	logoutAtEnd(t, c)
	tg.Own(c.Self.Name, c.Self.ObjectID)
	for _, id := range forget {
		if err := c.Send(ctx, binary.LittleEndian.AppendUint32([]byte{opRecipeBookDestroy}, uint32(id))); err != nil {
			t.Fatal(err)
		}
		// A recipe the book holds goes with its page sent again; one it
		// lacks is dropped without a word (network/recipe.go destroyRecipe).
		if _, err := c.Await(ctx, forgetAnswer, func(ev botclient.Event) bool {
			l, ok := ev.(botclient.RecipeBookItemList)
			return ok && !slices.Contains(l.Recipes, id)
		}); err == nil {
			t.Logf("%s forgot recipe %d", c.Self.Name, id)
		}
	}
	gmTeleport(t, ctx, gm, at)
	// The recall moves the character; it shows (the GM's CharInfo) only
	// once its client appears, as the bot's does after a teleport.
	if err := gm.Command(ctx, "recall "+c.Self.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Await(ctx, EntryTimeout, teleportOf(c.Self.ObjectID)); err != nil {
		t.Fatalf("park %s at %v: %v", c.Self.Name, at, err)
	}
	if err := c.Send(ctx, botwire.EncodeAppearing()); err != nil {
		t.Fatal(err)
	}
	if _, err := gm.Await(ctx, EntryTimeout, charInfoNamed(c.Self.Name)); err != nil {
		t.Fatalf("park %s: the GM sees it recalled: %v", c.Self.Name, err)
	}
	lctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := c.Logout(lctx); err != nil {
		t.Fatalf("park %s: logout: %v", c.Self.Name, err)
	}
	c.Close()
	t.Logf("%s parked at %v", c.Self.Name, at)
}

// workshopSetup is how runWorkshop readies a workshop.
type workshopSetup struct {
	travel  *botclient.TravelMap
	board   *botclient.StoreRegistry
	at      botclient.Point
	session time.Duration
	// sessionBrain builds the brain of each of the workshop's sessions (botSetup.session); nil
	// is the present brain. session above is the length of a store session, not a brain's.
	sessionBrain botclient.SessionBrainFunc
	// level, when above 0, and createItem are the levels the GM sets.
	level, createItem int32
	adena             int32
	recipes           []workshopRecipe
	trim              map[int32]int
	// forget are recipes an earlier run taught the workshop that the
	// scenario has it learn (parkAt).
	forget []int32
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
// store of mode as its opening after the first after ones, logging the
// workshop's rule as it changes and its store packets both ways
// (storeTrace).
func awaitStore(t *testing.T, ctx context.Context, ws *farmer, mode uint8, after int, d time.Duration) {
	t.Helper()
	rule := ""
	sent, seen := len(ws.watch.Sent()), ws.watch.Len()
	waitForBy(t, ctx, fmt.Sprintf("%s opens a store of mode %d", ws.name, mode), time.Now().Add(d), func() bool {
		if r := ws.bot.Status().Rule; r != rule {
			t.Logf("%s: rule %q -> %q (stores %s)", ws.name, rule, r, modeNames(storeModes(ws)))
			rule = r
		}
		sent, seen = storeTrace(t, ws, sent, seen)
		m := storeModes(ws)
		return slices.Contains(m[min(after, len(m)):], mode)
	})
	t.Logf("%s opened a store of mode %d at %v (stores %s)", ws.name, mode, ws.bot.Status().Position, modeNames(storeModes(ws)))
}

// storeTraceOps are the client packets of a store session: the action use
// that sits, stands or opens a workshop, and the sell, buy and workshop
// store packets.
var storeTraceOps = []byte{
	opcode.GameClientRequestActionUse,
	opcode.GameClientRequestPrivateStoreManageSell,
	opcode.GameClientSetPrivateStoreListSell,
	opcode.GameClientRequestPrivateStoreQuitSell,
	opcode.GameClientSetPrivateStoreMsgSell,
	opcode.GameClientRequestPrivateStoreManageBuy,
	opcode.GameClientSetPrivateStoreListBuy,
	opcode.GameClientRequestPrivateStoreQuitBuy,
	opcode.GameClientSetPrivateStoreMsgBuy,
	opcode.GameClientRequestRecipeShopMessageSet,
	opcode.GameClientRequestRecipeShopListSet,
	opcode.GameClientRequestRecipeShopManageQuit,
}

// storeTrace logs ws's store packets sent from index sent on and the store
// replies read from index seen on, and returns the next indexes: what a
// session the bot never opened leaves to read.
func storeTrace(t *testing.T, ws *farmer, sent, seen int) (int, int) {
	t.Helper()
	out := ws.watch.Sent()
	for _, s := range out[min(sent, len(out)):] {
		if slices.Contains(storeTraceOps, s.Op) {
			t.Logf("%s sent %s 0x%02x % x", ws.name, s.At.Format("15:04:05.000"), s.Op, s.Payload[:min(len(s.Payload), 64)])
		}
	}
	in := ws.watch.Seen(seen)
	for _, e := range in {
		switch v := e.Event.(type) {
		case botwire.PrivateStoreManageListSell:
			t.Logf("%s read %s %T: candidates %s, listed %s", ws.name, e.At.Format("15:04:05.000"), v, storeItems(v.Candidates), storeItems(v.Listed))
		case botwire.RecipeShopManageList, botwire.PrivateStoreManageListBuy, botwire.ActionFailed:
			t.Logf("%s read %s %T", ws.name, e.At.Format("15:04:05.000"), v)
		case botwire.SystemMessage:
			t.Logf("%s read %s system message %d", ws.name, e.At.Format("15:04:05.000"), v.ID)
		case botwire.ChangeWaitType:
			if v.ObjectID == ws.id {
				t.Logf("%s read %s wait type %d", ws.name, e.At.Format("15:04:05.000"), v.Type)
			}
		}
	}
	return len(out), seen + len(in)
}

// storeItems names items as template x count (object id).
func storeItems(items []botwire.StoreItem) string {
	var b strings.Builder
	for _, it := range items {
		fmt.Fprintf(&b, "%d x%d (%d) ", it.TemplateID, it.Count, it.ObjectID)
	}
	return b.String()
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
// sections 5 and 7). The GM teaches a Dwarven Fighter workshop the shirt
// and gaiters recipes and gives it one shirt and one shirt texture of the
// three the shirt takes. Its town spell opens, in turn: a sell store
// listing the shirt (a learned target's product), which a level-15 Human
// Fighter customer in a Squire's Shirt buys and wears; a buy store wanting
// the two missing textures, which the customer, given them as junk, sells
// it; and a workshop listing both recipes, where the customer, given the
// gaiters' materials, orders its gaiters and wears them. Store sessions
// are marketSession long, so it takes about ten minutes.
func TestLiveMarketWorkshop(t *testing.T) {
	t.Parallel()
	liveMarketWorkshop(t, "mkw", armPresent)
}

// TestLiveMarketWorkshopHunterMarket is TestLiveMarketWorkshop with the customer the hunter at the
// market on the present brain (#1163); the workshop is the present brain's.
func TestLiveMarketWorkshopHunterMarket(t *testing.T) {
	t.Parallel()
	liveMarketWorkshop(t, "mkw", armMarketPresent)
}

// TestLiveMarketWorkshopMarketNewBrain is TestLiveMarketWorkshopHunterMarket with the customer on
// the new brain.
func TestLiveMarketWorkshopMarketNewBrain(t *testing.T) {
	t.Parallel()
	liveMarketWorkshop(t, "mkw", armMarketNewBrain)
}

// liveMarketWorkshop is the scenario of TestLiveMarketWorkshop for a customer of arm, an account
// of the group beside the arm's suffix.
func liveMarketWorkshop(t *testing.T, group string, arm supplyArm) {
	t.Helper()
	liveMarketWorkshopOn(t, group, arm, nil)
}

// liveMarketWorkshopOn is liveMarketWorkshop with the workshop on the brain wsBrain builds, nil
// the present brain's (#1164, docs/new-brain/live-workshop.md).
func liveMarketWorkshopOn(t *testing.T, group string, arm supplyArm, wsBrain botclient.SessionBrainFunc) {
	t.Helper()
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &marketTI)
	ctx := scenarioCtx(t, 14*time.Minute)
	travel, items := townData(t, tg)
	board := marketBoard(travel)
	gm := enterGM(t, ctx, tg)
	wsAcc, _ := tg.Account(group, 1)
	custAcc, _ := tg.Account(group+arm.suffix, 2)
	mats := []int32{shirtTexture, gaitersTexture, animalSkin, animalBone, hardShirt, hardGaiters}
	strip(t, ctx, tg, gm, with(items, append(slices.Clone(consumables), mats...)...), custAcc, &botclient.HumanFighter,
		stripEnd{adena: customerAdena, level: customerLevel}, falchion, boneShield, squiresShirt, squiresPants)
	capCarried(t, ctx, tg, custAcc, &botclient.HumanFighter, map[int32]int32{adena: customerAdena, shirtTexture: 0, gaitersTexture: 0, animalSkin: 0, animalBone: 0})

	ws := runWorkshop(t, ctx, tg, gm, wsAcc, workshopSetup{
		travel: travel, board: board, at: nearKeeper, session: marketSession, sessionBrain: wsBrain,
		level: workshopLevel, createItem: 1, adena: workshopAdena,
		recipes: []workshopRecipe{{shirtRecipe, shirtScroll}, {gaitersRecipe, gaitersScroll}},
		trim:    map[int32]int{hardShirt: 0, hardGaiters: 0, shirtTexture: 0, gaitersTexture: 0, animalSkin: 0, animalBone: 0, shirtScroll: 0, gaitersScroll: 0},
	})
	gmGive(t, ctx, gm, ws, hardShirt, 1)
	gmGive(t, ctx, gm, ws, shirtTexture, 1)

	// 1. The sell store: the customer, recalled to it once open, buys the
	// shirt and wears it.
	awaitStore(t, ctx, ws, storeModeSell, 0, 6*time.Minute)
	cust := marketCustomerOn(t, ctx, tg, arm, gm, custAcc, travel, board, ws)
	untilServed(t, ctx, cust.name+" buys the workshop's shirt", cust.watch, storeBuyRefused(cust.watch, ws.id), func() string {
		switch {
		case len(sentOf(cust.watch.Sent(), botclient.OpRequestPrivateStoreBuy)) == 0:
			return fmt.Sprintf("no RequestPrivateStoreBuy (rule %q)", cust.bot.Status().Rule)
		case !cust.wields(hardShirt):
			return fmt.Sprintf("shirt not worn (carried %d)", cust.carries(hardShirt))
		}
		return ""
	})
	for _, p := range sentOf(cust.watch.Sent(), botclient.OpRequestPrivateStoreBuy) {
		if p.Target != ws.id {
			t.Errorf("%s bought from %d, want %s's store %d", cust.name, p.Target, ws.name, ws.id)
		}
	}

	// 2. The buy store: the customer sells it the textures it lacks.
	gmGive(t, ctx, gm, cust, shirtTexture, 2)
	awaitStore(t, ctx, ws, storeModeBuy, 1, 5*time.Minute)
	untilServed(t, ctx, cust.name+" sells the workshop its textures", cust.watch, storeSellRefused(cust.watch, ws.id), func() string {
		switch {
		case len(sentOf(cust.watch.Sent(), botclient.OpRequestPrivateStoreSell)) == 0:
			return fmt.Sprintf("no RequestPrivateStoreSell (rule %q)", cust.bot.Status().Rule)
		case cust.carries(shirtTexture) != 0:
			return fmt.Sprintf("textures still carried (%d)", cust.carries(shirtTexture))
		}
		return ""
	})
	waitFor(t, ctx, ws.name+" holds the three textures", func() bool { return ws.carries(shirtTexture) == 3 })

	// 3. The workshop: the customer orders its gaiters with its own
	// materials.
	awaitStore(t, ctx, ws, storeModeCraft, 2, 5*time.Minute)
	gmGive(t, ctx, gm, cust, gaitersTexture, 3)
	gmGive(t, ctx, gm, cust, animalSkin, 55)
	gmGive(t, ctx, gm, cust, animalBone, 55)
	untilServed(t, ctx, cust.name+" orders its gaiters", cust.watch, orderRefused(cust.watch, ws.id), func() string {
		switch {
		case len(sentOf(cust.watch.Sent(), opMakeItem)) == 0:
			return fmt.Sprintf("no RequestRecipeShopMakeItem (rule %q)", cust.bot.Status().Rule)
		case !cust.wields(hardGaiters):
			return fmt.Sprintf("gaiters not worn (carried %d, textures %d)", cust.carries(hardGaiters), cust.carries(gaitersTexture))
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

// capCarried enters account's character of class as a scripted client
// before its bot does and destroys what it carries of each template of
// most past most's count, so an earlier run's earnings or leftovers do not
// change the scenario's premise, then logs out.
func capCarried(t *testing.T, ctx context.Context, tg *Target, account string, class *botclient.StartingClass, most map[int32]int32) {
	t.Helper()
	c, err := tg.EnterWhenFree(ctx, account, character(t, account, class), nil)
	if err != nil {
		t.Fatal(err)
	}
	logoutAtEnd(t, c)
	tg.Own(c.Self.Name, c.Self.ObjectID)
	inv := make(map[int32]botclient.Item)
	list, err := c.Await(ctx, time.Minute, func(ev botclient.Event) bool {
		_, ok := ev.(botclient.ItemList)
		return ok
	})
	if err != nil {
		t.Fatalf("cap %s: its ItemList: %v", c.Self.Name, err)
	}
	applyInventory(inv, list)
	for _, tmpl := range slices.Sorted(maps.Keys(most)) {
		for _, id := range slices.Sorted(maps.Keys(inv)) {
			it, want := inv[id], most[tmpl]
			if it.TemplateID != tmpl || carriedOf(inv, tmpl) <= want {
				continue
			}
			n := min(it.Count, carriedOf(inv, tmpl)-want)
			if err := c.Send(ctx, botwire.EncodeRequestDestroyItem(id, n)); err != nil {
				t.Fatal(err)
			}
			left := carriedOf(inv, tmpl) - n
			ev, err := c.Await(ctx, time.Minute, func(ev botclient.Event) bool {
				applyInventory(inv, ev)
				if m, ok := ev.(botclient.SystemMessage); ok && slices.Contains(destroyRefusals, m.ID) {
					return true
				}
				return carriedOf(inv, tmpl) == left
			})
			if err != nil || carriedOf(inv, tmpl) != left {
				t.Fatalf("cap %s: destroy %d of %+v: %T%+v, %v", c.Self.Name, n, it, ev, ev, err)
			}
		}
		t.Logf("%s carries %d of %d", c.Self.Name, carriedOf(inv, tmpl), tmpl)
	}
	lctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := c.Logout(lctx); err != nil {
		t.Fatalf("cap %s: logout: %v", c.Self.Name, err)
	}
	c.Close()
}

// marketCustomerOn runs a customer of account and arm, a Human Fighter on board that
// keeps its class, recalled next to the workshop ws. The GM runs cmds on it
// first, where it logged in, out of the store's sight.
// Its persona is the arm's customer (supplyArm.customer) and its brain the arm's.
// An arm's customer plays the branch 1 of its class: an unpinned base class draws its line from the
// hash of the account and the role (CompileBuild), so a new account could draw the Rogue and the
// Hawkeye line, which wears a bow and no shield, and the gear scenario would then ask for what the
// customer's line does not wear; the zero arm stays as it was.
func marketCustomerOn(t *testing.T, ctx context.Context, tg *Target, arm supplyArm, gm *GMClient, account string, travel *botclient.TravelMap, board *botclient.StoreRegistry, ws *farmer, cmds ...string) *farmer {
	t.Helper()
	f := runWatched(t, ctx, tg, account, botSetup{
		class:   &botclient.HumanFighter,
		persona: arm.customer(),
		brain: func(cfg *botclient.BrainConfig) {
			onBoard(travel, board)(cfg)
			if arm.persona != nil {
				cfg.Branch = 1
			}
		},
		session: arm.session,
	})
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(f.visits())
		}
	})
	if len(cmds) > 0 {
		gmOn(t, ctx, gm, f, cmds...)
	}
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

package e2e

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

const (
	// projectSession is the project workshop's store session: longer than
	// the scenario, so its workshop listing stays on the board from the
	// farmer's first town visit to its second; the hand-over's claim ends
	// it at once (ruleHandoverStore).
	projectSession = 25 * time.Minute
	// projectAdena pays the farmer's warehouse fees and the workshop's fee
	// for the shirt (2 % of its reference price 36900) past the gear floor
	// (10000), and no merchant's shirt (40590).
	projectAdena int32 = 20000
	// tripShed is the weight the project farmer's trip in town hook says a
	// town visit hands off (SupplyPolicy.HandOff): past ShedMin of any
	// weight limit, so every supply trip gap at its spot sends it to town,
	// as a load of loot to sell does a farmer.
	tripShed int64 = 1 << 20
	// projectVisits bounds the farmer's way from its spot to the second
	// visit's hand-over: the supply trip gap (10 minutes, supplytrip.go),
	// the walk to town, then warehouse opens MinOpenGap apart and the
	// trade.
	projectVisits = 15 * time.Minute
	// townTrace is how near its town the farmer's packets are traced: the
	// warehouse keeper and the workshop stand within it.
	townTrace = 4000
)

// projectFarmerPersona is the project farmer's: a customer of the market
// (customerPersona) farming the newbie spots next to Talking Island's
// village (lowSpots, errandsOff) with the recipe project option on
// (DefaultProjectPolicy, D56). Its one supply trip cause is the weight its
// trip in town hook hands off (tripShed, past ReturnLoad and ShedMin of
// handOffLoad), so it goes to town once per supply trip gap. It carries no
// potion, sells nothing and loots only what it fought for (memberPersona).
// Every value is a persona default (D6), not a safety limit.
func projectFarmerPersona() botclient.Persona {
	p := botclient.DefaultPersona()
	p.IdleChance = 0
	customerPersona(&p)
	lowSpots(&p)
	errandsOff(&p)
	p.Potions = nil
	p.Loot.Ground = botclient.GroundNone
	p.Shop.SellAt = 0
	p.Project = botclient.DefaultProjectPolicy()
	p.Supply.ReturnLoad, p.Supply.ShedMin = handOffLoad, handOffLoad
	p.Supply.HandOff = func(*botclient.World) int64 { return tripShed }
	return p
}

// TestLiveMarketProject plays a recipe project from scroll to product
// (#799 scenario 3, docs/crafter-market.md section 7.4, D56). A level-15
// Human Fighter farmer in a Squire's Shirt, given the Hard Leather Shirt
// scroll it cannot use, starts a project of the shirt (a gear upgrade),
// and its first town visit from a newbie spot deposits the scroll in its
// private warehouse: the chain lacks its ingredients. The GM then gives it
// the ingredients. Its second visit, a supply trip gap later, finds the
// chain complete and a board workshop in town that could register the
// scroll, a Dwarven Fighter of Create Item level 1 knowing only the gaiters
// recipe: it withdraws the scroll, posts the hand-over, the workshop claims
// it, ends its store session, takes the scroll by trade and learns the
// recipe, and its next workshop session lists it, where the farmer orders
// its shirt with its own ingredients and wears it. The supply trip gap
// makes it a twenty-minute scenario.
func TestLiveMarketProject(t *testing.T) {
	t.Parallel()
	liveMarketProject(t, armPresent)
}

// liveMarketProject is the scenario of TestLiveMarketProject with the workshop and the farmer on
// the arm's brain (the arm's session; its persona is the scenario's own), the farmer an account
// of the group beside the arm's suffix.
func liveMarketProject(t *testing.T, arm supplyArm) {
	tg := Live(t, NeedGM, NeedDatapack)
	alone(t, &marketTI)
	alone(t, &newbieSpots)
	ctx := scenarioCtx(t, 26*time.Minute)
	travel, items := townData(t, tg)
	spots := spotRegistry(t, tg)
	board := marketBoard(travel)
	gm := enterGM(t, ctx, tg)
	wsAcc, _ := tg.Account("mkp", 1)
	farmAcc, _ := tg.Account("mkp"+arm.suffix, 2)
	mats := []int32{shirtScroll, shirtTexture, animalSkin, animalBone, hardShirt}
	strip(t, ctx, tg, gm, with(items, append(slices.Clone(consumables), mats...)...), farmAcc, &botclient.HumanFighter,
		stripEnd{at: nearKeeper, adena: projectAdena, level: customerLevel}, falchion, boneShield, squiresShirt, squiresPants)
	capCarried(t, ctx, tg, farmAcc, &botclient.HumanFighter, map[int32]int32{adena: projectAdena, shirtScroll: 0, shirtTexture: 0, animalSkin: 0, animalBone: 0})

	ws := runWorkshop(t, ctx, tg, gm, wsAcc, workshopSetup{
		travel: travel, board: board, at: nearKeeper, session: projectSession, sessionBrain: arm.session,
		level: workshopLevel, createItem: 1, adena: workshopAdena,
		recipes: []workshopRecipe{{gaitersRecipe, gaitersScroll}}, forget: []int32{shirtRecipe},
		trim: map[int32]int{hardShirt: 0, hardGaiters: 0, shirtTexture: 0, gaitersTexture: 0, animalSkin: 0, animalBone: 0, shirtScroll: 0, gaitersScroll: 0},
	})
	if known, _ := dwarvenBook(ws); slices.Contains(known, shirtRecipe) {
		t.Fatalf("%s knows the shirt recipe %d already (book %v): the hand-over needs a workshop that learns it", ws.name, shirtRecipe, known)
	}

	f := runWatched(t, ctx, tg, farmAcc, botSetup{
		class:   &botclient.HumanFighter,
		persona: projectFarmerPersona,
		session: arm.session,
		brain: func(cfg *botclient.BrainConfig) {
			onBoard(travel, board)(cfg)
			cfg.Spots = spots
		},
	})
	t.Cleanup(func() {
		if t.Failed() {
			t.Log(f.digest())
			t.Log(f.visits())
		}
	})
	gmTo(t, ctx, gm, f)
	gmGive(t, ctx, gm, f, shirtScroll, 1)
	waitFor(t, ctx, f.name+" starts a project of the shirt", func() bool {
		p := f.bot.Status().Project
		return p != nil && p.Recipe == shirtRecipe
	})
	awaitStore(t, ctx, ws, storeModeCraft, 0, 5*time.Minute)

	// note logs the farmer's rule, spot and walk as they change, with its
	// load and position, and its warehouse packets (warehouseTrace).
	var last string
	var sent, seen int
	note := func() string {
		sent, seen = warehouseTrace(t, f, sent, seen)
		st := f.bot.Status()
		rule := st.Rule
		if rule == "loot" {
			// The fight's drops: farming.
			rule = "farm"
		}
		now := fmt.Sprintf("rule %q spot %q walk %q", rule, st.Spot, st.Walk)
		cur, limit := f.load()
		if now != last {
			last = now
			t.Logf("%s: %s, load %d/%d at %v", f.name, now, cur, limit, st.Position)
		}
		return fmt.Sprintf("%s, load %d/%d", now, cur, limit)
	}

	// 1. The first visit deposits the scroll: the chain lacks its
	// ingredients.
	untilServedBy(t, ctx, f.name+" deposits its scroll", time.Now().Add(projectVisits), f.watch, warehouseRefused(f.watch), func() string {
		switch {
		case len(sentOf(f.watch.Sent(), opWHDeposit)) == 0:
			return "no deposit: " + note()
		case f.carries(shirtScroll) != 0:
			return "scroll still carried: " + note()
		}
		return ""
	})
	t.Logf("%s deposited its scroll at %v", f.name, f.bot.Status().Position)

	// 2. The ingredients, then the second visit's hand-over.
	gmTo(t, ctx, gm, f)
	gmGive(t, ctx, gm, f, shirtTexture, 3)
	gmGive(t, ctx, gm, f, animalSkin, 110)
	gmGive(t, ctx, gm, f, animalBone, 55)
	gmTeleport(t, ctx, gm, nearKeeper)
	untilServedBy(t, ctx, ws.name+" learns the shirt from "+f.name+"'s scroll", time.Now().Add(projectVisits), f.watch, warehouseRefused(f.watch), func() string {
		switch known, _ := dwarvenBook(ws); {
		case len(sentOf(f.watch.Sent(), opWHWithdraw)) == 0:
			return "no withdrawal: " + note()
		case !slices.Contains(known, shirtRecipe):
			return fmt.Sprintf("book %v, scroll carried %d, workshop rule %q: %s", known, f.carries(shirtScroll), ws.bot.Status().Rule, note())
		}
		return ""
	})
	if f.carries(shirtScroll) != 0 || ws.carries(shirtScroll) != 0 {
		t.Errorf("scroll carried after the hand-over: %s %d, %s %d", f.name, f.carries(shirtScroll), ws.name, ws.carries(shirtScroll))
	}

	// 3. The order: the shirt of the farmer's own ingredients.
	awaitStore(t, ctx, ws, storeModeCraft, 1, 5*time.Minute)
	untilServedBy(t, ctx, f.name+" orders its shirt", time.Now().Add(5*time.Minute), f.watch, orderRefused(f.watch, ws.id), func() string {
		switch {
		case len(sentOf(f.watch.Sent(), opMakeItem)) == 0:
			return "no RequestRecipeShopMakeItem: " + note()
		case !f.wields(hardShirt):
			return fmt.Sprintf("shirt not worn (carried %d, textures %d)", f.carries(hardShirt), f.carries(shirtTexture))
		}
		return ""
	})
	for _, p := range sentOf(f.watch.Sent(), opMakeItem) {
		if p.Target != ws.id {
			t.Errorf("%s ordered at %d, want %s's workshop %d", f.name, p.Target, ws.name, ws.id)
		}
	}
	if n := f.carries(shirtTexture); n != 0 {
		t.Errorf("%s carries %d shirt textures, want the craft to have taken them", f.name, n)
	}
}

// warehouseTrace logs, while f stands within townTrace of its town, its
// client packets sent from index sent on (but moves and position
// reports) and the pages, warehouse lists, refusals and system messages
// read from index seen on, and returns the next indexes.
func warehouseTrace(t *testing.T, f *farmer, sent, seen int) (int, int) {
	t.Helper()
	out, in := f.watch.Sent(), f.watch.Seen(seen)
	st := f.bot.Status()
	if st.Town == nil {
		return len(out), seen + len(in)
	}
	if dx, dy := int64(st.Position.X-st.Town.X), int64(st.Position.Y-st.Town.Y); dx*dx+dy*dy > townTrace*townTrace {
		return len(out), seen + len(in)
	}
	for _, s := range out[min(sent, len(out)):] {
		if s.Op != 0x01 && s.Op != 0x48 {
			t.Logf("%s sent %s 0x%02x to %d, %d bytes", f.name, s.At.Format("15:04:05.000"), s.Op, s.Target, len(s.Payload))
		}
	}
	for _, e := range in {
		switch v := e.Event.(type) {
		case botclient.NpcHtmlMessage:
			t.Logf("%s read %s page of %d: %q", f.name, e.At.Format("15:04:05.000"), v.ObjectID, v.HTML[:min(len(v.HTML), 600)])
		case botclient.WarehouseDepositList, botclient.WarehouseWithdrawList, botwire.ActionFailed:
			t.Logf("%s read %s %T", f.name, e.At.Format("15:04:05.000"), v)
		case botclient.SystemMessage:
			t.Logf("%s read %s system message %d", f.name, e.At.Format("15:04:05.000"), v.ID)
		}
	}
	return len(out), seen + len(in)
}

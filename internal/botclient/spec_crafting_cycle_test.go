package botclient_test

// The clan crafter's specs (docs/new-brain.md section 2, package crafting,
// rule craft): the cycle of docs/crafting.md section 5, seen from outside. The
// warehouse errand's frames (rule warehouse) are the warehouse feature's: the
// specs play the visit to the keeper to its window and assert the crafter's
// part, which frame the cycle asks for and what it crafts. RequestRecipeBookOpen
// and the warehouse's withdraw and deposit have no decoder in the suite and
// are compared raw with the encoders' bytes (see gearFrame).

import (
	"bytes"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The crafter specs' cast: its clan, the warehouse keeper in sight, the ore
// and the steel the recipe makes of it, and the objects they are.
const (
	craftClan          int32 = 77
	craftKeeper        int32 = 0x20000021
	craftOreObj        int32 = 200
	craftSteelObj      int32 = 300
	craftWarehouseOre  int32 = 0x10000400
	craftLeaderID      int32 = 0x30000002
	craftLeaderName          = "Lead"
	craftCheckEvery          = 5 * time.Minute
	craftWithin              = 2 * time.Minute
	craftRule                = "craft"
	craftWarehouseRule       = "warehouse"
	craftOreTmpl             = botclient.RestMaterial
	craftSteelTmpl           = botclient.CraftProduct
	craftRecipe              = botclient.RestRecipe
	craftWithdrawLink        = "WithdrawC"
	craftDepositLink         = "DepositC"
	// craftReplyBound is the least a craft waits for its answer: the server's
	// answer comes within a second, and the bot gives up on it after five.
	craftReplyBound = 5 * time.Second
)

// craftConfig is a clan crafter's brain: the crafter persona with its draws
// off, the game data of CraftOrderTravel and a craft board.
func craftConfig() botclient.BrainConfig {
	cfg := specConfig()
	cfg.Persona = botclient.CrafterPersona()
	cfg.Persona.IdleChance, cfg.Persona.AutoShots, cfg.Persona.Crafter.CheckJitter = 0, false, 0
	cfg.Persona.Crafter.CheckEvery = craftCheckEvery
	cfg.Travel, cfg.CraftBoard = botclient.CraftOrderTravel(), botclient.NewCraftBoard()
	return cfg
}

// craftBook is the recipe book of a crafter that knows Steel: both pages.
func craftBook() []botclient.Event {
	return []botclient.Event{
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{craftRecipe}},
		botclient.RecipeBookItemList{MaxMP: 100},
	}
}

// craftSelf is the crafter's character: a dwarf of the clan.
func craftSelf() botclient.UserInfo {
	u := me(botclient.DwarvenFighterID, 20, 0)
	u.ClanID = craftClan
	return u
}

// craftEnter enters the crafter with Create Item 1 and the Steel recipe in its
// book, carrying items, the warehouse keeper in sight, and more.
func craftEnter(t *testing.T, cfg botclient.BrainConfig, items []botclient.Item, more ...botclient.Event) *spec {
	t.Helper()
	return craftEnterOf(t, cfg, craftSelf(), craftBook(), items, more...)
}

// craftBurst is the events of a crafter's entry: the character u, its recipe
// book showing the pages given (none: it has not read it yet), its items and
// the warehouse keeper in sight.
func craftBurst(u botclient.UserInfo, book []botclient.Event, items []botclient.Item, more ...botclient.Event) []botclient.Event {
	burst := []botclient.Event{u, knows(botclient.CreateItemSkill)}
	burst = append(burst, book...)
	burst = append(burst,
		botclient.PledgeShowMemberListAll{ClanID: craftClan, Name: "Crafters", Leader: craftLeaderName},
		botclient.ItemList{Items: items},
		botclient.NPCInfo{ObjectID: craftKeeper, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: 100}})
	return append(burst, more...)
}

// craftEnterOf enters the character u, its recipe book showing the pages
// given (none: it has not read it yet).
func craftEnterOf(t *testing.T, cfg botclient.BrainConfig, u botclient.UserInfo, book []botclient.Event, items []botclient.Item, more ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(craftBurst(u, book, items, more...)...)
	return s
}

// craftOre is n Iron Ore as the crafter's stack.
func craftOre(n int32) botclient.Item { return stack(craftOreObj, craftOreTmpl, n) }

// craftDecoded is the frame f decoded, failing the spec when it cannot be.
func (s *spec) craftDecoded(f botclient.Sent) botwire.ClientPacket {
	s.t.Helper()
	p, err := botwire.DecodeClientPacket(f.Frame)
	if err != nil {
		s.t.Fatalf("frame of %q: %v", f.Rule, err)
	}
	return p
}

// craftWant fails the spec unless the next frame rule writes, within the
// bound, is want.
func (s *spec) craftWant(rule string, within time.Duration, want botwire.ClientPacket) botclient.Sent {
	s.t.Helper()
	f := s.gearFrame(rule, within)
	if got := s.craftDecoded(f); !reflect.DeepEqual(got, want) {
		s.t.Fatalf("next frame of %q = %#v, want %#v", rule, got, want)
	}
	return f
}

// craftVisit plays the warehouse errand's visit to the keeper at the clan
// warehouse's link: the click, the target, the talk, the page and the link's
// bypass, then hands the bot the window.
func (s *spec) craftVisit(link string, window botclient.Event) {
	s.t.Helper()
	click := botwire.ClientAction{ObjectID: craftKeeper}
	s.craftWant(craftWarehouseRule, craftWithin, click)
	s.feed(botclient.MyTargetSelected{ObjectID: craftKeeper})
	s.craftWant(craftWarehouseRule, craftWithin, click)
	s.feed(botclient.KeeperPage(craftKeeper))
	s.craftWant(craftWarehouseRule, craftWithin, botwire.ClientRequestBypassToServer{Command: "npc_" + strconv.Itoa(int(craftKeeper)) + "_" + link})
	s.feed(window)
}

// craftWithdrawFrame is the withdrawal of n Iron Ore from the warehouse's
// stack, raw.
func craftWithdrawFrame(n int32) []byte {
	return botwire.EncodeWarehouseRequest(opcode.GameClientSendWarehouseWithdraw, []botwire.WarehouseRow{{Object: craftWarehouseOre, Item: craftOreTmpl, Count: n}})
}

// craftDepositFrame is the deposit of n Steel from the bot's stack, raw.
func craftDepositFrame(n int32) []byte {
	return botwire.EncodeWarehouseRequest(opcode.GameClientSendWarehouseDeposit, []botwire.WarehouseRow{{Object: craftSteelObj, Item: craftSteelTmpl, Count: n}})
}

// craftRaw fails the spec unless the next frame rule writes, within the
// bound, is exactly want; it returns the frame.
func (s *spec) craftRaw(rule string, within time.Duration, want []byte) botclient.Sent {
	s.t.Helper()
	f := s.gearFrame(rule, within)
	if !bytes.Equal(f.Frame, want) {
		s.t.Fatalf("next frame of %q = %x, want %x", rule, f.Frame, want)
	}
	return f
}

// craftMade is the server's answer to a craft: the window of a made item.
func craftMade(status int32) botclient.RecipeItemMakeInfo {
	return botclient.RecipeItemMakeInfo{RecipeID: craftRecipe, Dwarven: true, MP: 70, MaxMP: 100, Status: status}
}

// craftLook plays the cycle's look at the clan warehouse, which holds ore
// Iron Ore.
func (s *spec) craftLook(ore int32) {
	s.t.Helper()
	s.craftVisit(craftWithdrawLink, craftWarehouseList(ore))
}

// craftWarehouseList is the clan warehouse's window holding ore Iron Ore.
func craftWarehouseList(ore int32) botclient.WarehouseWithdrawList {
	l := botclient.WarehouseWithdrawList{Type: botclient.ClanWarehouse}
	if ore > 0 {
		l.Items = []botclient.WarehouseItem{{ObjectID: craftWarehouseOre, TemplateID: craftOreTmpl, Count: ore}}
	}
	return l
}

// craftSteel is n Steel as the crafter's stack.
func craftSteel(n int32) botclient.Item { return stack(craftSteelObj, craftSteelTmpl, n) }

// craftSwap is the inventory update of a craft that used used Iron Ore, of
// left that stack, and made made Steel, of total in the stack (an added
// stack when none was carried).
func craftSwap(used, left, made, total int32, hadSteel bool) botclient.InventoryUpdate {
	ore := botclient.ItemChange{State: botclient.ItemModified, Item: craftOre(left)}
	if left == 0 {
		ore.State = botclient.ItemRemoved
	}
	st := botclient.ItemChange{State: botclient.ItemAdded, Item: craftSteel(total)}
	if hadSteel {
		st.State = botclient.ItemModified
	}
	return botclient.InventoryUpdate{Changes: []botclient.ItemChange{ore, st}}
}

// craftStarted plays a crafter that looked, planned and withdrew ten Iron Ore
// to its first craft: the clan warehouse lists ten ore, the bot carries them
// and the Steel craft is its next frame. It returns the spec and the frame
// of the first craft.
func craftStarted(t *testing.T, cfg botclient.BrainConfig, u botclient.UserInfo) (*spec, botclient.Sent) {
	t.Helper()
	s := craftEnterOf(t, cfg, u, craftBook(), []botclient.Item{stack(100, adenaItem, 1000)})
	s.craftVisit(craftWithdrawLink, craftWarehouseList(10))
	s.craftVisit(craftWithdrawLink, craftWarehouseList(10))
	s.craftRaw(craftWarehouseRule, craftWithin, craftWithdrawFrame(10))
	s.feed(itemGained(craftOreObj, craftOreTmpl, 10))
	return s, s.craftWant(craftRule, craftWithin, botwire.ClientRequestRecipeItemMakeSelf{RecipeID: craftRecipe})
}

// Features: crafting.
//
// A clan crafter's cycle (docs/crafting.md section 5): the check looks at the
// clan warehouse; the plan withdraws the ore it can make steel of, under the
// board's lease, which is held to the withdrawal and free after it; five crafts
// of the recipe, each sent only after the answer to the one before and no
// sooner than CraftGap; the products are deposited, the cycle ends as crafted,
// and the next check comes CheckEvery later, with the crafter's entry on the
// board.
func TestSpecCrafterCycle(t *testing.T) {
	cfg := craftConfig()
	board := cfg.CraftBoard
	s := craftEnter(t, cfg, []botclient.Item{stack(100, adenaItem, 1000)})
	if st := s.d.Bot().Status().Crafter; st == nil || st.Phase != "idle" {
		t.Fatalf("crafter status at entry = %+v, want idle", st)
	}
	s.craftVisit(craftWithdrawLink, craftWarehouseList(10))
	s.craftVisit(craftWithdrawLink, craftWarehouseList(10))
	s.craftRaw(craftWarehouseRule, craftWithin, craftWithdrawFrame(10))
	if !board.HoldsLease(craftClan, selfID, s.now) {
		t.Fatal("the withdrawal went out without the board's lease")
	}
	s.feed(itemGained(craftOreObj, craftOreTmpl, 10))
	craft := botwire.ClientRequestRecipeItemMakeSelf{RecipeID: craftRecipe}
	prev := s.craftWant(craftRule, craftWithin, craft)
	if board.HoldsLease(craftClan, selfID, s.now) {
		t.Fatal("the lease is held after the withdrawal")
	}
	if st := s.d.Bot().Status().Crafter; st.Phase != "make" || st.Chains != 5 {
		t.Fatalf("crafter status while crafting = %+v, want the make phase of five chains", st)
	}
	for i := 1; i <= 5; i++ {
		if i < 5 {
			s.feed(craftMade(botclient.RecipeMadeSuccess))
			f := s.craftWant(craftRule, craftWithin, craft)
			if f.At.Sub(prev.At) < botclient.CraftGap {
				t.Fatalf("craft %d went out %s after the one before, want at least %s", i+1, f.At.Sub(prev.At), botclient.CraftGap)
			}
			prev = f
			continue
		}
		s.feed(craftMade(botclient.RecipeMadeSuccess), craftSwap(10, 0, 5, 5, false))
	}
	s.craftVisit(craftDepositLink, botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Adena: 1000, Items: []botclient.WarehouseItem{{ObjectID: craftSteelObj, TemplateID: craftSteelTmpl, Count: 5}}})
	s.craftRaw(craftWarehouseRule, craftWithin, craftDepositFrame(5))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: craftSteel(5)}}})
	s.framesFor(5 * time.Second)
	st := s.d.Bot().Status().Crafter
	if st.Phase != "idle" || st.Last.Outcome != botclient.CraftCycleCrafted {
		t.Fatalf("crafter status after the deposit = %+v, want idle after a crafted cycle", st)
	}
	es := board.Crafters(craftClan)
	if len(es) != 1 || es[0].Bot != selfID || es[0].CreateItem != 1 || !reflect.DeepEqual(es[0].Recipes, []int32{craftRecipe}) {
		t.Fatalf("board crafters = %+v, want this crafter's entry", es)
	}
	s.gearQuiet(craftWarehouseRule, craftCheckEvery-time.Minute)
	s.craftWant(craftWarehouseRule, 2*time.Minute, botwire.ClientAction{ObjectID: craftKeeper})
}

// Features: crafting.
//
// A craft goes out only after the server's answer to the one before, or the
// reply timeout, and never within CraftGap of it (the server drops a craft
// within its 300 ms ManufactureDelay silently). Every answer to a craft moves
// the cycle on: a made item, a failed roll (message 719, window with status
// failed), the refusal in combat, which comes with no window, and a window of
// another recipe waits as silence does.
func TestSpecCrafterAnswers(t *testing.T) {
	for _, tt := range []struct {
		name  string
		reply []botclient.Event
		gap   time.Duration
	}{
		{"made", []botclient.Event{craftMade(botclient.RecipeMadeSuccess)}, botclient.CraftGap},
		{"a failed roll", []botclient.Event{botclient.SystemMessage{ID: 719}, craftMade(botclient.RecipeMadeFailed)}, botclient.CraftGap},
		{"refused in combat", []botclient.Event{botclient.SystemMessage{ID: 1135}}, botclient.CraftGap},
		{"no answer", nil, craftReplyBound},
		{"another recipe's window", []botclient.Event{botclient.RecipeItemMakeInfo{RecipeID: botclient.CraftHighRecipe, Dwarven: true, Status: botclient.RecipeMadeSuccess}}, craftReplyBound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, first := craftStarted(t, craftConfig(), craftSelf())
			s.feed(tt.reply...)
			next := s.craftWant(craftRule, craftWithin, botwire.ClientRequestRecipeItemMakeSelf{RecipeID: craftRecipe})
			if got := next.At.Sub(first.At); got < tt.gap {
				t.Fatalf("the next craft went out %s after the first, want at least %s", got, tt.gap)
			}
		})
	}
}

// Features: crafting.
//
// The breaker stops a cycle on FailStreak crafts in a row the server refused
// (a window of status failed with no failed roll), or TimeoutStreak crafts
// left unanswered: the cycle ends as tripped, no craft follows, and the next
// check waits BreakerHold, which the Bot keeps for a session that follows.
func TestSpecCrafterBreaker(t *testing.T) {
	for _, tt := range []struct {
		name   string
		crafts int
		reply  []botclient.Event
	}{
		{"unanswered crafts", 3, nil},
		{"refused crafts", 5, []botclient.Event{craftMade(botclient.RecipeMadeFailed)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := craftStarted(t, craftConfig(), craftSelf())
			for i := 1; i < tt.crafts; i++ {
				s.feed(tt.reply...)
				s.craftWant(craftRule, craftWithin, botwire.ClientRequestRecipeItemMakeSelf{RecipeID: craftRecipe})
			}
			s.feed(tt.reply...)
			s.gearQuiet(craftRule, 2*time.Minute)
			st := s.d.Bot().Status().Crafter
			if st.Last.Outcome != botclient.CraftCycleTripped {
				t.Fatalf("crafter status = %+v, want a tripped cycle", st)
			}
			if got := st.BreakerUntil.Sub(st.Last.At); got != 30*time.Minute {
				t.Fatalf("breaker holds for %s, want 30m0s", got)
			}
			s.gearQuiet(craftWarehouseRule, 25*time.Minute)
			s.craftWant(craftWarehouseRule, 10*time.Minute, botwire.ClientAction{ObjectID: craftKeeper})
		})
	}
	t.Run("the hold outlives the session", func(t *testing.T) {
		s, _ := craftStarted(t, craftConfig(), craftSelf())
		for range 2 {
			s.craftWant(craftRule, craftWithin, botwire.ClientRequestRecipeItemMakeSelf{RecipeID: craftRecipe})
		}
		s.gearQuiet(craftRule, 2*time.Minute)
		s.d.End(s.now)
		s.now = s.now.Add(time.Minute)
		s.enter(craftBurst(craftSelf(), craftBook(), []botclient.Item{stack(100, adenaItem, 1000)})...)
		s.gearQuiet(craftWarehouseRule, 20*time.Minute)
		s.craftWant(craftWarehouseRule, 15*time.Minute, botwire.ClientAction{ObjectID: craftKeeper})
	})
}

// Features: crafting.
//
// With 50 % of its weight limit carried, a crafter deposits the steel it made
// before its next craft, then goes on crafting: the guard keeps the ore the
// remaining crafts need.
func TestSpecCrafterWeightGuard(t *testing.T) {
	u := craftSelf()
	u.Load, u.MaxLoad = 60, 100
	s, first := craftStarted(t, craftConfig(), u)
	s.feed(craftMade(botclient.RecipeMadeSuccess), craftSwap(2, 8, 1, 1, false))
	s.craftVisit(craftDepositLink, botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Items: []botclient.WarehouseItem{{ObjectID: craftSteelObj, TemplateID: craftSteelTmpl, Count: 1}}})
	s.craftRaw(craftWarehouseRule, craftWithin, craftDepositFrame(1))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: craftSteel(1)}}})
	next := s.craftWant(craftRule, craftWithin, botwire.ClientRequestRecipeItemMakeSelf{RecipeID: craftRecipe})
	if next.At.Sub(first.At) < botclient.CraftGap {
		t.Fatalf("the craft after the deposit went out %s after the first", next.At.Sub(first.At))
	}
}

// Features: crafting.
//
// A crafter that has not read the dwarven page of its recipe book opens it
// first, one frame, and goes on to look at the warehouse without waiting for
// the page: it plans from the book once the page has come.
func TestSpecCrafterOpensBook(t *testing.T) {
	s := craftEnterOf(t, craftConfig(), craftSelf(), nil, nil)
	s.craftRaw(craftRule, craftWithin, botwire.EncodeRequestRecipeBookOpen(true))
	s.feed(botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{craftRecipe}})
	s.craftWant(craftWarehouseRule, craftWithin, botwire.ClientAction{ObjectID: craftKeeper})
	if st := s.d.Bot().Status().Crafter; st.Recipes != 1 {
		t.Fatalf("crafter status = %+v, want the dwarven page read", st)
	}
}

// Features: crafting.
//
// A cycle ends as aborted when the bot leaves its clan, or when a warehouse
// step answers nothing for ten minutes; no craft follows.
func TestSpecCrafterAborts(t *testing.T) {
	t.Run("the clan is left", func(t *testing.T) {
		s := craftEnter(t, craftConfig(), nil)
		s.craftWant(craftWarehouseRule, craftWithin, botwire.ClientAction{ObjectID: craftKeeper})
		s.feed(botclient.PledgeShowMemberListDeleteAll{})
		s.framesFor(3 * time.Minute)
		if st := s.d.Bot().Status().Crafter; st.Phase != "idle" || st.Last.Outcome != botclient.CraftCycleAborted {
			t.Fatalf("crafter status = %+v, want idle after an aborted cycle", st)
		}
	})
	t.Run("the keeper never answers", func(t *testing.T) {
		s := craftEnter(t, craftConfig(), nil)
		s.craftWant(craftWarehouseRule, craftWithin, botwire.ClientAction{ObjectID: craftKeeper})
		s.framesFor(11 * time.Minute)
		if st := s.d.Bot().Status().Crafter; st.Last.Outcome != botclient.CraftCycleAborted {
			t.Fatalf("crafter status = %+v, want an aborted cycle", st)
		}
	})
}

// craftWeaponA and craftWeaponB are the two D weapons in the clan warehouse of the crystallize spec.
const (
	craftWeaponA int32 = 0x10000500
	craftWeaponB int32 = 0x10000501
)

// craftCrystalStart plays a crafter with Crystallize 1 that looked at a clan
// warehouse holding two D weapons, withdrew them and sent the first
// RequestCrystallizeItem: the spec, the two weapons as the bot carries them
// and the frame of the first crystallize. It carries a spare weapon of its own.
func craftCrystalStart(t *testing.T, tweak ...func(*botclient.BrainConfig)) (s *spec, gotA, gotB botclient.Item, first botclient.Sent) {
	t.Helper()
	cfg := craftConfig()
	cfg.Travel = botclient.CraftCrystalTravel()
	for _, f := range tweak {
		f(&cfg)
	}
	own := botclient.Item{ObjectID: 400, TemplateID: botclient.CraftWeapon, Count: 1}
	s = craftEnter(t, cfg, []botclient.Item{stack(100, adenaItem, 1000), own}, botclient.SkillList{Skills: []botclient.KnownSkill{
		{ID: botclient.CreateItemSkill, Level: 1}, {ID: botclient.CraftCrystallizeSkill, Level: 1},
	}})
	list := botclient.WarehouseWithdrawList{Type: botclient.ClanWarehouse, Items: []botclient.WarehouseItem{
		{ObjectID: craftWeaponA, TemplateID: botclient.CraftWeapon, Count: 1}, {ObjectID: craftWeaponB, TemplateID: botclient.CraftWeapon, Count: 1},
	}}
	s.craftVisit(craftWithdrawLink, list)
	s.craftVisit(craftWithdrawLink, list)
	s.craftRaw(craftWarehouseRule, craftWithin, botwire.EncodeWarehouseRequest(opcode.GameClientSendWarehouseWithdraw, []botwire.WarehouseRow{
		{Object: craftWeaponA, Item: botclient.CraftWeapon, Count: 1}, {Object: craftWeaponB, Item: botclient.CraftWeapon, Count: 1},
	}))
	gotA = botclient.Item{ObjectID: 500, TemplateID: botclient.CraftWeapon, Count: 1}
	gotB = botclient.Item{ObjectID: 501, TemplateID: botclient.CraftWeapon, Count: 1}
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: gotA}, {State: botclient.ItemAdded, Item: gotB}}})
	first = s.craftRaw(craftRule, craftWithin, botwire.EncodeRequestCrystallizeItem(gotA.ObjectID, 1))
	return s, gotA, gotB, first
}

// Features: crafting.
//
// A crafter with Crystallize withdraws the warehouse's gear whose crystals are
// worth more than it, along with the plan's materials, and crystallizes each
// piece (RequestCrystallizeItem, one per answer, at least CraftGap apart)
// before it crafts; the crystals are then deposited with what the cycle made.
// Its own spare of the same template is never crystallized.
func TestSpecCrafterCrystallizes(t *testing.T) {
	s, gotA, gotB, first := craftCrystalStart(t)
	crystals := botclient.Item{ObjectID: 600, TemplateID: botclient.CraftCrystals, Count: botclient.CraftCrystalCount}
	s.feed(botclient.SystemMessage{ID: botclient.CraftMsgCrystallized}, botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemRemoved, Item: gotA}, {State: botclient.ItemAdded, Item: crystals},
	}})
	second := s.craftRaw(craftRule, craftWithin, botwire.EncodeRequestCrystallizeItem(gotB.ObjectID, 1))
	if got := second.At.Sub(first.At); got < botclient.CraftGap {
		t.Fatalf("the second crystallize went out %s after the first, want at least %s", got, botclient.CraftGap)
	}
	crystals.Count *= 2
	s.feed(botclient.SystemMessage{ID: botclient.CraftMsgCrystallized}, botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemRemoved, Item: gotB}, {State: botclient.ItemModified, Item: crystals},
	}})
	s.craftVisit(craftDepositLink, botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Adena: 1000, Items: []botclient.WarehouseItem{
		{ObjectID: crystals.ObjectID, TemplateID: crystals.TemplateID, Count: crystals.Count},
	}})
	s.craftRaw(craftWarehouseRule, craftWithin, botwire.EncodeWarehouseRequest(opcode.GameClientSendWarehouseDeposit, []botwire.WarehouseRow{
		{Object: crystals.ObjectID, Item: crystals.TemplateID, Count: crystals.Count},
	}))
}

// Features: crafting.
//
// A crafter whose Crystallize is too low for a piece (the server answers
// CrystallizeLevelTooLow, alone for a missing skill and with ActionFailed for
// a grade too high: the same message to the bot) stops crystallizing: no
// second RequestCrystallizeItem follows, the two weapons are deposited whole,
// the bot's own spare kept, and the refusal counts toward the failure breaker.
func TestSpecCrafterCrystallizeTooLow(t *testing.T) {
	for _, tt := range []struct {
		name   string
		streak int
		want   botclient.CraftOutcome
	}{
		{"counts one failure", 0, botclient.CraftCycleNothing},
		{"trips a breaker of one", 1, botclient.CraftCycleTripped},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, gotA, gotB, _ := craftCrystalStart(t, func(cfg *botclient.BrainConfig) {
				if tt.streak > 0 {
					cfg.Persona.Crafter.FailStreak = tt.streak
				}
			})
			s.feed(botclient.SystemMessage{ID: botclient.CraftMsgCrystallizeLevelTooLow})
			s.gearQuiet(craftRule, 30*time.Second)
			whole := func(it botclient.Item) botwire.WarehouseRow {
				return botwire.WarehouseRow{Object: it.ObjectID, Item: it.TemplateID, Count: it.Count}
			}
			s.craftVisit(craftDepositLink, botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Adena: 1000, Items: []botclient.WarehouseItem{
				{ObjectID: gotA.ObjectID, TemplateID: gotA.TemplateID, Count: 1}, {ObjectID: gotB.ObjectID, TemplateID: gotB.TemplateID, Count: 1},
			}})
			s.craftRaw(craftWarehouseRule, craftWithin, botwire.EncodeWarehouseRequest(opcode.GameClientSendWarehouseDeposit, []botwire.WarehouseRow{whole(gotA), whole(gotB)}))
			s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: gotA}, {State: botclient.ItemRemoved, Item: gotB}}})
			s.framesFor(5 * time.Second)
			if st := s.d.Bot().Status().Crafter; st.Last.Outcome != tt.want {
				t.Fatalf("crafter status = %+v, want the cycle to end %v", st, tt.want)
			}
		})
	}
}

// Features: crafting.
//
// A crafter publishes its entry on the clan's board with the grades of the
// shots it can make now (what the members read before they order shots): a
// shot recipe in its book within its Create Item level, with the crystals of
// a craft in its pool (carried, or in the clan warehouse, less what the board
// credits to members), or shots already in the warehouse. With none of these
// the entry has no grade.
func TestSpecCrafterPublishesShotGrades(t *testing.T) {
	crystals := botclient.Item{ObjectID: 600, TemplateID: botclient.CraftCrystals, Count: 1}
	shots := botclient.WarehouseItem{ObjectID: 0x10000403, TemplateID: botclient.ClanSoulshot, Count: 100}
	for _, tt := range []struct {
		name     string
		carried  []botclient.Item
		stored   []botclient.WarehouseItem
		credited bool
		level    int32
		want     []int
	}{
		{name: "crystals carried", carried: []botclient.Item{crystals}, level: 2, want: []int{1}},
		{name: "crystals in the warehouse", stored: []botclient.WarehouseItem{{ObjectID: 0x10000404, TemplateID: botclient.CraftCrystals, Count: 1}}, level: 2, want: []int{1}},
		{name: "shots in the warehouse", stored: []botclient.WarehouseItem{shots}, level: 2, want: []int{1}},
		{name: "no crystals", level: 2},
		{name: "crystals in the warehouse are a member's", stored: []botclient.WarehouseItem{{ObjectID: 0x10000404, TemplateID: botclient.CraftCrystals, Count: 1}}, credited: true, level: 2},
		{name: "Create Item too low", carried: []botclient.Item{crystals}, level: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := craftConfig()
			cfg.Travel = botclient.CraftCrystalTravel()
			board := cfg.CraftBoard
			if tt.credited {
				craftCredit(t, board, "Member", botclient.CraftCrystals, 1)
			}
			s := craftEnterOf(t, cfg, craftSelf(), []botclient.Event{
				botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100, Recipes: []int32{craftRecipe, botclient.ClanShotRecipe}},
				botclient.RecipeBookItemList{MaxMP: 100},
			}, append([]botclient.Item{stack(100, adenaItem, 1000)}, tt.carried...),
				botclient.SkillList{Skills: []botclient.KnownSkill{{ID: botclient.CreateItemSkill, Level: tt.level}}})
			s.craftVisit(craftWithdrawLink, botclient.WarehouseWithdrawList{Type: botclient.ClanWarehouse, Items: tt.stored})
			s.framesFor(10 * time.Second)
			es := board.Crafters(craftClan)
			if len(es) != 1 || !slices.Equal(es[0].ShotGrades, tt.want) {
				t.Fatalf("board crafters = %+v, want one entry with shot grades %v", es, tt.want)
			}
		})
	}
}

// Features: crafting, warehouse.
//
// A crafter whose clan warehouse keeper is out of sight walks to the keeper's
// spawn for its look (the warehouse errand's walk, which the cycle's request
// starts): the first frame is a walk toward the spawn, and once the bot stands
// near it and the keeper is in sight the visit goes on from there, to the link
// of the clan warehouse.
func TestSpecCrafterWalksToKeeper(t *testing.T) {
	const spawnX, nearX = 3000, 2800
	cfg := craftConfig()
	cfg.Travel, cfg.Nav = botclient.CraftFarKeeperTravel(spawnX), botclient.FixtureNav(t)
	s := newSpec(t, cfg)
	s.enter(craftSelf(), knows(botclient.CreateItemSkill), craftBook()[0], craftBook()[1],
		botclient.PledgeShowMemberListAll{ClanID: craftClan, Name: "Crafters", Leader: craftLeaderName},
		botclient.ItemList{Items: []botclient.Item{stack(100, adenaItem, 1000)}})
	rule, p := s.next(craftWithin)
	walk, ok := p.(botwire.ClientMoveBackwardToLocation)
	if !ok || rule != craftWarehouseRule || walk.To.X <= 0 || walk.To.X > spawnX {
		t.Fatalf("first frame = rule %q %#v, want a walk of the warehouse rule toward the keeper's spawn", rule, p)
	}
	near := botclient.Point{X: nearX}
	s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: near, Dest: near},
		botclient.NPCInfo{ObjectID: craftKeeper, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: spawnX}})
	click := botwire.ClientAction{ObjectID: craftKeeper, Origin: botwire.Point(near)}
	s.craftWant(craftWarehouseRule, craftWithin, click)
	s.feed(botclient.MyTargetSelected{ObjectID: craftKeeper})
	s.craftWant(craftWarehouseRule, craftWithin, click)
	s.feed(botclient.KeeperPage(craftKeeper))
	s.craftWant(craftWarehouseRule, craftWithin, botwire.ClientRequestBypassToServer{Command: "npc_" + strconv.Itoa(int(craftKeeper)) + "_" + craftWithdrawLink})
}

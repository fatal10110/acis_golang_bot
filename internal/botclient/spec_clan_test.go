package botclient_test

// The clan member option (docs/crafting.md section 7): a bot of a clan with a
// crafter on the board keeps what the crafters need, brings it to the clan
// warehouse when its supply trip lands in town, and takes what the board
// credits to it. The specs read the frames of the visit and the board.

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

const (
	clanKeeper int32 = 0x20000041
	clanOre    int32 = 0x30000041
	clanScroll int32 = 0x30000042
	clanPotion int32 = 0x30000043
	clanSword  int32 = 0x30000044
	// clanSwordTemplate is the template of the spare sword.
	clanSwordTemplate int32 = 7881
	// clanPlate is the crafters' product; clanPlateScroll the scroll of its
	// recipe, which the fixture's crafter has in its book (HuntOre two a
	// plate).
	clanPlate       int32 = 356
	clanPlateScroll int32 = 2231
	clanPotions     int32 = 1060
)

// clanBypass is the keeper's link cmd as the bot asks for it.
func clanBypass(cmd string) botwire.ClientRequestBypassToServer {
	return botwire.ClientRequestBypassToServer{Command: "npc_536870977_" + cmd}
}

// clanMemberSpec is a bot of the session's clan, on a supply trip that lands
// it in a town with a warehouse keeper, carrying what the items say.
func clanMemberSpec(t *testing.T, cfg botclient.BrainConfig, clan int32, items ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.skipsUndecoded = true
	self := me(0, 10, 0)
	self.Pos, self.MaxLoad, self.ClanID = turek, 100000, clan
	s.enter(append([]botclient.Event{
		self, itemGained(0x30000002, adenaItem, 100000), itemGained(scrollEscapeObj, scrollEscape, 1),
		botclient.EtcStatusUpdate{DeathPenalty: 1},
	}, items...)...)
	s.until(time.Minute, botwire.ClientUseItem{})
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: gludioSpawn},
		botclient.NPCInfo{ObjectID: clanKeeper, NPCID: botclient.KeeperNPC, Pos: gludioGK})
	return s
}

// clanAtKeeper plays s on to the visit's two clicks on the keeper and his
// page, and returns the link the bot asks for.
func (s *spec) clanAtKeeper() botwire.ClientPacket {
	s.t.Helper()
	deadline := s.now.Add(3 * time.Minute)
	for {
		rule, p := s.next(deadline.Sub(s.now))
		if a, ok := p.(botwire.ClientAction); ok && rule == "warehouse" && a.ObjectID == clanKeeper {
			break
		}
	}
	s.feed(botclient.MyTargetSelected{ObjectID: clanKeeper})
	s.until(time.Minute, botwire.ClientAction{})
	s.feed(botclient.KeeperPage(clanKeeper))
	rule, p := s.next(time.Minute)
	if rule != "warehouse" {
		s.t.Fatalf("link asked by rule %q, want warehouse", rule)
	}
	return p
}

// rawRequest plays s on to the next frame the suite cannot decode, a
// warehouse request, and returns it with the rule that wrote it (the specs
// of valuables and clan share it).
func (s *spec) rawRequest(within time.Duration) (rule string, frame []byte) {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		for len(s.sent) > 0 {
			f := s.sent[0]
			s.sent = s.sent[1:]
			if _, err := botwire.DecodeClientPacket(f.Frame); err != nil {
				return f.Rule, f.Frame
			}
		}
		due := s.d.Due()
		if due.IsZero() || due.After(deadline) {
			s.t.Fatalf("no warehouse request within %s", within)
		}
		s.now = due
		if _, err := s.d.Wake(due); err != nil {
			s.t.Fatalf("wake: %v", err)
		}
		s.sent = append(s.sent, s.d.Sent()...)
	}
}

// clanWantRequest plays s on to the next warehouse request and fails the spec
// unless it is the warehouse rule's op over rows.
func (s *spec) clanWantRequest(within time.Duration, op byte, rows ...botwire.WarehouseRow) {
	s.t.Helper()
	rule, frame := s.rawRequest(within)
	if want := botwire.EncodeWarehouseRequest(op, rows); rule != "warehouse" || !bytes.Equal(frame, want) {
		s.t.Fatalf("warehouse request = rule %q %x, want rule warehouse %x", rule, frame, want)
	}
}

// clanBag are the items the member carries: its crafter's ore, the scroll of
// the crafter's recipe and potions nobody needs.
var (
	clanOreItem    = botclient.Item{ObjectID: clanOre, TemplateID: botclient.HuntOre, Count: 10}
	clanScrollItem = botclient.Item{ObjectID: clanScroll, TemplateID: clanPlateScroll, Count: 1}
	clanPotionItem = botclient.Item{ObjectID: clanPotion, TemplateID: clanPotions, Count: 5}
	// clanSpareSword is a sword the bot does not wield; graded, the server
	// crystallizes it.
	clanSpareSword = botclient.Item{ObjectID: clanSword, TemplateID: clanSwordTemplate, Count: 1, BodySlot: botclient.RightHandSlot}
)

// clanRow is the request row of item it as the bot deposits all of it.
func clanRow(it botclient.Item) botwire.WarehouseRow {
	return botwire.WarehouseRow{Object: it.ObjectID, Item: it.TemplateID, Count: it.Count}
}

// clanListed is what the deposit list shows of items.
func clanListed(items ...botclient.Item) []botclient.WarehouseItem {
	var out []botclient.WarehouseItem
	for _, it := range items {
		out = append(out, botclient.WarehouseItem{ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: it.Count})
	}
	return out
}

var clanDeposit = byte(opcode.GameClientSendWarehouseDeposit)

// Features: clan.
//
// A member whose supply trip lands in town goes to the keeper and deposits to
// the clan warehouse what the crafters of its clan need: the ore of their
// recipes and the scrolls of recipes, not what nobody asks for. The request is
// the warehouse rule's own, over the rows of those items.
func TestSpecClanDepositKept(t *testing.T) {
	tests := []struct {
		name  string
		items []botclient.Item
		rows  []botclient.Item
		// graded makes the spare sword graded gear.
		graded bool
	}{
		{name: "the ore of a crafter's recipe", items: []botclient.Item{clanOreItem}, rows: []botclient.Item{clanOreItem}},
		{name: "a recipe scroll", items: []botclient.Item{clanScrollItem, clanOreItem}, rows: []botclient.Item{clanOreItem, clanScrollItem}},
		{
			name: "graded gear it would not wear", items: []botclient.Item{clanSpareSword, clanOreItem},
			rows: []botclient.Item{clanOreItem, clanSpareSword}, graded: true,
		},
		{name: "gear the server does not crystallize", items: []botclient.Item{clanSpareSword, clanOreItem}, rows: []botclient.Item{clanOreItem}},
		{name: "not what nobody asks for", items: []botclient.Item{clanPotionItem, clanOreItem}, rows: []botclient.Item{clanOreItem}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var burst []botclient.Event
			for _, it := range tc.items {
				burst = append(burst, itemGained(it.ObjectID, it.TemplateID, it.Count))
			}
			cfg := clanDepositor(t)
			if tc.graded {
				botclient.SetGradedGear(cfg.Travel, clanSwordTemplate)
			}
			s := clanMemberSpec(t, cfg, sessionClanID, burst...)
			if p := s.clanAtKeeper(); p != botwire.ClientPacket(clanBypass("DepositC")) {
				t.Fatalf("link asked = %#v, want the clan deposit", p)
			}
			s.feed(botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Adena: 100000, Items: clanListed(tc.items...)})
			var rows []botwire.WarehouseRow
			for _, it := range tc.rows {
				rows = append(rows, clanRow(it))
			}
			s.clanWantRequest(time.Minute, clanDeposit, rows...)
		})
	}
}

// Features: clan.
//
// The option plays only with a clan, a crafter of it on the board and the
// persona's setting; with none of it the trip's landing visits no clan
// warehouse for the ore it carries.
func TestSpecClanInactive(t *testing.T) {
	tests := []struct {
		name   string
		config func(*botclient.BrainConfig)
		clan   int32
		visits bool
	}{
		{name: "an active member", config: func(*botclient.BrainConfig) {}, clan: sessionClanID, visits: true},
		{name: "the option off", config: func(c *botclient.BrainConfig) { c.Persona.ClanMember = false }, clan: sessionClanID},
		{name: "no clan", config: func(*botclient.BrainConfig) {}},
		{name: "no crafter of the clan", config: func(*botclient.BrainConfig) {}, clan: sessionClanID + 1},
		{name: "no board", config: func(c *botclient.BrainConfig) { c.CraftBoard = nil }, clan: sessionClanID},
		{name: "a crafter with no recipes", config: func(c *botclient.BrainConfig) {
			c.CraftBoard = botclient.NewCraftBoard()
			c.CraftBoard.Publish(sessionClanID, botclient.CrafterEntry{Bot: strangerID, Name: "crafter"})
		}, clan: sessionClanID},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := clanDepositor(t)
			tc.config(&cfg)
			s := clanMemberSpec(t, cfg, tc.clan, itemGained(clanOre, botclient.HuntOre, 10))
			got := s.does(3*time.Minute, func(rule string, p botwire.ClientPacket) bool {
				a, ok := p.(botwire.ClientAction)
				return ok && rule == "warehouse" && a.ObjectID == clanKeeper
			})
			if got != tc.visits {
				t.Fatalf("visited the keeper = %v, want %v", got, tc.visits)
			}
		})
	}
}

// Features: clan.
//
// What the board credits to the member is withdrawn first, under the board's
// warehouse lease: the credited count, not the warehouse's whole stock. The
// lease is the member's while the request runs, and is given back once the
// server moved the rows, which lowers the credit.
func TestSpecClanWithdrawOwned(t *testing.T) {
	const crafter, other int32 = strangerID, 0x10000077
	cfg := clanDepositor(t)
	board := cfg.CraftBoard
	id, _ := board.Post(sessionClanID, "bot1", clanPlate, 3)
	board.MaterialsIn(sessionClanID, id)
	board.Claim(sessionClanID, id, crafter, specStart)
	board.Crafted(sessionClanID, id, crafter, specStart)
	board.Deliver(sessionClanID, id, crafter, 3)

	s := clanMemberSpec(t, cfg, sessionClanID, itemGained(clanOre, botclient.HuntOre, 10))
	if p := s.clanAtKeeper(); p != botwire.ClientPacket(clanBypass("WithdrawC")) {
		t.Fatalf("link asked = %#v, want the clan withdrawal", p)
	}
	const stored int32 = 0x30000309
	s.feed(botclient.WarehouseWithdrawList{Type: botclient.ClanWarehouse, Items: []botclient.WarehouseItem{{ObjectID: stored, TemplateID: clanPlate, Count: 5}}})
	s.clanWantRequest(time.Minute, byte(opcode.GameClientSendWarehouseWithdraw), botwire.WarehouseRow{Object: stored, Item: clanPlate, Count: 3})
	if board.TakeLease(sessionClanID, other, s.now) {
		t.Fatal("another bot took the warehouse lease while the member's request runs")
	}
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{
		State: botclient.ItemAdded, Item: botclient.Item{ObjectID: stored, TemplateID: clanPlate, Count: 3},
	}}})

	// The deposit follows in the same visit; the member settles after it.
	s.until(time.Minute, botwire.ClientAction{})
	s.feed(botclient.MyTargetSelected{ObjectID: clanKeeper})
	s.until(time.Minute, botwire.ClientAction{})
	s.feed(botclient.KeeperPage(clanKeeper))
	s.want(time.Minute, "warehouse", clanBypass("DepositC"))
	s.feed(botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Adena: 100000, Items: clanListed(clanOreItem)})
	s.clanWantRequest(time.Minute, clanDeposit, clanRow(clanOreItem))
	if board.TakeLease(sessionClanID, other, s.now) {
		t.Fatal("another bot took the warehouse lease between the member's withdrawal and its deposit")
	}
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: clanOreItem}}})
	s.framesFor(5 * time.Second)
	if got := board.Owned(sessionClanID, "bot1")[clanPlate]; got != 0 {
		t.Errorf("%d plates still credited, want none after the withdrawal", got)
	}
	if !board.TakeLease(sessionClanID, other, s.now) {
		t.Error("the member kept the warehouse lease after its visit")
	}
}

// Features: clan.
//
// A withdrawal the server leaves unanswered (no warehouse privilege in the
// clan) costs the member nothing it was credited: the credit stays, the
// lease is given back, and it deposits no more that visit.
func TestSpecClanWithdrawUnanswered(t *testing.T) {
	const crafter, other int32 = strangerID, 0x10000077
	cfg := clanDepositor(t)
	board := cfg.CraftBoard
	id, _ := board.Post(sessionClanID, "bot1", clanPlate, 3)
	board.MaterialsIn(sessionClanID, id)
	board.Claim(sessionClanID, id, crafter, specStart)
	board.Crafted(sessionClanID, id, crafter, specStart)
	board.Deliver(sessionClanID, id, crafter, 3)

	s := clanMemberSpec(t, cfg, sessionClanID, itemGained(clanOre, botclient.HuntOre, 10))
	s.clanAtKeeper()
	const stored int32 = 0x30000309
	s.feed(botclient.WarehouseWithdrawList{Type: botclient.ClanWarehouse, Items: []botclient.WarehouseItem{{ObjectID: stored, TemplateID: clanPlate, Count: 3}}})
	s.clanWantRequest(time.Minute, byte(opcode.GameClientSendWarehouseWithdraw), botwire.WarehouseRow{Object: stored, Item: clanPlate, Count: 3})
	if s.does(time.Minute, func(_ string, p botwire.ClientPacket) bool {
		return p == botwire.ClientPacket(clanBypass("DepositC"))
	}) {
		t.Fatal("the member went on to deposit after a withdrawal the server left unanswered")
	}
	if got := board.Owned(sessionClanID, "bot1")[clanPlate]; got != 3 {
		t.Errorf("%d plates credited, want the 3 it was owed", got)
	}
	if !board.TakeLease(sessionClanID, other, s.now) {
		t.Error("the member kept the warehouse lease after its visit failed")
	}
}

const (
	// clanWielded is the D-grade weapon the shot orders' bot wields: it
	// charges soulshots, so the bot's supply is Soulshot D.
	clanWielded    int32 = 0x30000050
	clanWieldedTpl int32 = 7882
	clanSoulOre    int32 = 0x30000051
	// clanShotMax is the persona's Soulshots.Max, the bot's trip target.
	clanShotMax int32 = 600
	// clanCraftShots is what a craft of Soulshot D yields; a craft takes
	// three Soul Ore.
	clanCraftShots int64 = 156
)

// clanShooter is clanDepositor's clan with a crafter whose book has Soulshot
// D and who makes D-grade shots now, and a member wielding a D-grade weapon
// with a trip target of clanShotMax Soulshots D.
func clanShooter(t *testing.T) botclient.BrainConfig {
	t.Helper()
	cfg := clanDepositor(t)
	book := botclient.SetClanShotCraft(cfg.Travel, clanWieldedTpl)
	cfg.Persona.Shop.Soulshots = botclient.ShotStock{Min: clanShotMax / 2, Max: clanShotMax}
	cfg.CraftBoard = botclient.NewCraftBoard()
	cfg.CraftBoard.Publish(sessionClanID, botclient.CrafterEntry{
		Bot: strangerID, Name: "crafter", Recipes: book, ShotGrades: []int{1},
	})
	return cfg
}

// Features: clan.
//
// A member of a clan whose crafter makes the shots it shoots posts, once its
// deposit is in, an order for them on the board: as many as the Soul Ore it
// carries makes in whole crafts, up to its trip target less its open orders,
// with the materials in. The ore goes to the clan warehouse with the deposit,
// three a craft; the order waits for the server to have moved it.
func TestSpecClanShotOrder(t *testing.T) {
	tests := []struct {
		name string
		ore  int32
		// open is the count of Soulshots D the member already has ordered.
		open int64
		// want is the order the visit posts.
		want int64
	}{
		{name: "ore for the whole target", ore: 60, want: int64(clanShotMax)},
		{name: "ore for two crafts", ore: 6, want: 2 * clanCraftShots},
		{name: "an open order lowers it", ore: 60, open: 300, want: int64(clanShotMax) - 300},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := clanShooter(t)
			board := cfg.CraftBoard
			if tc.open > 0 {
				if _, ok := board.Post(sessionClanID, "bot1", botclient.ClanSoulshot, tc.open); !ok {
					t.Fatal("the open order was refused")
				}
			}
			wield := botclient.InventoryUpdate{Changes: []botclient.ItemChange{{
				State: botclient.ItemAdded,
				Item:  botclient.Item{ObjectID: clanWielded, TemplateID: clanWieldedTpl, Count: 1, Equipped: true, BodySlot: botclient.RightHandSlot},
			}}}
			ore := botclient.Item{ObjectID: clanSoulOre, TemplateID: botclient.ClanSoulOre, Count: tc.ore}
			s := clanMemberSpec(t, cfg, sessionClanID, wield, itemGained(ore.ObjectID, ore.TemplateID, ore.Count))
			s.clanAtKeeper()
			s.feed(botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Adena: 100000, Items: clanListed(ore)})

			// The ore of the whole crafts the order takes, three a craft.
			sent := (tc.want + clanCraftShots - 1) / clanCraftShots * 3
			s.clanWantRequest(time.Minute, clanDeposit, clanRow(botclient.Item{ObjectID: ore.ObjectID, TemplateID: ore.TemplateID, Count: int32(sent)}))
			if got := clanPosted(board, s.now); got != 0 {
				t.Fatalf("%d Soulshots D ordered before the server moved the ore", got)
			}

			left := botclient.ItemChange{State: botclient.ItemModified, Item: botclient.Item{ObjectID: ore.ObjectID, TemplateID: ore.TemplateID, Count: tc.ore - int32(sent)}}
			if left.Item.Count == 0 {
				left.State = botclient.ItemRemoved
			}
			s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{left}})
			s.framesFor(5 * time.Second)
			var made []botclient.CraftOrder
			for _, o := range board.Orders(sessionClanID, s.now) {
				if o.State == botclient.OrderMaterialsIn {
					made = append(made, o)
				}
			}
			if len(made) != 1 || made[0].Member != "bot1" || made[0].Product != botclient.ClanSoulshot || made[0].Count != tc.want {
				t.Fatalf("orders with their materials in = %+v, want %d Soulshots D for bot1", made, tc.want)
			}
		})
	}
}

// clanPosted is the count of Soulshots D ordered with their materials in.
func clanPosted(board *botclient.CraftBoard, now time.Time) (n int64) {
	for _, o := range board.Orders(sessionClanID, now) {
		if o.State == botclient.OrderMaterialsIn && o.Product == botclient.ClanSoulshot {
			n += o.Count
		}
	}
	return n
}

// Features: clan.
//
// A crafter that cannot make shots now (no grade on its entry) gets no shot
// order: the Soul Ore the member carries is only a material it keeps for the
// clan, deposited whole, and nothing is ordered once it is in.
func TestSpecClanNoShotOrderWithoutGrades(t *testing.T) {
	cfg := clanShooter(t)
	board := cfg.CraftBoard
	board.Publish(sessionClanID, botclient.CrafterEntry{Bot: strangerID, Name: "crafter", Recipes: []int32{botclient.ClanShotRecipe}})
	wield := botclient.InventoryUpdate{Changes: []botclient.ItemChange{{
		State: botclient.ItemAdded,
		Item:  botclient.Item{ObjectID: clanWielded, TemplateID: clanWieldedTpl, Count: 1, Equipped: true, BodySlot: botclient.RightHandSlot},
	}}}
	ore := botclient.Item{ObjectID: clanSoulOre, TemplateID: botclient.ClanSoulOre, Count: 60}
	s := clanMemberSpec(t, cfg, sessionClanID, wield, itemGained(ore.ObjectID, ore.TemplateID, ore.Count))
	s.clanAtKeeper()
	s.feed(botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Adena: 100000, Items: clanListed(ore)})
	s.clanWantRequest(time.Minute, clanDeposit, clanRow(ore))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: ore}}})
	s.framesFor(5 * time.Second)
	if got := board.Orders(sessionClanID, s.now); len(got) != 0 {
		t.Fatalf("orders = %+v, want none", got)
	}
}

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

// clanWantRequest plays s on to the next frame the suite cannot decode and
// fails the spec unless it is the warehouse rule's op over rows.
func (s *spec) clanWantRequest(within time.Duration, op byte, rows ...botwire.WarehouseRow) {
	s.t.Helper()
	deadline := s.now.Add(within)
	for {
		for len(s.sent) > 0 {
			f := s.sent[0]
			s.sent = s.sent[1:]
			if _, err := botwire.DecodeClientPacket(f.Frame); err == nil {
				continue
			}
			if want := botwire.EncodeWarehouseRequest(op, rows); f.Rule != "warehouse" || !bytes.Equal(f.Frame, want) {
				s.t.Fatalf("warehouse request = rule %q %x, want rule warehouse %x", f.Rule, f.Frame, want)
			}
			return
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

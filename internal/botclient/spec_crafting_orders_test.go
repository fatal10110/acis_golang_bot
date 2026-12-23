package botclient_test

// The craft orders' specs (docs/new-brain.md section 2, package crafting, rules
// announce and craft): the clan leader's and a GM's orders in clan chat or
// whispered (docs/crafting.md section 8, D20), the one answer they get and
// the order they put on the clan's board, seen from outside. The answers are
// decoded Say2 frames of rule announce.

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The order specs' cast: the clan chat channel, a GM, a member and another
// crafter of the clan.
const (
	craftClanChat       int32 = 4
	craftGM             int32 = 0x10000009
	craftMember         int32 = 0x30000003
	craftOther          int32 = 0x10000008
	craftAnswerWithin         = 10 * time.Second
	craftLeaderMarked         = "LeadBot"
	craftOrderedProduct       = botclient.CraftProduct
)

// craftOrderConfig is craftConfig obeying the commander craftGM.
func craftOrderConfig() botclient.BrainConfig {
	cfg := craftConfig()
	cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{craftGM}, Clock: botclient.NewFakeClock(specStart)})
	return cfg
}

// craftTell is the whisper text from the speaker.
func craftTell(from int32, name, text string) botclient.CreatureSay {
	return botclient.CreatureSay{ObjectID: from, Type: botclient.ChatTell, Name: name, Text: text}
}

// craftClanSay is the clan chat line text from the speaker.
func craftClanSay(from int32, name, text string) botclient.CreatureSay {
	return botclient.CreatureSay{ObjectID: from, Type: craftClanChat, Name: name, Text: text}
}

// craftSaid is the frame the bot's Say2 encoders write, decoded.
func craftSaid(t *testing.T, frame []byte) botwire.ClientPacket {
	t.Helper()
	p, err := botwire.DecodeClientPacket(frame)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Features: crafting.
//
// A craft order from the clan leader, taken at once, or a GM, taken once the
// authority grants it, gets one answer on the channel it came by (a whisper
// back, or clan chat) from rule announce, and puts the order on the board for
// the crafter; anyone else's order, an order on another channel, or one to a
// bot with no clan or no crafter's cycle gets no answer and no order.
func TestSpecCraftOrders(t *testing.T) {
	type order struct {
		by      botclient.OrderSource
		member  string
		product int32
		count   int64
	}
	tell := func(to, text string) botwire.ClientSay2 {
		return craftSaid(t, botwire.EncodeSay2Tell(to, text)).(botwire.ClientSay2)
	}
	clan := func(text string) botwire.ClientSay2 {
		return craftSaid(t, botwire.EncodeSay2(text, craftClanChat)).(botwire.ClientSay2)
	}
	carried := []botclient.Item{craftOre(10)}
	tests := []struct {
		name  string
		items []botclient.Item
		leave func(cfg *botclient.BrainConfig)
		ev    botclient.CreatureSay
		want  *botwire.ClientSay2
		order *order
	}{
		{
			name: "leader whisper", items: carried, ev: craftTell(craftLeaderID, craftLeaderName, "craft steel 3"),
			want: craftPtr(tell(craftLeaderName, "crafting 3 Steel")), order: &order{botclient.OrderByLeader, craftLeaderName, craftOrderedProduct, 3},
		},
		{
			name: "leader in clan chat", items: carried, ev: craftClanSay(craftLeaderID, craftLeaderName, "craft STEEL 3"),
			want: craftPtr(clan("crafting 3 Steel")), order: &order{botclient.OrderByLeader, craftLeaderName, craftOrderedProduct, 3},
		},
		{
			name: "GM whisper", items: carried, ev: craftTell(craftGM, "GM", "craft steel"),
			want: craftPtr(tell("GM", "crafting 1 Steel")), order: &order{botclient.OrderByGM, "GM", craftOrderedProduct, 1},
		},
		{
			name: "GM in clan chat", items: carried, ev: craftClanSay(craftGM, "GM", "craft steel 2"),
			want: craftPtr(clan("crafting 2 Steel")), order: &order{botclient.OrderByGM, "GM", craftOrderedProduct, 2},
		},
		{name: "another player's whisper", items: carried, ev: craftTell(craftMember, "Alden", "craft steel")},
		{name: "another member in clan chat", items: carried, ev: craftClanSay(craftMember, "Alden", "craft steel")},
		{
			name: "the leader on the all channel", items: carried,
			ev: botclient.CreatureSay{ObjectID: craftLeaderID, Type: botclient.ChatAll, Name: craftLeaderName, Text: "craft steel"},
		},
		{
			name: "not a crafter", items: carried, leave: func(cfg *botclient.BrainConfig) { cfg.Persona.Crafter.CheckEvery = 0 },
			ev: craftTell(craftLeaderID, craftLeaderName, "craft steel"),
		},
		{name: "unknown item", ev: craftTell(craftLeaderID, craftLeaderName, "craft gold bar 2"), want: craftPtr(tell(craftLeaderName, "no recipe makes gold bar"))},
		{name: "count out of bounds", ev: craftTell(craftLeaderID, craftLeaderName, "craft steel 0"), want: craftPtr(tell(craftLeaderName, "count 1 to 10000"))},
		{name: "no item", ev: craftTell(craftLeaderID, craftLeaderName, "craft 4"), want: craftPtr(tell(craftLeaderName, "say: craft <item> [count]"))},
		{
			name: "Create Item too low", ev: craftTell(craftLeaderID, craftLeaderName, "craft mithril ore"),
			want: craftPtr(tell(craftLeaderName, "my Create Item is too low for Mithril Ore (needs 5)")),
		},
		{
			name: "another crafter's book", ev: craftTell(craftLeaderID, craftLeaderName, "craft mithril ore 2"),
			leave: func(cfg *botclient.BrainConfig) {
				cfg.CraftBoard.Publish(craftClan, botclient.CrafterEntry{Bot: craftOther, Name: "Smith", Recipes: []int32{botclient.CraftHighRecipe}, CreateItem: 5})
			},
			want: craftPtr(tell(craftLeaderName, "queued 2 Mithril Ore for Smith")), order: &order{botclient.OrderByLeader, craftLeaderName, botclient.CraftHighProduct, 2},
		},
		{
			name: "the warehouse not looked at yet", ev: craftTell(craftLeaderID, craftLeaderName, "craft steel 3"),
			want: craftPtr(tell(craftLeaderName, "queued 3 Steel, warehouse not checked yet")), order: &order{botclient.OrderByLeader, craftLeaderName, craftOrderedProduct, 3},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := craftOrderConfig()
			if tt.leave != nil {
				tt.leave(&cfg)
			}
			s := craftEnter(t, cfg, tt.items)
			s.feed(tt.ev)
			frames := s.craftAnswers(craftAnswerWithin)
			switch {
			case tt.want == nil && len(frames) != 0:
				t.Fatalf("answered %#v, want silence", frames)
			case tt.want != nil && !reflect.DeepEqual(frames, []botwire.ClientPacket{*tt.want}):
				t.Fatalf("answered %#v, want %#v", frames, *tt.want)
			}
			var got *order
			if os := cfg.CraftBoard.Orders(craftClan, s.now); len(os) > 0 {
				got = &order{os[0].By, os[0].Member, os[0].Product, os[0].Count}
			}
			if !reflect.DeepEqual(got, tt.order) {
				t.Fatalf("board order %+v, want %+v", got, tt.order)
			}
		})
	}
}

// craftAnswers plays s on for d and returns the frames rule announce wrote.
func (s *spec) craftAnswers(d time.Duration) []botwire.ClientPacket {
	s.t.Helper()
	var out []botwire.ClientPacket
	for _, f := range s.played(d) {
		if f.Rule == "announce" {
			out = append(out, s.craftDecoded(f))
		}
	}
	return out
}

func craftPtr[T any](v T) *T { return &v }

// Features: crafting.
//
// A clan line is answered once per clan: two crafters of the clan hear it, and
// the first to hear answers; the same line said again after a while is a new
// order. A leader named with the bot marker is obeyed and not answered, and
// answers within the chat gap go out in turn, each at least ChatGap after the
// one before.
func TestSpecCraftOrdersAnswers(t *testing.T) {
	t.Run("once per clan", func(t *testing.T) {
		cfg := craftOrderConfig()
		a := craftEnter(t, cfg, []botclient.Item{craftOre(10)})
		b := craftEnter(t, cfg, []botclient.Item{craftOre(10)})
		line := craftClanSay(craftLeaderID, craftLeaderName, "craft steel 3")
		a.feed(line)
		b.feed(line)
		answers := len(a.craftAnswers(craftAnswerWithin)) + len(b.craftAnswers(craftAnswerWithin))
		if answers != 1 {
			t.Fatalf("%d crafters answered one clan line, want 1", answers)
		}
	})
	t.Run("a leader with the bot marker", func(t *testing.T) {
		cfg := craftOrderConfig()
		s := craftEnter(t, cfg, []botclient.Item{craftOre(10)})
		s.feed(botclient.PledgeShowMemberListAll{ClanID: craftClan, Name: "Crafters", Leader: craftLeaderMarked})
		s.feed(craftTell(craftLeaderID, craftLeaderMarked, "craft steel"))
		if got := s.craftAnswers(craftAnswerWithin); len(got) != 0 {
			t.Fatalf("answered %#v, want silence", got)
		}
		if os := cfg.CraftBoard.Orders(craftClan, s.now); len(os) != 1 || os[0].Member != craftLeaderMarked {
			t.Fatalf("board orders %+v, want the one order", os)
		}
	})
	t.Run("answers in turn", func(t *testing.T) {
		s := craftEnter(t, craftOrderConfig(), []botclient.Item{craftOre(10)})
		s.feed(craftTell(craftLeaderID, craftLeaderName, "craft steel 1"), craftTell(craftLeaderID, craftLeaderName, "craft steel 2"))
		var at []time.Time
		for _, f := range s.played(30 * time.Second) {
			if f.Rule == "announce" {
				at = append(at, f.At)
			}
		}
		if len(at) != 2 || at[1].Sub(at[0]) < botclient.ChatGap {
			t.Fatalf("answers at %v, want two at least %s apart", at, botclient.ChatGap)
		}
	})
}

// Features: crafting.
//
// An order whose materials are in brings the next check forward, though the
// cycle before it found nothing to craft and set the check 30 minutes off: the
// crafter looks, crafts the order's count, deposits the steel and, for a GM's
// order, says in clan chat that it is delivered, the one line rule announce
// writes unasked.
func TestSpecCraftOrderDelivered(t *testing.T) {
	cfg := craftOrderConfig()
	s := craftEnter(t, cfg, []botclient.Item{stack(100, adenaItem, 1000)})
	s.craftLook(0)
	s.framesFor(10 * time.Second)
	if st := s.d.Bot().Status().Crafter; st.Last.Outcome != botclient.CraftCycleNothing || st.NextCheck.Sub(st.Last.At) < 10*time.Minute {
		t.Fatalf("crafter status = %+v, want a cycle of nothing and a check well off", st)
	}
	s.feed(itemGained(craftOreObj, craftOreTmpl, 4))
	s.feed(craftTell(craftGM, "GM", "craft steel 2"))
	if got := s.craftAnswers(craftAnswerWithin); len(got) != 1 {
		t.Fatalf("answers %#v, want the one to the order", got)
	}
	s.craftLook(0)
	craft := botwire.ClientRequestRecipeItemMakeSelf{RecipeID: craftRecipe}
	s.craftWant(craftRule, craftWithin, craft)
	s.feed(craftMade(botclient.RecipeMadeSuccess))
	s.craftWant(craftRule, craftWithin, craft)
	s.feed(craftMade(botclient.RecipeMadeSuccess), craftSwap(4, 0, 2, 2, false))
	if os := cfg.CraftBoard.Orders(craftClan, s.now); len(os) != 1 || os[0].State != botclient.OrderCrafted || os[0].Count != 2 {
		t.Fatalf("board orders %+v, want the order crafted", os)
	}
	s.craftVisit(craftDepositLink, botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Items: []botclient.WarehouseItem{{ObjectID: craftSteelObj, TemplateID: craftSteelTmpl, Count: 2}}})
	s.craftRaw(craftWarehouseRule, craftWithin, craftDepositFrame(2))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: craftSteel(2)}}})
	s.craftWant("announce", craftAnswerWithin, craftSaid(t, botwire.EncodeSay2("crafted 2 Steel for GM, in the clan warehouse", craftClanChat)))
	if os := cfg.CraftBoard.Orders(craftClan, s.now); len(os) != 0 {
		t.Fatalf("board orders %+v, want the order delivered and gone", os)
	}
}

// craftWarehouseSteelObj is the Steel in the clan warehouse of the fill specs.
const craftWarehouseSteelObj int32 = 0x10000401

// craftSteelList is the clan warehouse's window holding n Steel.
func craftSteelList(n int32) botclient.WarehouseWithdrawList {
	return botclient.WarehouseWithdrawList{Type: botclient.ClanWarehouse, Items: []botclient.WarehouseItem{{ObjectID: craftWarehouseSteelObj, TemplateID: craftSteelTmpl, Count: n}}}
}

// craftBoardOrder posts an order of n Steel by member with its materials in and
// returns its id.
func craftBoardOrder(t *testing.T, board *botclient.CraftBoard, member string, n int64) botclient.OrderID {
	t.Helper()
	id, ok := board.Post(craftClan, member, craftOrderedProduct, n)
	if !ok || !board.MaterialsIn(craftClan, id) {
		t.Fatal("the member's order was refused by the board")
	}
	return id
}

// craftCredit credits member with n of product in the clan warehouse, as an
// order another crafter made and delivered does.
func craftCredit(t *testing.T, board *botclient.CraftBoard, member string, product int32, n int64) {
	t.Helper()
	id, ok := board.Post(craftClan, member, product, n)
	if !ok || !board.MaterialsIn(craftClan, id) || !board.Claim(craftClan, id, craftOther, specStart) || !board.Crafted(craftClan, id, craftOther, specStart) {
		t.Fatal("the credited order was refused by the board")
	}
	if _, ok := board.Deliver(craftClan, id, craftOther, n); !ok {
		t.Fatal("the credited order was not delivered")
	}
}

// Features: crafting.
//
// An order the clan crafter claims but holds no chain for (no ore left in the
// pool) is filled from the steel the clan warehouse holds, whole count, free
// of reservations: the order closes at once (delivered to its member's
// credit), no craft goes out, and a GM's order is said in clan chat as for a
// delivery. A count the warehouse does not hold stays on the board (#688).
func TestSpecCrafterFillsFromWarehouse(t *testing.T) {
	t.Run("a member's order", func(t *testing.T) {
		cfg := craftConfig()
		board := cfg.CraftBoard
		craftBoardOrder(t, board, "Member", 3)
		s := craftEnter(t, cfg, []botclient.Item{stack(100, adenaItem, 1000)})
		s.craftVisit(craftWithdrawLink, craftSteelList(3))
		s.gearQuiet(craftRule, 30*time.Second)
		if os := board.Orders(craftClan, s.now); len(os) != 0 || board.Owned(craftClan, "Member")[craftSteelTmpl] != 3 {
			t.Fatalf("orders %+v owned %v, want the order delivered from the warehouse", os, board.Owned(craftClan, "Member"))
		}
	})
	t.Run("a GM's order", func(t *testing.T) {
		cfg := craftConfig()
		board := cfg.CraftBoard
		if _, ok := board.PostCommand(craftClan, botclient.OrderByGM, "GM", craftOrderedProduct, 2); !ok {
			t.Fatal("the GM's order was refused by the board")
		}
		s := craftEnter(t, cfg, []botclient.Item{stack(100, adenaItem, 1000)})
		s.craftVisit(craftWithdrawLink, craftSteelList(2))
		s.craftWant("announce", craftAnswerWithin, craftSaid(t, botwire.EncodeSay2("crafted 2 Steel for GM, in the clan warehouse", craftClanChat)))
		if os := board.Orders(craftClan, s.now); len(os) != 0 {
			t.Fatalf("orders %+v, want the order delivered", os)
		}
	})
	t.Run("the warehouse holds part of the count", func(t *testing.T) {
		cfg := craftConfig()
		board := cfg.CraftBoard
		craftBoardOrder(t, board, "Member", 3)
		s := craftEnter(t, cfg, []botclient.Item{stack(100, adenaItem, 1000)})
		s.craftVisit(craftWithdrawLink, craftSteelList(2))
		s.gearQuiet(craftRule, 30*time.Second)
		if os := board.Orders(craftClan, s.now); len(os) != 1 || os[0].State != botclient.OrderClaimed || board.Owned(craftClan, "Member")[craftSteelTmpl] != 0 {
			t.Fatalf("orders %+v, want the order still claimed and nothing credited", os)
		}
	})
	t.Run("the warehouse's steel is a member's", func(t *testing.T) {
		cfg := craftConfig()
		board := cfg.CraftBoard
		craftCredit(t, board, "Other", craftSteelTmpl, 2)
		craftBoardOrder(t, board, "Member", 3)
		s := craftEnter(t, cfg, []botclient.Item{stack(100, adenaItem, 1000)})
		s.craftVisit(craftWithdrawLink, craftSteelList(3))
		s.gearQuiet(craftRule, 30*time.Second)
		if os := board.Orders(craftClan, s.now); len(os) != 1 || os[0].State != botclient.OrderClaimed || board.Owned(craftClan, "Member")[craftSteelTmpl] != 0 {
			t.Fatalf("orders %+v, want the order claimed, unfilled: only one steel is free of the 2 credited to another member", os)
		}
	})
}

// Features: crafting.
//
// An order whose steel the bot already carries (made before the order could
// be claimed, #577) is crafted on the board at the look without a craft: the
// cycle deposits the steel and the order is delivered once the server took it.
// Only the whole count counts, and a shot the persona keeps as its own
// supply is left in its bag.
func TestSpecCrafterFillsFromBag(t *testing.T) {
	t.Run("the whole count carried", func(t *testing.T) {
		cfg := craftConfig()
		board := cfg.CraftBoard
		craftBoardOrder(t, board, "Member", 3)
		s := craftEnter(t, cfg, []botclient.Item{stack(100, adenaItem, 1000), craftSteel(3)})
		s.craftLook(0)
		s.craftVisit(craftDepositLink, botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Adena: 1000, Items: []botclient.WarehouseItem{{ObjectID: craftSteelObj, TemplateID: craftSteelTmpl, Count: 3}}})
		s.craftRaw(craftWarehouseRule, craftWithin, craftDepositFrame(3))
		s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: craftSteel(3)}}})
		s.framesFor(5 * time.Second)
		if os := board.Orders(craftClan, s.now); len(os) != 0 || board.Owned(craftClan, "Member")[craftSteelTmpl] != 3 {
			t.Fatalf("orders %+v owned %v, want the order delivered with the deposit", os, board.Owned(craftClan, "Member"))
		}
	})
	t.Run("part of the count carried", func(t *testing.T) {
		cfg := craftConfig()
		board := cfg.CraftBoard
		craftBoardOrder(t, board, "Member", 3)
		s := craftEnter(t, cfg, []botclient.Item{stack(100, adenaItem, 1000), craftSteel(2)})
		s.craftLook(0)
		s.gearQuiet(craftWarehouseRule, 30*time.Second)
		if os := board.Orders(craftClan, s.now); len(os) != 1 || os[0].State != botclient.OrderClaimed {
			t.Fatalf("orders %+v, want the order still claimed", os)
		}
	})
	t.Run("an own supply is kept", func(t *testing.T) {
		cfg := craftConfig()
		cfg.Persona.Shots = []int32{craftSteelTmpl}
		board := cfg.CraftBoard
		craftBoardOrder(t, board, "Member", 3)
		s := craftEnter(t, cfg, []botclient.Item{stack(100, adenaItem, 1000), craftSteel(3)})
		s.craftLook(0)
		s.gearQuiet(craftWarehouseRule, 30*time.Second)
		if os := board.Orders(craftClan, s.now); len(os) != 1 || os[0].State != botclient.OrderClaimed {
			t.Fatalf("orders %+v, want the order still claimed: the steel is the bot's own", os)
		}
	})
}

// Features: crafting.
//
// What the board credits to the clan's members is theirs, not the crafter's:
// with ten ore in the warehouse and three credited to a member, the crafter
// plans and withdraws with seven, which is three crafts of two ore.
func TestSpecCrafterLeavesMembersCredit(t *testing.T) {
	cfg := craftConfig()
	craftCredit(t, cfg.CraftBoard, "Member", craftOreTmpl, 3)
	s := craftEnter(t, cfg, []botclient.Item{stack(100, adenaItem, 1000)})
	s.craftLook(10)
	s.craftVisit(craftWithdrawLink, craftWarehouseList(10))
	s.craftRaw(craftWarehouseRule, craftWithin, craftWithdrawFrame(6))
}

// Features: crafting.
//
// A claim holds for ten minutes: an order a crafter claimed and could not
// finish (its crafts unanswered, the breaker tripped) is refused to every other
// crafter while the claim lives, and goes back to its materials deposited
// when it has lapsed, for any crafter to claim.
func TestSpecCrafterClaimLapses(t *testing.T) {
	cfg := craftConfig()
	board := cfg.CraftBoard
	id := craftBoardOrder(t, board, "Member", 2)
	s, _ := craftStarted(t, cfg, craftSelf())
	if os := board.Orders(craftClan, s.now); len(os) != 1 || os[0].State != botclient.OrderClaimed {
		t.Fatalf("orders %+v, want the order claimed by the crafter", os)
	}
	if board.Claim(craftClan, id, craftOther, s.now) {
		t.Fatal("another crafter took the order under a live claim")
	}
	for range 2 {
		s.craftWant(craftRule, craftWithin, botwire.ClientRequestRecipeItemMakeSelf{RecipeID: craftRecipe})
	}
	s.gearQuiet(craftRule, 2*time.Minute)
	if st := s.d.Bot().Status().Crafter; st.Last.Outcome != botclient.CraftCycleTripped {
		t.Fatalf("crafter status = %+v, want a tripped cycle", st)
	}
	if board.Claim(craftClan, id, craftOther, s.now) {
		t.Fatal("another crafter took the order when the cycle tripped, before the claim lapsed")
	}
	s.gearQuiet(craftRule, 7*time.Minute)
	if board.Claim(craftClan, id, craftOther, s.now) {
		t.Fatal("another crafter took the order before the claim's ten minutes lapsed")
	}
	s.gearQuiet(craftRule, 2*time.Minute)
	if os := board.Orders(craftClan, s.now); len(os) != 1 || os[0].State != botclient.OrderMaterialsIn || os[0].Crafter != 0 {
		t.Fatalf("orders %+v, want the lapsed claim given back to its materials deposited", os)
	}
	if !board.Claim(craftClan, id, craftOther, s.now) {
		t.Fatal("another crafter could not take the order after the claim lapsed")
	}
}

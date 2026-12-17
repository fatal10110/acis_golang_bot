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

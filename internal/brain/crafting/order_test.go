package crafting

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
)

// chatGap is the pacer's chat gap, which the order lines go out behind.
const chatGap = 3 * time.Second

// orderRig is a crafter whose clan leader is leaderName, with the steel and mithril
// recipes named.
func orderRig(t testing.TB, items ...Item) *rig {
	t.Helper()
	r := newRig(t, items...)
	r.w.Clan.Leader = leaderName
	return r
}

func whisper(from int32, name, text string) botclient.CreatureSay {
	return botclient.CreatureSay{ObjectID: from, Type: botclient.ChatTell, Name: name, Text: text}
}

// say2 runs the rows for 10 s after now and returns the order lines it said.
func (r *rig) say2(now time.Time) [][]byte {
	r.t.Helper()
	var got [][]byte
	for d := time.Duration(0); d <= 10*time.Second; d += 500 * time.Millisecond {
		if rule, a := r.decide(now.Add(d)); rule == "announce" {
			r.send(a, now.Add(d))
			got = append(got, a.Payload())
		}
	}
	return got
}

// TestCraftOrders checks who may order a craft, on which channel the one answer goes, what it
// says and what goes on the board.
func TestCraftOrders(t *testing.T) {
	type order struct {
		by    botclient.OrderSource
		name  string
		item  int32
		count int64
	}
	tell := func(text string) []byte { return botwire.EncodeSay2Tell(leaderName, text) }
	clan := func(text string) []byte { return botwire.EncodeSay2(text, botclient.ChatClan) }
	lead := func(text string) botclient.CreatureSay { return whisper(leaderID, leaderName, text) }
	tests := []struct {
		name  string
		setup func(*rig)
		ev    botclient.CreatureSay
		want  []byte
		order *order
	}{
		{
			name: "leader whisper", setup: func(r *rig) { r.known(10) }, ev: lead("craft steel 3"),
			want: tell("crafting 3 Steel"), order: &order{botclient.OrderByLeader, leaderName, steel, 3},
		},
		{
			name: "leader in clan chat", setup: func(r *rig) { r.known(10) },
			ev:   botclient.CreatureSay{ObjectID: leaderID, Type: botclient.ChatClan, Name: leaderName, Text: "craft STEEL 3"},
			want: clan("crafting 3 Steel"), order: &order{botclient.OrderByLeader, leaderName, steel, 3},
		},
		{
			name: "GM whisper", setup: func(r *rig) { r.known(10) }, ev: whisper(gmID, "GM", "craft steel"),
			want: botwire.EncodeSay2Tell("GM", "crafting 1 Steel"), order: &order{botclient.OrderByGM, "GM", steel, 1},
		},
		{
			name: "GM in clan chat", setup: func(r *rig) { r.known(10) },
			ev:   botclient.CreatureSay{ObjectID: gmID, Type: botclient.ChatClan, Name: "GM", Text: "craft steel 2"},
			want: clan("crafting 2 Steel"), order: &order{botclient.OrderByGM, "GM", steel, 2},
		},
		{name: "another player's whisper", setup: func(r *rig) { r.known(10) }, ev: whisper(pcID, "Alden", "craft steel")},
		{
			name: "another member in clan chat", setup: func(r *rig) { r.known(10) },
			ev: botclient.CreatureSay{ObjectID: pcID, Type: botclient.ChatClan, Name: "Alden", Text: "craft steel"},
		},
		{
			name: "the bot's own clan line", setup: func(r *rig) { r.known(10); r.w.Clan.Leader = "Me" },
			ev: botclient.CreatureSay{ObjectID: selfID, Type: botclient.ChatClan, Name: "Me", Text: "craft steel"},
		},
		{
			name: "a line on the all channel", setup: func(r *rig) { r.known(10) },
			ev: botclient.CreatureSay{ObjectID: leaderID, Type: botclient.ChatAll, Name: leaderName, Text: "craft steel"},
		},
		{
			name: "leader in a no clan bot", setup: func(r *rig) { r.known(10); r.w.Clan.ID = 0 },
			ev: lead("craft steel"),
		},
		{
			name: "not a crafter", setup: func(r *rig) { r.known(10); r.cfg.Persona.Crafter = botclient.CrafterPolicy{} },
			ev: lead("craft steel"),
		},
		{name: "unknown item", ev: lead("craft gold bar 2"), want: tell("no recipe makes gold bar")},
		{name: "count out of bounds", ev: lead("craft steel 0"), want: tell("count 1 to 10000")},
		{name: "no item", ev: lead("craft 4"), want: tell("say: craft <item> [count]")},
		{name: "Create Item too low", ev: lead("craft mithril ore"), want: tell("my Create Item is too low for Mithril Ore (needs 5)")},
		{
			name:  "recipe out of the book",
			setup: func(r *rig) { r.w.Skills[skillCreateItem] = botclient.KnownSkill{ID: skillCreateItem, Level: 5} },
			ev:    lead("craft mithril ore"), want: tell("no recipe for Mithril Ore in my book"),
		},
		{
			name: "another crafter's book",
			setup: func(r *rig) {
				r.board.Publish(clanID, botclient.CrafterEntry{Bot: 0x10000009, Name: "Smith", Recipes: []int32{mithrilRecipe}, CreateItem: 5})
			},
			ev: lead("craft mithril ore 2"), want: tell("queued 2 Mithril Ore for Smith"), order: &order{botclient.OrderByLeader, leaderName, mithril, 2},
		},
		{name: "materials missing", setup: func(r *rig) { r.known(0) }, ev: lead("craft steel 3"), want: tell("materials missing for Steel")},
		{
			name: "part of the count", setup: func(r *rig) { r.known(4) }, ev: lead("craft steel 3"),
			want: tell("crafting 2 of 3 Steel, materials missing for the rest"), order: &order{botclient.OrderByLeader, leaderName, steel, 3},
		},
		{
			name: "warehouse not listed yet", ev: lead("craft steel 3"),
			want: tell("queued 3 Steel, warehouse not checked yet"), order: &order{botclient.OrderByLeader, leaderName, steel, 3},
		},
		{
			name: "carried ore before any list", setup: func(r *rig) { r.w.Apply(botclient.ItemList{Items: []Item{carriedOre}}, t0) },
			ev: lead("craft steel 3"), want: tell("crafting 3 Steel"), order: &order{botclient.OrderByLeader, leaderName, steel, 3},
		},
		{
			name:  "leader named with the bot marker: queued, no answer",
			setup: func(r *rig) { r.known(10); r.w.Clan.Leader = "LeadBot" },
			ev:    whisper(leaderID, "LeadBot", "craft steel"), order: &order{botclient.OrderByLeader, "LeadBot", steel, 1},
		},
		{
			name: "chat Total reached: queued, no answer",
			setup: func(r *rig) {
				r.known(10)
				for range r.cfg.Persona.Chat.Total {
					r.cfg.Chat().Count(t0, &r.cfg.Persona.Chat)
				}
			},
			ev: lead("craft steel"), order: &order{botclient.OrderByLeader, leaderName, steel, 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := orderRig(t)
			if tt.setup != nil {
				tt.setup(r)
			}
			r.feed(t0, tt.ev)
			var got []order
			for _, o := range r.board.Orders(clanID, t0) {
				if o.State != botclient.OrderMaterialsIn {
					t.Fatalf("order %+v not open for a claim", o)
				}
				got = append(got, order{o.By, o.Member, o.Product, o.Count})
			}
			var want []order
			if tt.order != nil {
				want = []order{*tt.order}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("board orders %+v, want %+v", got, want)
			}
			var wantFrames [][]byte
			if tt.want != nil {
				wantFrames = [][]byte{tt.want}
			}
			if frames := r.say2(t0); !reflect.DeepEqual(frames, wantFrames) {
				t.Fatalf("Say2 frames %q, want %q", frames, wantFrames)
			}
			if tt.order != nil && tt.want != nil && r.reacts != 1 {
				t.Fatalf("asked for %d wakes, want one reaction delay", r.reacts)
			}
		})
	}
}

// TestCraftOrderClanLineAnsweredOnce: two crafters of a clan hear the leader's clan line; one
// answers it and one order goes on the board.
func TestCraftOrderClanLineAnsweredOnce(t *testing.T) {
	r1, r2 := orderRig(t), orderRig(t)
	r2.cfg.CraftBoard = r1.board
	line := botclient.CreatureSay{ObjectID: leaderID, Type: botclient.ChatClan, Name: leaderName, Text: "craft steel"}
	var frames int
	for _, r := range []*rig{r1, r2} {
		r.known(10)
		r.feed(t0, line)
		frames += len(r.say2(t0))
	}
	if n := len(r1.board.Orders(clanID, t0)); frames != 1 || n != 1 {
		t.Fatalf("%d answers and %d orders, want 1 and 1", frames, n)
	}
	// The same line once the board's TTL passed is a new order.
	r2.feed(at(time.Hour), line)
	if n := len(r1.board.Orders(clanID, t0)); n != 2 {
		t.Fatalf("%d orders after the TTL, want 2", n)
	}
}

// deliverGMOrder puts a crafted order by by, named name, for 3 Steel on r's board and delivers
// it at now.
func deliverGMOrder(t *testing.T, r *rig, by botclient.OrderSource, name string, now time.Time) {
	t.Helper()
	id, ok := r.board.PostCommand(clanID, by, name, steel, 3)
	if !ok || !r.board.Claim(clanID, id, selfID, now) || !r.board.Crafted(clanID, id, selfID, now) {
		t.Fatal("order not crafted")
	}
	r.c.c.delivering = map[botclient.OrderID]int64{id: 3}
	r.c.deliverOrders(now)
}

// TestCraftOrderAnnounce checks the one clan chat line of a delivered GM order: through the
// chat gate, none for a leader's order, a name with the bot marker or past the chat Total.
func TestCraftOrderAnnounce(t *testing.T) {
	line := botwire.EncodeSay2("crafted 3 Steel for GM, in the clan warehouse", botclient.ChatClan)
	t.Run("two GM orders, chatGap apart", func(t *testing.T) {
		r := orderRig(t)
		deliverGMOrder(t, r, botclient.OrderByGM, "GM", t0)
		deliverGMOrder(t, r, botclient.OrderByGM, "GM", t0)
		var sent []time.Time
		for d := time.Duration(0); d <= 2*chatGap; d += 100 * time.Millisecond {
			now := t0.Add(d)
			if rule, a := r.decide(now); rule == "announce" {
				if a.Kind() != botclient.ActAnnounce || !bytes.Equal(a.Payload(), line) {
					t.Fatalf("announce %d %q, want %q", a.Kind(), a.Payload(), line)
				}
				r.send(a, now)
				sent = append(sent, now)
			}
		}
		if len(sent) != 2 || sent[1].Sub(sent[0]) < chatGap {
			t.Fatalf("announced at %v, want twice chatGap apart", sent)
		}
		if len(r.c.announce) != 0 {
			t.Fatalf("%d lines left queued after both went out", len(r.c.announce))
		}
	})
	for _, tt := range []struct {
		name  string
		by    botclient.OrderSource
		who   string
		setup func(*rig)
	}{
		{name: "leader order", by: botclient.OrderByLeader, who: leaderName},
		{name: "GM with the bot marker", by: botclient.OrderByGM, who: "GMBot"},
		{name: "chat Total reached", by: botclient.OrderByGM, who: "GM", setup: func(r *rig) {
			for range r.cfg.Persona.Chat.Total {
				r.cfg.Chat().Count(t0, &r.cfg.Persona.Chat)
			}
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := orderRig(t)
			if tt.setup != nil {
				tt.setup(r)
			}
			deliverGMOrder(t, r, tt.by, tt.who, t0)
			if len(r.c.announce) != 0 {
				t.Fatalf("announced %q", r.c.announce[0].Payload())
			}
		})
	}
}

// TestCraftOrderAnswersQueued: two orders inside one chat gap get both answers, chatGap
// apart; the queue holds at most CraftCommandCap lines.
func TestCraftOrderAnswersQueued(t *testing.T) {
	r := orderRig(t)
	r.known(10)
	r.feed(t0, whisper(leaderID, leaderName, "craft steel"),
		botclient.CreatureSay{ObjectID: leaderID, Type: botclient.ChatClan, Name: leaderName, Text: "craft 2 steel"})
	var sent []time.Time
	var payloads [][]byte
	for d := time.Duration(0); d <= 3*chatGap; d += 100 * time.Millisecond {
		now := t0.Add(d)
		if rule, a := r.decide(now); rule == "announce" {
			if a.Kind() != botclient.ActAnswer {
				t.Fatalf("answer kind %d, want ActAnswer", a.Kind())
			}
			r.send(a, now)
			sent, payloads = append(sent, now), append(payloads, a.Payload())
		}
	}
	if len(sent) != 2 || sent[1].Sub(sent[0]) < chatGap {
		t.Fatalf("answered at %v, want twice chatGap apart", sent)
	}
	if !bytes.Contains(payloads[0], []byte{byte(botclient.ChatTell), 0, 0, 0}) || !bytes.HasSuffix(payloads[1], []byte{byte(botclient.ChatClan), 0, 0, 0}) {
		t.Fatalf("answers %q, want a whisper then a clan line", payloads)
	}
	capped := orderRig(t)
	capped.cfg.Persona.Chat.Total = 1000
	for range botclient.CraftCommandCap + 5 {
		capped.c.answerOrder(botclient.Tell{}, "ok", t0)
	}
	if len(capped.c.announce) != botclient.CraftCommandCap {
		t.Fatalf("%d lines queued, want the cap %d", len(capped.c.announce), botclient.CraftCommandCap)
	}
}

// TestCraftOrderAnswerCountsInTotal: an order's answer counts in the ChatPolicy's Total, so
// the whisper replies after it stay capped.
func TestCraftOrderAnswerCountsInTotal(t *testing.T) {
	r := orderRig(t)
	r.known(10)
	p := &r.cfg.Persona.Chat
	for i := range p.Total {
		if r.cfg.Chat().Full(t0, p) {
			t.Fatalf("Total reached after %d answers", i)
		}
		r.feed(t0, whisper(leaderID, leaderName, "craft steel"))
	}
	if !r.cfg.Chat().Full(t0, p) {
		t.Fatal("answers not counted in the Total")
	}
}

// TestCraftOrdersPlanned: the claimed orders reach the planner as the members' first, then
// the leader's and GMs'; a leader or GM order a plan from a fresh list cannot start is
// cancelled, a member's never.
func TestCraftOrdersPlanned(t *testing.T) {
	r := orderRig(t)
	board := r.board
	gm, _ := board.PostCommand(clanID, botclient.OrderByGM, "GM", steel, 1)
	member, _ := board.Post(clanID, "Alden", steel, 2)
	board.MaterialsIn(clanID, member)
	orders := r.c.claimOrders(t0)
	if len(orders) != 2 || orders[0].ID != member || orders[1].ID != gm {
		t.Fatalf("claimed %+v, want the member's order first", orders)
	}
	r.c.c.orders, r.c.c.plan = orders, craftplan.Plan{}
	r.c.cancelUnplanned()
	left := board.Orders(clanID, t0)
	if len(left) != 1 || left[0].ID != member {
		t.Fatalf("orders after the cancel %+v, want the member's only", left)
	}
}

func TestClipChat(t *testing.T) {
	tests := []struct{ in, want string }{
		{"hi", "hi"},
		{strings.Repeat("a", 100), strings.Repeat("a", 100)},
		{strings.Repeat("a", 101), strings.Repeat("a", 100)},
		{strings.Repeat("a", 99) + "😀", strings.Repeat("a", 99)},
		{strings.Repeat("é", 120), strings.Repeat("é", 100)},
	}
	for _, tt := range tests {
		if got := clipChat(tt.in); got != tt.want {
			t.Errorf("clipChat(%d bytes) = %d bytes, want %d", len(tt.in), len(got), len(tt.want))
		}
	}
}

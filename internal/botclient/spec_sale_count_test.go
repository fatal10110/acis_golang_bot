package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of a customer sale's count (#1595, docs/demand-hunts.md "The count of a sale"), on the
// new brain: the present brain hands one unit a trade, and a spec says so where the brains differ
// (onNewBrain).
func init() {
	registerSpecs(TestSpecSaleCountHolder, TestSpecSaleCountOnTheWay, TestSpecSaleCountCustomer)
}

// countHides is the stack of hides the holder carries, and countPrice the workshop's price a unit.
const (
	countHides int32 = 40
	countPrice int32 = 100
)

// countHolder is a bot that landed in a board town with countHides hides, where the scripted
// buyer's workshop wants units of them: the visit's first sale is posted.
func countHolder(t *testing.T, units int32, edit func(*botclient.StoreRegistry)) (*logged, *botclient.StoreRegistry) {
	t.Helper()
	market := botclient.NewStoreRegistry([]botclient.Point{saleAt}, nil, 5, 150)
	botclient.BoardPublish(t, market, saleAt, botclient.ProjectBoardWorkshop(saleBuyer, 1), specStart)
	botclient.BoardWant(market, saleBuyer, saleHide, units, int64(countPrice), specStart)
	if edit != nil {
		edit(market)
	}
	cfg := supplyConfig(t)
	cfg.Market = market
	botclient.SetStackable(cfg.Travel, saleHide)
	l := newLogged(t, cfg)
	l.arrivesByGatekeeper(itemGained(saleHeld, saleHide, countHides))
	l.framesFor(20 * time.Second)
	return l, market
}

// Features: trade, market, supplytrip.
//
// A holder posts the hides the workshop wants and, claimed for six of them, sells the six in one
// trade: it waits for their price and adds them in one add, its trade's end logs six sold, and the
// visit's next post offers what the want and the stack leave, before the InventoryUpdate. A stack
// that shrank under the claim cancels the trade.
func TestSpecSaleCountHolder(t *testing.T) {
	// The present brain's post is of one unit, so its claim hands one.
	want, offered := int32(6), int32(30)
	if !onNewBrain(t) {
		want, offered = 1, 1
	}
	claimed := func(t *testing.T, stack int32) (*logged, *botclient.StoreRegistry) {
		t.Helper()
		l, market := countHolder(t, 30, nil)
		if got := l.record("demand: item sale posted"); onNewBrain(t) && got["count"] != float64(offered) {
			t.Fatalf("post %v, want %d units", got, offered)
		}
		if n, ok := market.StandReadyUnits(selfID, saleBuyer, 6, saleAt, l.now); !ok || n != want {
			t.Fatalf("claim of %d (%v), want %d", n, ok, want)
		}
		l.feed(buyerSeen(saleAt))
		l.requests()
		l.feed(botclient.TradeStart{PartnerID: saleBuyer, Items: []botclient.TradeItem{{ObjectID: saleHeld, TemplateID: saleHide, Count: stack}}})
		return l, market
	}
	t.Run("the claimed count", func(t *testing.T) {
		l, _ := claimed(t, countHides)
		l.feed(botclient.TradeOtherAdd{Item: salePrice(countPrice * want)})
		l.want(10*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: saleHeld, Count: want})
		l.feed(botclient.TradeOwnAdd{Item: botclient.TradeItem{ObjectID: saleHeld, TemplateID: saleHide, Count: want}}, botclient.TradePressOtherOk{})
		l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
		l.feed(botclient.TradePressOwnOk{}, botclient.SendTradeDone{Success: true})
		rec := l.record("demand: item sold")
		if rec["price"] != float64(countPrice) || onNewBrain(t) && rec["count"] != float64(want) {
			t.Fatalf("sold record %v, want %d units at %d each", rec, want, countPrice)
		}
		l.framesFor(time.Minute)
		posted := l.records("demand: item sale posted")
		if !onNewBrain(t) {
			if len(posted) != 1 {
				t.Fatalf("posts %v, want the present brain's one", posted)
			}
			return
		}
		// 30 wanted: the board's want is the buyer's to publish, so the next post offers it again,
		// of the 34 hides left.
		if len(posted) != 2 || posted[1]["count"] != float64(30) {
			t.Fatalf("posts %v, want a second of 30", posted)
		}
	})
	t.Run("a stack short of the count", func(t *testing.T) {
		if !onNewBrain(t) {
			t.Skip("the present brain hands one unit")
		}
		l, _ := claimed(t, want-1)
		l.feed(botclient.TradeOtherAdd{Item: salePrice(countPrice * want)})
		l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: false})
	})
	t.Run("the price of one for six", func(t *testing.T) {
		if !onNewBrain(t) {
			t.Skip("the present brain hands one unit")
		}
		l, _ := claimed(t, countHides)
		l.feed(botclient.TradeOtherAdd{Item: salePrice(countPrice)})
		l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: false})
	})
}

// Features: market, supplytrip, trade.
//
// Two sellers do not overfill a want: the hides another seller's post may bring the workshop count
// against it, so the holder offers the rest, and posts none of a want they fill. A want filled while
// the post stands takes it off the board. The present brain posts one unit whatever is on the way.
func TestSpecSaleCountOnTheWay(t *testing.T) {
	const other = int32(0x1000000b)
	for _, tt := range []struct {
		name            string
		want, theirs    int32
		posted, present int32
	}{
		{name: "the rest of the want", want: 30, theirs: 12, posted: 18, present: 1},
		{name: "the want filled by theirs", want: 12, theirs: 12, posted: 0, present: 1},
		{name: "more wanted than carried", want: 90, theirs: 12, posted: countHides, present: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, market := countHolder(t, tt.want, func(m *botclient.StoreRegistry) {
				m.PostItemSaleUnits(other, saleHide, 0, []int32{saleBuyer}, countPrice, tt.theirs, botclient.SaleRosterTTL, specStart)
			})
			var got []int32
			for _, r := range l.records("demand: item sale posted") {
				n, _ := r["count"].(float64)
				got = append(got, max(int32(n), 1))
			}
			want := []int32{tt.posted}
			if !onNewBrain(t) {
				want = []int32{tt.present}
			} else if tt.posted == 0 {
				want = nil
			}
			if !slices.Equal(got, want) {
				t.Fatalf("posts of %v units, want %v", got, want)
			}
			if !onNewBrain(t) {
				return
			}
			botclient.BoardWant(market, saleBuyer, saleHide, 0, 0, l.now)
			l.framesFor(10 * time.Second)
			// Theirs stands on the board, the holder's is off it.
			if st := market.HandoverStates(l.now); !slices.Equal(st, []string{"posted"}) {
				t.Fatalf("board %v, want the other seller's post alone", st)
			}
		})
	}
}

// countShooter is the weapon of the customer's specs, countSeller the holder of the shots.
const (
	countShooter int32 = 1
	countSeller  int32 = 0x1000000c
	countAdena   int32 = 0x30000061
)

// shotCustomer is a bot with a D weapon that charges soulshots, which a workshop crafts 156 a
// time, and 20000 adena: it lands in a board town, and then a holder there posts offered
// soulshots at price a unit naming it.
func shotCustomer(t *testing.T, offered, price int32, edit func(*botclient.BrainConfig)) (*logged, *botclient.StoreRegistry) {
	t.Helper()
	market := botclient.NewStoreRegistry([]botclient.Point{saleAt}, nil, 5, 150)
	cfg := supplyConfig(t)
	cfg.Market = market
	botclient.SetClanShotCraft(cfg.Travel, countShooter)
	botclient.SetPrice(cfg.Travel, botclient.ClanSoulshot, 100)
	botclient.SetStackable(cfg.Travel, botclient.ClanSoulshot)
	if edit != nil {
		edit(&cfg)
	}
	l := newLogged(t, cfg)
	l.arrivesByGatekeeper(
		botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 0x30000062, TemplateID: countShooter, Count: 1, Equipped: true, BodySlot: 0x0080}}}},
		botclient.SkillList{Skills: []botclient.KnownSkill{{ID: botclient.ExpertiseSkill, Level: 1, Passive: true}}},
		itemGained(countAdena, 57, 20000))
	l.framesFor(30 * time.Second) // lands and says what it wants
	market.PostItemSaleUnits(countSeller, botclient.ClanSoulshot, 0, []int32{selfID}, price, offered, botclient.SaleRosterTTL, l.now)
	l.framesFor(10 * time.Second)
	return l, market
}

// Features: trade, market, supplytrip.
//
// A customer of a counted post takes what its piece lacks, its adena pays and its load carries: it
// claims that count, adds the price of them all in one adena row, confirms once one row of that
// count is in and cancels another.
func TestSpecSaleCountCustomer(t *testing.T) {
	for _, tt := range []struct {
		name           string
		offered, price int32
		weight         int32
		takes          int32
	}{
		{name: "the whole post", offered: 30, price: 50, takes: 30},
		{name: "a partial fill of the piece's 156", offered: 300, price: 50, takes: 156},
		// The adena past the gear floor, 15000 of the 25000, pays 150 of the 156.
		{name: "too little adena", offered: 300, price: 100, takes: 150},
		{name: "too much weight", offered: 30, price: 50, weight: 5000, takes: 13},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, market := shotCustomer(t, tt.offered, tt.price, func(cfg *botclient.BrainConfig) {
				if tt.weight != 0 {
					botclient.SetWeights(cfg.Travel, map[int32]int32{botclient.ClanSoulshot: tt.weight})
				}
			})
			takes := tt.takes
			if !onNewBrain(t) {
				takes = 1
			}
			claim := l.record("recipe hand-over claimed")
			if onNewBrain(t) && claim["count"] != float64(takes) {
				t.Fatalf("claim %v, want %d units", claim, takes)
			}
			if st := market.HandoverStates(l.now); !slices.Equal(st, []string{"ready"}) {
				t.Fatalf("board %v, want the claim ready", st)
			}
			l.feed(botclient.CharInfo{ObjectID: countSeller, Name: "seller", Pos: saleAt, RunSpeed: 100, Running: true},
				botclient.SendTradeRequest{SenderID: countSeller})
			l.want(10*time.Second, "prompt", botwire.ClientAnswerTradeRequest{Accept: true})
			l.feed(botclient.TradeStart{PartnerID: countSeller, Items: []botclient.TradeItem{{ObjectID: countAdena, TemplateID: 57, Count: 20000}}})
			total := tt.price * takes
			l.want(10*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: countAdena, Count: total})
			l.feed(botclient.TradeOwnAdd{Item: salePrice(total)},
				botclient.TradeOtherAdd{Item: botclient.TradeItem{ObjectID: 902, TemplateID: botclient.ClanSoulshot, Count: takes}})
			l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
			l.feed(botclient.TradePressOwnOk{}, botclient.TradePressOtherOk{}, botclient.SendTradeDone{Success: true})
			rec := l.record("demand: item bought")
			if rec["price"] != float64(tt.price) || onNewBrain(t) && rec["count"] != float64(takes) {
				t.Fatalf("bought record %v, want %d units at %d each", rec, takes, tt.price)
			}
		})
	}
	t.Run("another count in the window", func(t *testing.T) {
		if !onNewBrain(t) {
			t.Skip("the present brain hands one unit")
		}
		l, _ := shotCustomer(t, 30, 50, nil)
		l.feed(botclient.CharInfo{ObjectID: countSeller, Name: "seller", Pos: saleAt, RunSpeed: 100, Running: true},
			botclient.SendTradeRequest{SenderID: countSeller})
		l.want(10*time.Second, "prompt", botwire.ClientAnswerTradeRequest{Accept: true})
		l.feed(botclient.TradeStart{PartnerID: countSeller, Items: []botclient.TradeItem{{ObjectID: countAdena, TemplateID: 57, Count: 20000}}})
		l.want(10*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: countAdena, Count: 1500})
		l.feed(botclient.TradeOwnAdd{Item: salePrice(1500)},
			botclient.TradeOtherAdd{Item: botclient.TradeItem{ObjectID: 902, TemplateID: botclient.ClanSoulshot, Count: 29}})
		l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: false})
	})
}

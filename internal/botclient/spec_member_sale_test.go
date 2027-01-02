package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The spec of the sale of a member whose leader moved away (#1720), on the new brain: the
// present brain holds it as a solo bot's, and the spec says so (onNewBrain).
func init() {
	registerSpecs(TestSpecMemberSaleLeaderAway, TestSpecMemberSaleClaimedIsTheLast)
}

// memberWait is how long the sale of a member away from its leader stands unclaimed.
const memberWait = 2 * time.Minute

// memberSeller is countHolder, its sale posted, taken into the bot party of its join slot's
// leader; report places that leader dx east of it.
func memberSeller(t *testing.T) (l *logged, market *botclient.StoreRegistry, report func(dx int32)) {
	t.Helper()
	l, market = countHolder(t, 30, nil)
	l.slot(botclient.CommandJoin, leaderName)
	l.feed(botclient.AskJoinParty{Requester: leaderName})
	l.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: []botclient.PartyMember{leaderRow}})
	report = func(dx int32) {
		at := botclient.Point{X: saleAt.X + dx, Y: saleAt.Y}
		l.feed(botclient.PartyMemberPosition{Members: []botclient.PartyMemberAt{{ObjectID: leaderID, Pos: at}}})
	}
	return l, market, report
}

// Features: trade, market, supplytrip, party.
//
// A join member of a bot party with a sale nobody claimed walks nowhere while its leader is
// within the party range. Two minutes after the leader is reported farther off, rule handover
// withdraws the sale, the member walks after its leader, and the visit posts no further one.
func TestSpecMemberSaleLeaderAway(t *testing.T) {
	l, market, report := memberSeller(t)
	walked := func(frames []followFrame) (walks int) {
		for _, f := range frames {
			if _, ok := f.followMove(); ok && f.rule == "follow" {
				walks++
			}
		}
		return walks
	}

	// With its leader in range the sale stands past the member's wait, and holds the member.
	report(1000)
	if n := walked(l.followPlay(memberWait+30*time.Second, true)); n != 0 {
		t.Fatalf("%d walks after the leader, want none while the sale holds", n)
	}
	l.wantSale(market, "the leader in range", "posted")

	report(3000)
	if n := walked(l.followPlay(memberWait-15*time.Second, true)); n != 0 {
		t.Fatalf("%d walks after the leader, want none before the member's wait", n)
	}
	l.wantSale(market, "before the member's wait", "posted")
	frames := l.followPlay(30*time.Second, true)
	if !onNewBrain(t) {
		l.wantSale(market, "the present brain holds it", "posted")
		return
	}
	l.wantSale(market, "past the member's wait")
	if rec := l.record("recipe hand-over over"); rec["why"] != "leader away" {
		t.Fatalf("over record %v, want the member's withdrawal", rec)
	}
	if walked(frames) == 0 {
		t.Fatalf("frames %v, want a walk after the leader", frames)
	}
	l.followPlay(time.Minute, true)
	if got := l.records("demand: item sale posted"); len(got) != 1 {
		t.Fatalf("posts %v, want the withdrawn one only", got)
	}
}

// Features: trade, market, supplytrip, party.
//
// A sale claimed before a member's wait ran out is traded past it, and the visit posts no
// further one while the leader stays away.
func TestSpecMemberSaleClaimedIsTheLast(t *testing.T) {
	l, market, report := memberSeller(t)
	report(3000)
	l.followPlay(memberWait-20*time.Second, true)
	units, ok := market.StandReadyUnits(selfID, saleBuyer, 6, saleAt, l.now)
	if !ok {
		t.Fatal("the buyer could not claim the sale")
	}
	l.feed(buyerSeen(saleAt))
	l.requests()
	l.feed(botclient.TradeStart{PartnerID: saleBuyer, Items: []botclient.TradeItem{{ObjectID: saleHeld, TemplateID: saleHide, Count: countHides}}})
	l.followPlay(40*time.Second, true)
	l.feed(botclient.TradeOtherAdd{Item: salePrice(countPrice * units)})
	l.want(10*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: saleHeld, Count: units})
	l.feed(botclient.TradeOwnAdd{Item: botclient.TradeItem{ObjectID: saleHeld, TemplateID: saleHide, Count: units}}, botclient.TradePressOtherOk{})
	l.want(10*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
	l.feed(botclient.TradePressOwnOk{}, botclient.SendTradeDone{Success: true})
	l.followPlay(time.Minute, true)
	l.record("demand: item sold")
	if got := l.records("demand: item sale posted"); len(got) != 1 {
		t.Fatalf("posts %v, want the traded one only", got)
	}
}

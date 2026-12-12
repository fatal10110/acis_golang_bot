package botclient_test

// The orders around a trade's end (docs/brain-orders.md): the world clears
// the trade with SendTradeDone, so what a hand-over learns from it is read
// before.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// tradesWith plays s on to its trade request to partner, opens the trade and
// settles it.
func (s *logged) tradesWith(partner int32) {
	s.t.Helper()
	deadline := s.now.Add(30 * time.Second)
	for {
		if _, p := s.next(deadline.Sub(s.now)); p == botwire.ClientPacket(botwire.ClientTradeRequest{ObjectID: partner}) {
			break
		}
	}
	s.feed(botclient.TradeStart{PartnerID: partner})
	s.feed(botclient.SendTradeDone{Success: true})
}

// Features: party fare, trade.
//
// The giver's fare is paid when the trade with its receiver settles: the
// partner of the trade the settlement clears.
func TestSpecOrderFareBeforeApply(t *testing.T) {
	claims := botclient.NewPartyClaims()
	cfg := specConfig()
	claims.Apply(&cfg)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: hereSpot, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}}, 1)
	cfg.Nav = botclient.FixtureNav(t)
	l := newLogged(t, cfg)
	l.enter(me(0, 20, 0), leader, itemGained(0x30000009, 57, 9000))
	l.slot(botclient.CommandJoin, leaderName)
	l.feed(botclient.AskJoinParty{Requester: leaderName})
	l.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	l.feed(joinedBy)
	claims.CallFare(leaderName, leaderID, leaderName, 800, 1000)
	l.tradesWith(leaderID)
	l.record("party fare: handed")
}

// Features: crafting hand-over, trade.
//
// The hand-over to a receiver is over when the trade with it settles: the
// partner of the trade the settlement clears.
func TestSpecOrderCraftGiveBeforeApply(t *testing.T) {
	const hide int32 = 1864
	ground := botclient.NewGroundClaims()
	cfg := specConfig()
	cfg.Ground = ground
	l := newLogged(t, cfg)
	l.enter(me(0, 20, 0), leader)
	l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: botclient.LootFindersKeepers, Members: []botclient.PartyMember{leaderRow}})
	ground.KeepOrder(leaderID, []int32{hide}, l.now)
	l.framesFor(3 * time.Second)
	l.feed(itemGained(0x30000009, hide, 3))
	l.feed(botclient.PartySmallWindowDeleteAll{})
	l.tradesWith(leaderID)
	if why := l.record("party loot: crafting hand-over over")["why"]; why != "handed" {
		t.Fatalf("hand-over over: %v, want handed", why)
	}
}

package botclient_test

// The give-ups of the errands that hand something to another player
// (docs/composition.md section 6): one record each, naming the errand, the
// step and the reason.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// gaveUp checks l's one give-up record.
func (l *logged) gaveUp(errand, step, reason string) {
	l.t.Helper()
	r := l.record("errand: gave up")
	if r["errand"] != errand || r["step"] != step || r["reason"] != reason {
		l.t.Fatalf("give-up %v/%v/%v, want %s/%s/%s", r["errand"], r["step"], r["reason"], errand, step, reason)
	}
}

// Features: party fare, trade.
//
// A fare's trade that ends unsettled is the giver's give-up.
func TestSpecFareGiveUp(t *testing.T) {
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
	claims.CallFareOf(leaderName, leaderID, leaderName, 800, 1000)
	l.until(30*time.Second, botwire.ClientTradeRequest{})
	l.feed(botclient.TradeStart{PartnerID: leaderID})
	l.feed(botclient.SendTradeDone{})
	l.gaveUp("fare", "request", "unsettled")
}

// Features: crafting hand-over, trade.
//
// A hand-over to a receiver that answers no trade request is given up once
// its tries are spent, not at the first.
func TestSpecCraftGiveGiveUp(t *testing.T) {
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
	l.framesFor(3 * time.Minute)
	l.gaveUp("craftgive", "request", "unanswered")
}

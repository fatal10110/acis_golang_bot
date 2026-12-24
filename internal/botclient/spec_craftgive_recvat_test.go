package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: party, trade, fares.
//
// A member that owes its receiver the items of its order when the party ends, with the receiver out of
// sight, walks to where it last saw it (the party window's report, kept by the loot's receiver tick),
// not to the place of an earlier keeper or the origin.
func TestSpecCraftGiveWalksToTheReceiversLastPlace(t *testing.T) {
	const hide int32 = 1864
	ground := botclient.NewGroundClaims()
	cfg := specConfig()
	cfg.Ground = ground
	cfg.Nav, cfg.Travel = botclient.SplitNav(t), botclient.FixtureTravelMap()
	l := newLogged(t, cfg)
	l.enter(me(0, 20, 0))
	l.feed(placed(botclient.Point{X: 100}))
	l.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Loot: botclient.LootFindersKeepers, Members: []botclient.PartyMember{leaderRow}},
		psReport(leaderID, 400))
	ground.KeepOrder(leaderID, []int32{hide}, l.now)
	l.framesFor(3 * time.Second)
	l.feed(itemGained(0x30000009, hide, 3))
	l.feed(botclient.PartySmallWindowDeleteAll{})
	rule, p := l.next(30 * time.Second)
	walk, ok := p.(botwire.ClientMoveBackwardToLocation)
	if rule != "craftgive" || !ok || walk.To.X <= 100 {
		t.Fatalf("receiver out of sight: rule %q %#v, want a walk toward where it was last seen (X 400) by rule craftgive", rule, p)
	}
}

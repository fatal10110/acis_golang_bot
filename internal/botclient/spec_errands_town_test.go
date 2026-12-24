package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The call of a player's party on the town errands the shop, the trainer and
// the supply trip are not: a member of a player's party whose leader leaves
// its town drops the errand it runs in town (TestSpecErrandPartyCall for
// those three). One test for each errand, so that a row registers with its own
// feature on the new brain.

// leaderLeaves is the server's report that the leader of s's party walks to a
// place far from the town it stood in.
func (s *spec) leaderLeaves() {
	s.t.Helper()
	away := botclient.Point{X: 40000}
	s.feed(botclient.MoveToLocation{ObjectID: leaderID, Origin: away, Dest: away})
}

// leaderReturns is the server's report that the leader walks back to at.
func (s *spec) leaderReturns(at botclient.Point) {
	s.t.Helper()
	s.feed(botclient.MoveToLocation{ObjectID: leaderID, Origin: at, Dest: at})
}

// Features: kernel, market, party.
//
// A member of a player's party in the middle of a visit to a sell store whose
// leader leaves the town drops the visit. Between two steps (the first click
// sent, the target not yet shown) it is dropped at once, and the leader coming
// back finds a new visit to the same owner, which the drop leaves alone, with
// all its clicks: it writes as many as a visit that was never called away,
// where the stale one had one click less to give. The second click, which
// asks for the store's window, is a step awaiting its answer: the visit shows
// as the errand for a moment after the call, as the shop's does, and ends with
// that wait (#1465: the visit is no npcVisit, so the drop never saw it).
func TestSpecErrandPartyCallMarket(t *testing.T) {
	enter := func(t *testing.T) *spec {
		return marketBot(t, marketConfig(t), marketStore(marketSeller, 80), leader)
	}
	t.Run("first click sent", func(t *testing.T) {
		// The target is never shown, so each visit writes its clicks until it
		// gives up.
		want := enter(t).rulesFor(time.Minute)["market"]
		s := enter(t)
		s.marketClick(10*time.Second, marketSeller)
		s.joined(botclient.Point{X: 50})
		s.leaderLeaves()
		s.rulesFor(2 * time.Second)
		if got := s.d.Bot().Status().Errand; got != "" {
			t.Fatalf("leader gone: errand %q, want none", got)
		}
		s.leaderReturns(botclient.Point{X: 50})
		if got := s.rulesFor(time.Minute)["market"]; got != want {
			t.Errorf("the market wrote %d frames after the leader came back, want the %d of a visit never called away", got, want)
		}
	})
	t.Run("window awaited", func(t *testing.T) {
		s := enter(t)
		s.marketClicks(marketSeller)
		s.joined(botclient.Point{X: 50})
		s.leaderLeaves()
		s.rulesFor(2 * time.Second)
		if got := s.d.Bot().Status().Errand; got != "market" {
			t.Fatalf("leader gone, the window awaited: errand %q, want %q", got, "market")
		}
		s.rulesFor(10 * time.Second)
		if got := s.d.Bot().Status().Errand; got != "" {
			t.Errorf("leader gone, the wait over: errand %q, want none", got)
		}
	})
}

// callTown is the fixture map, a gatekeeper at X=2000 and the trainers, with
// room for the spawns a feature's seam adds: a member whose errand is not the
// trainer's has a town to be called away from.
func callTown() *botclient.TravelMap {
	m := botclient.FixtureTravelMap()
	botclient.AddShops(m, map[int32][]botclient.Point{})
	return m
}

// specCallDropsVisit is the check of a call on the visit of the errand whose
// rule is rule: enter plays a bot of a player's party to be (a bot whose visit
// is due, the leader in sight, no frame written yet). A visit whose target is
// never shown writes all its clicks and gives up. The one the call dropped
// between two steps (the first click sent, nothing awaited) starts again from
// the leader's return, with all its clicks: it writes as many as a visit that
// was never called away, where a stale one that went on had one click less.
func specCallDropsVisit(t *testing.T, rule string, enter func(t *testing.T) *spec) {
	t.Helper()
	want := enter(t).rulesFor(time.Minute)[rule]
	if want < 2 {
		t.Fatalf("a visit never called away wrote %d frames of rule %q, want its clicks", want, rule)
	}
	s := enter(t)
	s.msNext(rule, 10*time.Second)
	s.joined(botclient.Point{X: 50})
	s.leaderLeaves()
	s.rulesFor(2 * time.Second)
	if n := s.rulesFor(20 * time.Second)[rule]; n != 0 {
		t.Fatalf("the visit wrote %d frames while the leader was gone", n)
	}
	s.leaderReturns(botclient.Point{X: 50})
	if got := s.rulesFor(time.Minute)[rule]; got != want {
		t.Errorf("the visit wrote %d frames after the leader came back, want the %d of a visit never called away", got, want)
	}
}

// Features: kernel, multisell, party.
//
// A member of a player's party on its visit to the shadow weapons' merchant
// whose leader leaves the town drops the rental, which starts again, with all
// its clicks, when the leader is back (specCallDropsVisit).
func TestSpecErrandPartyCallShadow(t *testing.T) {
	specCallDropsVisit(t, "shadow", func(t *testing.T) *spec {
		cfg := msConfig(t, botclient.ShadowTown(callTown(), botclient.Point{X: 3000}))
		s := newSpec(t, cfg)
		s.enter(me(0, botclient.ShadowBand, 0), msExpertise(2),
			botclient.ItemList{Items: []botclient.Item{msAdena(200000), msWeapon(220, botclient.MultisellArtisansSword, true)}},
			botclient.NPCInfo{ObjectID: botclient.ShadowMerchantObj, NPCID: botclient.ShadowMerchantNPC, Pos: botclient.Point{X: 200}}, leader)
		return s
	})
}

// Features: kernel, multisell, party.
//
// A member of a player's party on its visit to the blacksmith of the dual
// exchange whose leader leaves the town drops the exchange, which starts again,
// with all its clicks, when the leader is back (specCallDropsVisit).
func TestSpecErrandPartyCallExchange(t *testing.T) {
	specCallDropsVisit(t, "exchange", func(t *testing.T) *spec {
		cfg := msConfig(t, botclient.DualTown(callTown(), botclient.Point{X: 3000}))
		s := newSpec(t, cfg)
		s.enter(me(2, botclient.DualLevel, 0), msExpertise(1), botclient.ItemList{Items: msDualReady()},
			botclient.NPCInfo{ObjectID: botclient.DualSmithObj, NPCID: botclient.DualSmithNPC, Pos: botclient.Point{X: 200}}, leader)
		return s
	})
}

// Features: kernel, dyes, party.
//
// A member of a player's party on its visit to the Symbol Maker whose leader
// leaves the town drops the visit, which starts again, with all its clicks,
// when the leader is back (specCallDropsVisit).
func TestSpecErrandPartyCallDyes(t *testing.T) {
	specCallDropsVisit(t, dyeRule, func(t *testing.T) *spec {
		cfg := specConfig()
		cfg.Travel = callTown()
		botclient.AddDyes(cfg.Travel)
		s := dyeBot(t, cfg, 8, 40, 3, []botclient.WornSymbol{{SymbolID: 1}, {SymbolID: 6}}, dyeAdena(1000000))
		s.feed(leader)
		return s
	})
}

// Features: kernel, classchange, party.
//
// A member of a player's party on its visit to the class master whose leader
// leaves the town drops the visit, which starts again, with all its clicks,
// when the leader is back (specCallDropsVisit).
func TestSpecErrandPartyCallClassChange(t *testing.T) {
	specCallDropsVisit(t, "classchange", func(t *testing.T) *spec {
		s := newSpec(t, classConfig(t))
		s.enter(me(botclient.ClassHumanMystic, 20, 200), masterAt(200), leader)
		return s
	})
}

// Features: kernel, warehouse, party.
//
// A member of a player's party on its way to the warehouse keeper (its first
// click sent) whose leader leaves the town drops the request: it ends
// unreachable, having gone out to no keeper, which the next ask for a request
// sees. The leader coming back does not bring the stale request on, the
// keeper is not shunned, and the next request goes to it at its own time.
func TestSpecErrandPartyCallWarehouse(t *testing.T) {
	deposit := botclient.WarehouseRequest{Deposit: []botclient.WarehouseRow{{TemplateID: whSkins}}}
	asks := &whAsks{reqs: []botclient.WarehouseRequest{deposit, deposit, whLook}}
	cfg := whConfig(t, asks)
	cfg.Travel = callTown()
	botclient.AddKeeper(cfg.Travel, botclient.Point{X: 300})
	s := newSpec(t, cfg)
	s.enter(whSelf(true), botclient.ItemList{Items: whItems()},
		botclient.NPCInfo{ObjectID: whKeeper, NPCID: botclient.KeeperNPC, Pos: botclient.Point{X: 300}}, leader)
	s.whWant(time.Minute, botwire.ClientAction{ObjectID: whKeeper}) // the first click: no page yet
	s.joined(botclient.Point{X: 50})
	s.leaderLeaves()
	s.rulesFor(2 * time.Second)
	s.leaderReturns(botclient.Point{X: 50})
	if n := s.rulesFor(10 * time.Second)["warehouse"]; n != 0 {
		t.Fatalf("the warehouse wrote %d frames after the leader came back, want the stale request dropped", n)
	}
	s.played(2 * whOpenGap)
	if got := asks.last().Deposit.Outcome; got != botclient.WarehouseUnreachable {
		t.Errorf("the outcome the next ask saw = %d, want unreachable (%d)", got, botclient.WarehouseUnreachable)
	}
}

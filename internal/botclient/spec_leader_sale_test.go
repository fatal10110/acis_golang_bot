package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The specs of a party leader's sale (#1722), on the new brain: the present brain holds a
// leader's sale as a solo bot's, and each spec says so (onNewBrain).
func init() {
	registerSpecs(TestSpecLeaderSaleWithdrawn, TestSpecLeaderSaleClaimed, TestSpecLeaderSaleSoloWaits)
}

// leaderWait is how long a leader's sale stands unclaimed.
const leaderWait = 5 * time.Minute

// wantSale fails the spec unless the board's hand-overs are in states at now.
func (l *logged) wantSale(market *botclient.StoreRegistry, when string, states ...string) {
	l.t.Helper()
	if got := market.HandoverStates(l.now); !slices.Equal(got, states) {
		l.t.Fatalf("%s: board %v, want %v: %v", when, got, states, l.records("recipe hand-over over"))
	}
}

// turns counts, over the next d, the decisions by the rule that took them, frames or none.
func (s *spec) turns(d time.Duration) map[string]int {
	s.t.Helper()
	turns := make(map[string]int)
	for due, end := s.d.Due(), s.now.Add(d); !due.IsZero() && !due.After(end); due = s.d.Due() {
		s.now = due
		rule, err := s.d.Wake(due)
		if err != nil {
			s.t.Fatalf("wake: %v", err)
		}
		s.d.Sent()
		turns[rule]++
	}
	return turns
}

// Features: trade, market, supplytrip.
//
// A bot that holds its party's lead, its window still empty, withdraws a sale nobody claimed
// five minutes after it began to stand under the lead, whether it was posted before the lead
// order or after it: rule handover takes the turn no more and the visit posts no further sale.
// A lead that ended starts the five minutes afresh.
func TestSpecLeaderSaleWithdrawn(t *testing.T) {
	for _, tt := range []struct {
		name string
		// lead puts the bot under the lead with its sale posted.
		lead func(t *testing.T) (*logged, *botclient.StoreRegistry)
	}{
		{"posted before the lead", func(t *testing.T) (*logged, *botclient.StoreRegistry) {
			l, market := countHolder(t, 30, nil)
			l.framesFor(6 * time.Minute)
			l.wantSale(market, "solo", "posted")
			l.slot(botclient.CommandLead, "Abel")
			return l, market
		}},
		{"posted by a leader", func(t *testing.T) (*logged, *botclient.StoreRegistry) {
			market := botclient.NewStoreRegistry([]botclient.Point{saleAt}, nil, 5, 150)
			market.DemandPays(saleBuyer, saleHide, int64(salePays))
			cfg := supplyConfig(t)
			cfg.Market = market
			l := newLogged(t, cfg)
			// arrivesByGatekeeper with the lead order between the session's start and the landing.
			l.runsOutOfPotions(itemGained(saleHeld, saleHide, 1))
			l.slot(botclient.CommandLead, "Abel")
			l.asksGatekeeperList()
			l.asksGatekeeperTown()
			l.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{X: botclient.TravelDest}})
			l.turns(10 * time.Second) // lands and posts its sale
			l.wantSale(market, "landed", "posted")
			return l, market
		}},
		{"the lead ended and came again", func(t *testing.T) (*logged, *botclient.StoreRegistry) {
			l, market := countHolder(t, 30, nil)
			l.slot(botclient.CommandLead, "Abel")
			l.turns(4 * time.Minute)
			l.slot(botclient.CommandUnparty, "")
			l.turns(time.Minute)
			l.slot(botclient.CommandLead, "Abel")
			return l, market
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, market := tt.lead(t)
			// The sale stands under the lead for 10 s at most by now.
			if got := l.turns(leaderWait - 15*time.Second); got[handRule] == 0 {
				t.Fatalf("turns %v, want rule handover holding", got)
			}
			l.wantSale(market, "before the leader's wait", "posted")
			l.turns(20 * time.Second)
			if !onNewBrain(t) {
				l.wantSale(market, "the present brain holds it", "posted")
				return
			}
			l.wantSale(market, "past the leader's wait")
			if rec := l.record("recipe hand-over over"); rec["why"] != "party lead" {
				t.Fatalf("over record %v, want the lead's withdrawal", rec)
			}
			if got := l.records("errand: gave up"); len(got) != 0 {
				t.Fatalf("give-ups %v, want none for a withdrawn sale", got)
			}
			if got := l.turns(botclient.SaleRosterTTL); got[handRule] != 0 {
				t.Fatalf("turns %v, want none of rule handover", got)
			}
			if got := l.records("demand: item sale posted"); len(got) != 1 {
				t.Fatalf("posts %v, want the withdrawn one only", got)
			}
		})
	}
}

// Features: trade, market, supplytrip.
//
// A claimed sale is the buyer's to take: a leader trades it past its wait.
func TestSpecLeaderSaleClaimed(t *testing.T) {
	l, market := countHolder(t, 30, nil)
	l.slot(botclient.CommandLead, "Abel")
	l.turns(leaderWait - 30*time.Second)
	l.claimedAt(market, saleAt)
	l.turns(2 * time.Minute)
	l.wantSale(market, "claimed, past the leader's wait", "ready")
	l.feed(buyerSeen(saleAt))
	l.requests()
}

// Features: trade, market, supplytrip.
//
// A bot that holds no lead waits as before: the whole window for a sale a workshop is named in,
// itemCustomerWait for one only customers are named in.
func TestSpecLeaderSaleSoloWaits(t *testing.T) {
	for _, tt := range []struct {
		name string
		post func(t *testing.T) (*logged, *botclient.StoreRegistry)
		wait time.Duration
	}{
		{"a workshop named", func(t *testing.T) (*logged, *botclient.StoreRegistry) { return countHolder(t, 30, nil) }, botclient.SaleRosterTTL},
		{"customers only", salePosted, 10 * time.Minute},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if !onNewBrain(t) {
				tt.wait = botclient.SaleRosterTTL // the present brain's one wait
			}
			l, market := tt.post(t)
			// The post is under 20 s old.
			l.turns(tt.wait - time.Minute)
			l.wantSale(market, "a minute before its end", "posted")
			l.turns(2 * time.Minute)
			if got := l.records("recipe hand-over over"); len(got) == 0 || got[0]["why"] != "expired" {
				t.Fatalf("over records %v, want expired", got)
			}
		})
	}
}

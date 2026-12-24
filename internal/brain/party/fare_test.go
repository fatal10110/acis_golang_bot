package party

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// The fares of the party as the kernel builds them over a real walker (frig): the giver's rule, the
// give-ups it records, the trade's two sides and the claim table. The trip's call (FareHold) is
// played by the specs on the new brain (TestSpecPartyFare*), which run it over a travel map.

const (
	fareGoldID = int32(0x30000050) // the bot's adena stack
	abelGold   = int32(0x30000061) // the adena stack of Abel, the receiver
)

// fareRig is a frig with fares: the bot, holding adena, in a party of Abel, the claims, the recorder whose
// give-ups the buffer holds, and the trade on.
type fareRig struct {
	*frig
	claims *botclient.PartyClaims
	logs   *bytes.Buffer
}

// fareLeader is the bot leading Abel's party with adena, Abel in its window and a claim, short of price.
func fareLeader(t *testing.T, adena int32) *fareRig {
	t.Helper()
	f := newFrig(t, frigOpts{nav: true})
	r := &fareRig{frig: f, claims: botclient.NewPartyClaims(), logs: &bytes.Buffer{}}
	f.cfg.PartyClaims = r.claims
	f.p.fare.d.Recorder = errand.NewRecorder(f.w, slog.New(slog.NewJSONHandler(r.logs, nil)), botmetrics.NewRegistry().NewBot())
	f.p.Hooks().Trading = true
	f.p.SetSlot(leadSlot("Abel"))
	f.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: fareGoldID, TemplateID: adenaID, Count: adena}}}, t0)
	f.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Loot: byTurn, Members: []botclient.PartyMember{
		{ObjectID: abelID, Name: "Abel", HP: 100, MaxHP: 100, Level: 20},
	}}, t0)
	r.claims.Carry("Abel", true, 0)
	return r
}

// call posts a debt the leader owes Abel and, taken or not, hands it to giver when giver is not 0.
func (r *fareRig) call(amount, price int64, giver int32) {
	r.t.Helper()
	r.claims.CallFare("Abel", botclient.NewFareDebt("Bot", abelID, amount, price, Point{}))
	if giver != 0 && !r.claims.TakeFare("Abel", "Bot", giver) {
		r.t.Fatal("the debt was not taken")
	}
}

// gaveUps are the give-ups the recorder logged, each as errand/step/reason.
func (r *fareRig) gaveUps() []string {
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(r.logs.String()), "\n") {
		if !strings.Contains(line, "gave up") {
			continue
		}
		out = append(out, between(line, `"errand":"`)+"/"+between(line, `"step":"`)+"/"+between(line, `"reason":"`))
	}
	return out
}

// between is the text after prefix up to the next quote.
func between(s, prefix string) string {
	_, rest, _ := strings.Cut(s, prefix)
	v, _, _ := strings.Cut(rest, `"`)
	return v
}

// TestFareRuleTakesWhatItCanSpare: the giver takes the first open debt of its party that its adena past
// the trip's fees covers, and none while it is carried, dead, fighting, in a store or at karma.
func TestFareRuleTakesWhatItCanSpare(t *testing.T) {
	tests := []struct {
		name   string
		adena  int32
		amount int64
		price  int64
		edit   func(r *fareRig)
		want   bool
	}{
		{name: "adena past the fees covers it", adena: 5000, amount: 1000, price: 1000, want: true},
		{name: "exactly", adena: 2000, amount: 1000, price: 1000, want: true},
		{name: "a short purse", adena: 1999, amount: 1000, price: 1000},
		{name: "karma", adena: 5000, amount: 1000, price: 1000, edit: func(r *fareRig) { r.w.Self.Karma = 1 }},
		{name: "in combat", adena: 5000, amount: 1000, price: 1000, edit: func(r *fareRig) { r.w.Self.InCombat = true }},
		{name: "dead", adena: 5000, amount: 1000, price: 1000, edit: func(r *fareRig) { r.w.Self.Dead = true }},
		{name: "a store open", adena: 5000, amount: 1000, price: 1000, edit: func(r *fareRig) { r.w.Self.StoreType = 1 }},
		{name: "the store's session", adena: 5000, amount: 1000, price: 1000, edit: func(r *fareRig) {
			r.p.Hooks().StoreOpen = func() bool { return true }
		}},
		{name: "carried itself", adena: 5000, amount: 1000, price: 1000, edit: func(r *fareRig) { r.p.side.strand.carried = true }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := fareLeader(t, tt.adena)
			r.call(tt.amount, tt.price, 0)
			if tt.edit != nil {
				tt.edit(r)
			}
			if got := r.p.takeFare(); got != tt.want {
				t.Fatalf("takeFare = %v, want %v", got, tt.want)
			}
			d, _ := r.claims.Fare("Abel")
			if taken := d.Giver() == selfID; taken != tt.want {
				t.Fatalf("debt giver %d: taken %v, want %v", d.Giver(), taken, tt.want)
			}
		})
	}
}

// TestFareRuleUnseenReceiver: a giver that neither sees the receiver nor has a report of where it
// stands holds the turn only as a member (its leader's call ends the wait); the leader that gives its own
// call releases it, so that its trip's fareHold enforces the call's bounds (#1484).
func TestFareRuleUnseenReceiver(t *testing.T) {
	r := fareLeader(t, 5000)
	r.call(1000, 1000, 0)
	if a, ok := r.p.FareRule(at(time.Second)); ok || a.Kind() != 0 || r.p.fare.give.name != "Abel" {
		t.Fatalf("leader: %v %v (debt %q), want the debt taken and no turn held", a.Kind(), ok, r.p.fare.give.name)
	}

	m := newFrig(t, frigOpts{})
	claims := botclient.NewPartyClaims()
	m.cfg.PartyClaims = claims
	m.p.Hooks().Trading = true
	m.p.SetSlot(joinSlot("Lead"))
	m.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: fareGoldID, TemplateID: adenaID, Count: 5000}}}, t0)
	m.join(Point{X: 40}, abelID)
	delete(m.w.Objects, leaderID)
	claims.CallFare("Abel", botclient.NewFareDebt("Lead", abelID, 1000, 1000, Point{}))
	if a, ok := m.p.FareRule(at(time.Second)); !ok || a.Kind() != 0 || m.p.fare.give.name != "Abel" {
		t.Fatalf("member: %v %v (debt %q), want the debt taken and the turn held", a.Kind(), ok, m.p.fare.give.name)
	}
}

// TestFareRuleRequests: a giver in sight of its receiver sends one trade request and holds the turn for
// the answer, which it gives up on after the server's expiry. (Its walk to a member out of sight, where the
// window last put it, is the spec TestSpecPartyFareGiverUnseenAtReportedPlace's.)
func TestFareRuleRequests(t *testing.T) {
	r := fareLeader(t, 5000)
	r.call(1000, 1000, 0)
	r.w.Apply(botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: Point{X: home.X + 20, Y: home.Y}, RunSpeed: 100, Running: true}, t0)
	a, ok := r.p.FareRule(at(time.Second))
	if !ok || a.Kind() != botclient.ActTradeRequest || a.Object() != abelID {
		t.Fatalf("FareRule = %v for %d (%v), want the trade request to Abel", a.Kind(), a.Object(), ok)
	}
	r.p.TradeSent(abelID, at(time.Second))
	if a, ok := r.p.FareRule(at(5 * time.Second)); !ok || a.Kind() != 0 {
		t.Fatalf("while the request waits: %v %v, want the turn held, nothing sent", a.Kind(), ok)
	}
	if _, ok := r.p.FareRule(at(time.Second + tradeRequestTimeout)); ok {
		t.Fatal("the turn is held past the request's expiry")
	}
	if got := r.gaveUps(); len(got) != 1 || got[0] != "fare/request/unanswered" {
		t.Fatalf("give-ups %v, want fare/request/unanswered", got)
	}
	if d, _ := r.claims.Fare("Abel"); !d.Failed() || r.p.fare.give.name != "" {
		t.Fatalf("debt %+v, giver %q: want the debt failed and forgotten", d, r.p.fare.give.name)
	}
}

// TestFareRuleTradeOff: with the trade off, the giver sends no request and fails the debt: the leader's
// call ends in the far walk.
func TestFareRuleTradeOff(t *testing.T) {
	r := fareLeader(t, 5000)
	r.p.Hooks().Trading = false
	r.call(1000, 1000, 0)
	r.w.Apply(botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: Point{X: home.X + 20, Y: home.Y}, RunSpeed: 100, Running: true}, t0)
	if a, ok := r.p.FareRule(at(time.Second)); ok || a.Kind() != 0 {
		t.Fatalf("FareRule = %v %v with the trade off, want nothing", a.Kind(), ok)
	}
	if d, _ := r.claims.Fare("Abel"); !d.Failed() {
		t.Fatalf("debt %+v, want it failed", d)
	}
}

// TestFareEvent: a settled trade with the receiver pays the debt; an unsettled one or a refused request
// fails it with its give-up.
func TestFareEvent(t *testing.T) {
	tests := []struct {
		name string
		ev   botclient.Event
		open bool // the trade with Abel is open
		want string
		paid bool
	}{
		{name: "settled", ev: botclient.SendTradeDone{Success: true}, open: true, paid: true},
		{name: "unsettled", ev: botclient.SendTradeDone{}, open: true, want: "fare/request/unsettled"},
		{name: "another partner", ev: botclient.SendTradeDone{Success: true}, want: "fare/request/unsettled"},
		{name: "refused", ev: botclient.SystemMessage{ID: 119}, want: "fare/request/refused"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := fareLeader(t, 5000)
			r.call(1000, 1000, 0)
			r.w.Apply(botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: Point{X: home.X + 20, Y: home.Y}, RunSpeed: 100, Running: true}, t0)
			r.p.FareRule(at(time.Second))
			r.p.TradeSent(abelID, at(time.Second))
			if tt.open {
				r.w.Apply(botclient.TradeStart{PartnerID: abelID}, at(2*time.Second))
			}
			r.p.FareEvent(tt.ev)
			d, _ := r.claims.Fare("Abel")
			if d.Paid() != tt.paid || d.Failed() == tt.paid {
				t.Fatalf("debt %+v, want paid %v", d, tt.paid)
			}
			got := r.gaveUps()
			switch {
			case tt.want == "" && len(got) != 0, tt.want != "" && (len(got) != 1 || got[0] != tt.want):
				t.Fatalf("give-ups %v, want %q", got, tt.want)
			}
			if r.p.fare.give.name != "" {
				t.Fatalf("the giver keeps %q", r.p.fare.give.name)
			}
		})
	}
}

// TestFareTradeSteps: the giver adds the debt's adena in one row from adena past what it keeps and
// confirms in range; the receiver takes adena only and confirms after the giver, and every other trade is
// left to the trade (no step).
func TestFareTradeSteps(t *testing.T) {
	r := fareLeader(t, 5000)
	r.call(1000, 1000, 0)
	r.w.Apply(botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: Point{X: home.X + 20, Y: home.Y}, RunSpeed: 100, Running: true}, t0)
	r.p.FareRule(at(time.Second))
	r.p.TradeSent(abelID, at(time.Second))
	row := botclient.TradeItem{ObjectID: fareGoldID, TemplateID: adenaID, Count: 5000}
	r.w.Apply(botclient.TradeStart{PartnerID: abelID, Items: []botclient.TradeItem{row}}, at(2*time.Second))

	if r.p.PartnerTaken(talbotID, at(2*time.Second)) {
		t.Error("a stranger is accepted")
	}
	a, ok := r.p.TradeStep(at(3 * time.Second))
	if !ok || a.Kind() != botclient.ActTradeAdd {
		t.Fatalf("giver step = %v %v, want the add of the adena row", a.Kind(), ok)
	}
	add := botclient.TradeItem{ObjectID: fareGoldID, TemplateID: adenaID, Count: 1000}
	r.w.Apply(botclient.TradeOwnAdd{Item: add}, at(3*time.Second))
	r.w.Trade.SetAdded(1)
	if a, _ := r.p.TradeStep(at(4 * time.Second)); a.Kind() != botclient.ActTradeConfirm {
		t.Fatalf("giver after its row = %v, want a confirm in range", a.Kind())
	}

	// A trade with a stranger is no fare's.
	s := newFrig(t, frigOpts{})
	s.cfg.PartyClaims = botclient.NewPartyClaims()
	s.w.Apply(botclient.TradeStart{PartnerID: talbotID}, t0)
	if _, ok := s.p.TradeStep(at(time.Second)); ok {
		t.Error("a stranger's trade is a fare's")
	}
}

// TestFareReceiver: a carried member accepts its giver's request and no other's, takes adena only
// and confirms once its giver did.
func TestFareReceiver(t *testing.T) {
	f := newFrig(t, frigOpts{})
	claims := botclient.NewPartyClaims()
	f.cfg.PartyClaims = claims
	f.p.side.strand.carried = true
	f.w.Self.Name = "Abel"
	f.w.Apply(botclient.CharInfo{ObjectID: leaderID, Name: "Lead", Pos: Point{X: home.X + 20, Y: home.Y}, RunSpeed: 100, Running: true}, t0)
	claims.CallFare("Abel", botclient.NewFareDebt("Lead", selfID, 1000, 1000, Point{}))
	if f.p.PartnerTaken(leaderID, t0) {
		t.Error("the request of a bot that took no debt is accepted")
	}
	claims.TakeFare("Abel", "Lead", leaderID)
	if !f.p.PartnerTaken(leaderID, t0) || f.p.PartnerTaken(talbotID, t0) {
		t.Error("only the giver's request is accepted")
	}

	adena := botclient.TradeItem{ObjectID: 900, TemplateID: adenaID, Count: 1000}
	f.w.Apply(botclient.TradeStart{PartnerID: leaderID}, t0)
	f.w.Apply(botclient.TradeOtherAdd{Item: adena}, t0)
	if a, ok := f.p.TradeStep(at(time.Second)); !ok || a.Kind() != 0 {
		t.Fatalf("receiver before the giver confirmed = %v %v, want a wait", a.Kind(), ok)
	}
	f.w.Apply(botclient.TradePressOtherOk{}, at(time.Second))
	if a, _ := f.p.TradeStep(at(2 * time.Second)); a.Kind() != botclient.ActTradeConfirm {
		t.Fatalf("receiver after the giver confirmed = %v, want a confirm", a.Kind())
	}
	f.w.Apply(botclient.TradeOtherAdd{Item: botclient.TradeItem{ObjectID: 901, TemplateID: 1864, Count: 1}}, at(2*time.Second))
	if a, _ := f.p.TradeStep(at(3 * time.Second)); a.Kind() != botclient.ActTradeCancel {
		t.Fatalf("receiver of another item = %v, want a cancel", a.Kind())
	}
}

// TestPurseTick: a carried bot publishes its adena to its leader, any other nothing.
func TestPurseTick(t *testing.T) {
	r := fareLeader(t, 5000)
	r.w.Self.Name = "Abel"
	r.claims.Carry("Abel", true, 0)
	r.p.PurseTick()
	if got, _ := r.claims.Purse("Abel"); got != 0 {
		t.Fatalf("a bot that is not carried published %d", got)
	}
	r.p.side.strand.carried = true
	r.p.PurseTick()
	if got, ok := r.claims.Purse("Abel"); !ok || got != 5000 {
		t.Fatalf("purse %d (%v), want the 5000 adena it holds", got, ok)
	}
}

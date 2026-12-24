package botclient_test

// The party fare (#970, docs/parties/rooms.md "the fare"): a bot leader that
// carries a stranded member calls the fare the member lacks of the trip's fees,
// a bot of the party hands it over by a trade, and the trip goes on once the
// member holds the fees. The specs play the leader (the giver too, as the first
// bot of its party with adena to spare) against a second driver that plays the
// carried member, the two sharing one PartyClaims; where only one side is
// under test, the other is a claim or a scripted trade.

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The bounds of partyfare.go, written out as the specs state them: a debt
// nobody takes within pfClaimWait while no giver is busy, the leader's gatekeeper trip held for pfRetry after
// a call failed, and the server's expiry of a trade request, pfRequestWait.
const (
	pfClaimWait   = 15 * time.Second
	pfRetry       = 10 * time.Minute
	pfRequestWait = 15 * time.Second
	// pfDeclined is the system message of a declined trade request.
	pfDeclined = 119
)

// The cast: the leader is the spec bot itself (psTripLeaderOf's), Abel the
// carried member of its party. pfPrice is the gatekeeper's price of the
// destination of botclient.FixtureTravelMap, the trip's fees; pfAbelX where
// Abel stands.
const (
	pfPrice int64 = 1000
	pfAbelX int32 = 60
	// pfAbelAdenaObj is the adena stack Abel is given.
	pfAbelAdenaObj int32 = 0x30000061
)

// pfAbelInSight is Abel as the leader sees it, pfLeaderInSight the leader as
// Abel sees it.
var (
	pfTalbotInSight = botclient.CharInfo{ObjectID: psTalbotID, Name: "Talbot", Pos: botclient.Point{X: 20}, RunSpeed: 100, Running: true}
	pfAbelInSight   = botclient.CharInfo{ObjectID: psAbelID, Name: "Abel", Pos: botclient.Point{X: pfAbelX}, RunSpeed: 100, Running: true}
	pfLeaderInSight = botclient.CharInfo{ObjectID: selfID, Name: "bot1", RunSpeed: 100, Running: true}
)

// pfLeader is the level 20 bot of psTripLeaderOf, carrying adena, on a logged
// driver: it enters at start and leads Abel's party under a lead order at once,
// Abel in sight.
func pfLeader(t *testing.T, claims *botclient.PartyClaims, adena int32, start time.Time) *logged {
	t.Helper()
	cfg := specConfig()
	claims.Apply(&cfg)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spotAt("low", 1000, 3, 6), spotAt("far", farSpotX, 18, 22)}, 1)
	cfg.Nav, cfg.Travel = botclient.SplitNav(t), botclient.FixtureTravelMap()
	l := newLogged(t, cfg)
	l.now = start
	l.enter(me(0, hunterLevel, 0), itemGained(adenaObj, adenaID, adena))
	l.slot(botclient.CommandLead, "Abel")
	l.feed(plOwn(psAbel(20)), pfAbelInSight)
	return l
}

// pfAbel is Abel, a level psLow bot of the process of claims with no adena and
// no spot of its level in reach: stranded, it joins the party of the bot leader
// bot1 (a bot party under the join order) and is carried. It plays idle from
// its entry, before it joins.
func pfAbel(t *testing.T, claims *botclient.PartyClaims, idle time.Duration) *spec {
	t.Helper()
	cfg := psConfig(t, datapack.Spot{Maker: "high", MinLevel: 70, MaxLevel: 75, MaximumNPCs: 3})
	cfg.Travel = botclient.StrandTravel(-1)
	claims.Apply(&cfg)
	s := newSpec(t, cfg)
	ui := me(0, psLow, 0)
	ui.ObjectID, ui.Name, ui.Pos = psAbelID, "Abel", botclient.Point{X: pfAbelX}
	s.d.Enter(s.now, botclient.Self{ObjectID: psAbelID, Name: "Abel"}, ui)
	s.sent = append(s.sent, s.d.Sent()...)
	s.played(idle)
	s.slot(botclient.CommandJoin, "bot1")
	s.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{plMate(selfID, "bot1")}}, psReport(selfID, botclient.StrandTownX-1000))
	if !claims.Carries([]string{"Abel"}) {
		t.Fatal("Abel joined stranded and is not carried")
	}
	s.feed(pfLeaderInSight)
	return s
}

// pfRelay is the server between the two bots of a fare: it carries each frame
// of their trade to the other as the events the server sends.
type pfRelay struct {
	t    *testing.T
	lead *logged
	abel *spec
	// leadAdena is the leader's adena stack.
	leadAdena int32
	// confirmed are the sides that pressed ok; row is the giver's row.
	confirmed map[*spec]bool
	row       botclient.TradeItem
}

// pfFrames are the frames the two bots of a relay wrote.
type pfFrames struct{ lead, abel plFrames }

// pfPair is the leader, carrying leadAdena, and the carried Abel in a relay.
func pfPair(t *testing.T, leadAdena int32) (*pfRelay, *botclient.PartyClaims) {
	t.Helper()
	claims := botclient.NewPartyClaims()
	// Abel is stranded and joined first; the leader enters with its party
	// when Abel is carried, at the clock of Abel.
	abel := pfAbel(t, claims, 10*time.Second)
	lead := pfLeader(t, claims, leadAdena, abel.now)
	return &pfRelay{t: t, lead: lead, abel: abel, leadAdena: leadAdena, confirmed: make(map[*spec]bool)}, claims
}

// play plays both bots on for d, half a second at a time, and relays their
// trade frames.
func (r *pfRelay) play(d time.Duration) pfFrames {
	r.t.Helper()
	var out pfFrames
	for range d / (500 * time.Millisecond) {
		lf, af := r.lead.plPlay(500*time.Millisecond), r.abel.plPlay(500*time.Millisecond)
		out.lead, out.abel = append(out.lead, lf...), append(out.abel, af...)
		for _, f := range lf {
			r.carry(r.lead.spec, r.abel, selfID, f)
		}
		for _, f := range af {
			r.carry(r.abel, r.lead.spec, psAbelID, f)
		}
	}
	return out
}

// carry relays the trade frame f of from to its partner to.
func (r *pfRelay) carry(from, to *spec, fromID int32, f plFrame) {
	switch p := f.pkt.(type) {
	case botwire.ClientTradeRequest:
		to.feed(botclient.SendTradeRequest{SenderID: fromID})
	case botwire.ClientAnswerTradeRequest:
		if p.Accept {
			r.lead.feed(botclient.TradeStart{PartnerID: psAbelID, Items: []botclient.TradeItem{{ObjectID: adenaObj, TemplateID: adenaID, Count: r.leadAdena}}})
			r.abel.feed(botclient.TradeStart{PartnerID: selfID})
		}
	case botwire.ClientAddTradeItem:
		r.row = botclient.TradeItem{ObjectID: p.ObjectID, TemplateID: adenaID, Count: p.Count}
		from.feed(botclient.TradeOwnAdd{Item: r.row})
		to.feed(botclient.TradeOtherAdd{Item: r.row})
	case botwire.ClientTradeDone:
		if !p.Confirm {
			from.feed(botclient.SendTradeDone{})
			to.feed(botclient.SendTradeDone{})
			return
		}
		from.feed(botclient.TradePressOwnOk{})
		to.feed(botclient.TradePressOtherOk{})
		r.confirmed[from] = true
		if r.confirmed[to] {
			r.lead.feed(botclient.SendTradeDone{Success: true}, botclient.InventoryUpdate{Changes: []botclient.ItemChange{{
				State: botclient.ItemModified, Item: botclient.Item{ObjectID: adenaObj, TemplateID: adenaID, Count: r.leadAdena - r.row.Count},
			}}})
			r.abel.feed(botclient.SendTradeDone{Success: true}, itemGained(pfAbelAdenaObj, adenaID, r.row.Count))
		}
	}
}

// at is when the first of frames is want, and whether there is one.
func (fs plFrames) at(want botwire.ClientPacket) (time.Time, bool) {
	for _, f := range fs {
		if f.pkt == want {
			return f.at, true
		}
	}
	return time.Time{}, false
}

// count is how many records of msg the bot logged.
func (l *logged) count(msg string) int {
	return strings.Count(l.log.String(), `"msg":"`+msg+`"`)
}

// Features: party, trade, trip, spots, fares.
//
// A fare, from its call to the trip: the leader calls the fare of the carried
// member short of the trip's fees (what it lacks), holds its gatekeeper trip,
// walks to the member and sends one trade request; the member accepts only
// its giver's request and takes adena only; the giver adds the fare in one
// row of adena and confirms, the member confirms after it, and once the
// member's adena is published the trip goes on.
func TestSpecPartyFareHandOver(t *testing.T) {
	r, claims := pfPair(t, 5000)
	fs := r.play(30 * time.Second)

	call := r.lead.record("party fare: calling a carried member's fare")
	if call["member"] != "Abel" || call["short"] != float64(pfPrice) || call["price"] != float64(pfPrice) {
		t.Fatalf("the call %v: want Abel short of the whole price %d", call, pfPrice)
	}
	req := botwire.ClientTradeRequest{ObjectID: psAbelID}
	if n, rules := fs.lead.count(req), fs.lead.rulesOf(req); n != 1 || rules[0] != "fare" {
		t.Fatalf("%d trade requests to Abel by %v, want one, by fare", n, rules)
	}
	if n := fs.abel.count(botwire.ClientAnswerTradeRequest{Accept: true}); n != 1 {
		t.Fatalf("Abel accepted %d times, want once", n)
	}
	if r.row.Count != int32(pfPrice) || r.row.TemplateID != adenaID {
		t.Fatalf("the giver's row %+v, want the fare's %d adena", r.row, pfPrice)
	}
	ok := botwire.ClientTradeDone{Confirm: true}
	giver, gotG := fs.lead.at(ok)
	member, gotM := fs.abel.at(ok)
	if !gotG || !gotM || fs.lead.count(ok) != 1 || fs.abel.count(ok) != 1 || member.Before(giver) {
		t.Fatalf("confirms at %v (%v) and %v (%v): want one each, the member's after the giver's", giver, gotG, member, gotM)
	}
	r.lead.record("party fare: handed")
	r.lead.record("party fare: carried members hold the trip's fees")
	if d, found := claims.Fare("Abel"); found {
		t.Fatalf("the debt %+v is kept after the member holds the fees", d)
	}
	if got, found := claims.Purse("Abel"); !found || got != pfPrice {
		t.Fatalf("Abel's purse %d (carried %v), want the fees it holds, %d", got, found, pfPrice)
	}
	if fs.lead.byRule("travel") == 0 {
		t.Fatal("the leader does not walk on to the gatekeeper once the member holds the fees")
	}
}

// records are the records of msg the bot logged, in order.
func (l *logged) records(msg string) []map[string]any {
	l.t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(l.log.String()), "\n") {
		var r map[string]any
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			l.t.Fatalf("log line %q: %v", line, err)
		}
		if r["msg"] == msg {
			out = append(out, r)
		}
	}
	return out
}

// gaveUps are the give-ups of errand (fare, craftgive, crafthandover), each as
// step/reason, in order.
func (l *logged) gaveUps(errand string) []string {
	l.t.Helper()
	var out []string
	for _, r := range l.records("errand: gave up") {
		if r["errand"] == errand {
			out = append(out, r["step"].(string)+"/"+r["reason"].(string))
		}
	}
	return out
}

// pfCarried is the leader carrying adena whose party carries Abel, who holds
// purse adena: the call is the leader's alone, Abel is a row of its window and
// a claim.
func pfCarried(t *testing.T, adena int32, purse int64) (*logged, *botclient.PartyClaims) {
	t.Helper()
	claims := botclient.NewPartyClaims()
	claims.Carry("Abel", true, purse)
	return pfLeader(t, claims, adena, specStart), claims
}

// Features: party, trade, trip, spots, fares.
//
// A leader calls, for the trip it holds, the fare each carried member lacks of
// the trip's fees: its purse short of them by what it lacks; a member that
// holds them, or is dead, is called for nothing and the leader walks on to the
// gatekeeper at once. A held trip walks nowhere before its members hold the fees.
func TestSpecPartyFareCall(t *testing.T) {
	for _, tt := range []struct {
		name  string
		purse int64
		short int64
		// dead is Abel's window row at no HP.
		dead bool
	}{
		{name: "none held", purse: 0, short: pfPrice},
		{name: "part held", purse: 400, short: pfPrice - 400},
		{name: "the fees held", purse: pfPrice},
		{name: "a dead member lacking them", purse: 0, dead: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, claims := pfCarried(t, 5000, tt.purse)
			if tt.dead {
				abel := psAbel(20)
				abel.HP = 0
				l.feed(plOwn(abel))
			}
			fs := l.plPlay(10 * time.Second)
			calls := l.records("party fare: calling a carried member's fare")
			if tt.short == 0 {
				if len(calls) != 0 || fs.byRule("travel") == 0 {
					t.Fatalf("%d calls, %d frames of the trip: want none and the trip at once", len(calls), fs.byRule("travel"))
				}
				return
			}
			if len(calls) != 1 || calls[0]["member"] != "Abel" || calls[0]["short"] != float64(tt.short) || calls[0]["price"] != float64(pfPrice) {
				t.Fatalf("calls %v: want one, Abel short %d of %d", calls, tt.short, pfPrice)
			}
			if _, ok := claims.Fare("Abel"); !ok {
				t.Fatal("no debt owed to Abel")
			}
			if n := fs.byRule("travel"); n != 0 {
				t.Fatalf("%d frames of the trip while the fare is called, want none", n)
			}
		})
	}
}

// Features: party, trade, trip, spots, fares.
//
// A fare that fails ends the leader's trip and holds the next for ten minutes:
// the party takes the far walk. Each failure leaves its give-up (the errand,
// the step and why), the call is dropped and the member is called again only
// past the hold. Bounds: a debt nobody can spare (15 s while no giver is busy),
// a request the member does not answer (15 s) or declines.
func TestSpecPartyFareFails(t *testing.T) {
	for _, tt := range []struct {
		name  string
		adena int32
		// answer is fed once the request is out; none for no answer.
		answer botclient.Event
		// within bounds the failure, want its give-ups.
		within time.Duration
		want   []string
	}{
		{
			name: "nobody can spare it", adena: 1100, within: 2 * pfClaimWait,
			want: []string{"post/timeout"},
		},
		{
			name: "the request is declined", adena: 5000, answer: botclient.SystemMessage{ID: pfDeclined},
			within: 30 * time.Second, want: []string{"request/refused", "post/unsettled"},
		},
		{
			name: "the request is not answered", adena: 5000,
			within: pfRequestWait + 15*time.Second, want: []string{"request/unanswered", "post/unsettled"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, claims := pfCarried(t, tt.adena, 0)
			req := botwire.ClientTradeRequest{ObjectID: psAbelID}
			var fs plFrames
			if tt.answer != nil {
				fs = append(fs, l.plPlay(10*time.Second)...)
				if fs.count(req) != 1 {
					t.Fatalf("%d requests, want one before the answer", fs.count(req))
				}
				l.feed(tt.answer)
			}
			fs = append(fs, l.plPlay(tt.within)...)
			if got := l.gaveUps("fare"); !slices.Equal(got, tt.want) {
				t.Fatalf("give-ups %v, want %v", got, tt.want)
			}
			if far := l.records("party fare: no bot of the party pays the fare, far walk"); len(far) != 1 {
				t.Fatalf("%d far walks, want 1", len(far))
			}
			if _, ok := claims.Fare("Abel"); ok {
				t.Fatal("the failed call is kept")
			}
			if n := fs.count(req); n > 1 {
				t.Fatalf("%d trade requests, want at most the one", n)
			}
			// The leader calls nothing again for the hold, and calls again past it.
			l.plPlay(pfRetry - time.Minute)
			if n := l.count("party fare: calling a carried member's fare"); n != 1 {
				t.Fatalf("%d calls within the hold, want the first alone", n)
			}
			l.plPlay(3 * time.Minute)
			if n := l.count("party fare: calling a carried member's fare"); n != 2 {
				t.Fatalf("%d calls past the hold, want a second", n)
			}
		})
	}
}

// Features: party, trade, fares.
//
// A carried member accepts the trade request of the giver its fare was taken
// by and of no one else, offers nothing, takes adena only (any other item
// cancels the trade), confirms only after its giver did, and publishes the
// adena it then holds to its leader.
func TestSpecPartyFareReceiver(t *testing.T) {
	const hide int32 = 1864
	adenaRow := botclient.TradeItem{ObjectID: 900, TemplateID: adenaID, Count: int32(pfPrice)}
	for _, tt := range []struct {
		name string
		row  botclient.TradeItem
		// confirms is whether the member confirms the giver's offer.
		confirms bool
	}{
		{name: "adena only", row: adenaRow, confirms: true},
		{name: "another item", row: botclient.TradeItem{ObjectID: 901, TemplateID: hide, Count: 1}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			claims := botclient.NewPartyClaims()
			s := pfAbel(t, claims, 10*time.Second)
			claims.CallFareOf("Abel", psAbelID, "bot1", pfPrice, pfPrice)

			// Nobody has taken the debt, or a player not of its party asks.
			s.feed(pfTalbotInSight, botclient.SendTradeRequest{SenderID: psTalbotID})
			s.want(5*time.Second, "prompt", botwire.ClientAnswerTradeRequest{Accept: false})
			s.feed(botclient.SendTradeRequest{SenderID: selfID})
			s.want(5*time.Second, "prompt", botwire.ClientAnswerTradeRequest{Accept: false})

			if !claims.TakeFare("Abel", "bot1", selfID) {
				t.Fatal("the leader cannot take Abel's debt")
			}
			// Once taken, the giver's request is accepted and a stranger's,
			// in sight, is still declined.
			s.feed(botclient.SendTradeRequest{SenderID: psTalbotID})
			s.want(5*time.Second, "prompt", botwire.ClientAnswerTradeRequest{Accept: false})
			s.feed(botclient.SendTradeRequest{SenderID: selfID})
			s.want(5*time.Second, "prompt", botwire.ClientAnswerTradeRequest{Accept: true})
			s.feed(botclient.TradeStart{PartnerID: selfID}, botclient.TradeOtherAdd{Item: tt.row})
			if !tt.confirms {
				s.want(5*time.Second, "prompt", botwire.ClientTradeDone{Confirm: false})
				return
			}
			// It waits for the giver to confirm.
			if fs := s.plPlay(5 * time.Second); fs.count(botwire.ClientTradeDone{Confirm: true}) != 0 {
				t.Fatal("the member confirmed before its giver")
			}
			s.feed(botclient.TradePressOtherOk{})
			s.want(5*time.Second, "prompt", botwire.ClientTradeDone{Confirm: true})
			s.feed(botclient.TradePressOwnOk{}, botclient.SendTradeDone{Success: true}, itemGained(pfAbelAdenaObj, adenaID, tt.row.Count))
			s.plPlay(10 * time.Second)
			if got, ok := claims.Purse("Abel"); !ok || got != pfPrice {
				t.Fatalf("Abel's purse %d (carried %v), want the fare it holds, %d", got, ok, pfPrice)
			}
		})
	}
}

// pfGiver is a level 20 bot of the party of Leader, with 9000 adena, edited by
// edit before it enters and by after once it joined; Leader's fare of 800 of the
// trip's 1000 is called at once, so that it is the first bot of the party with
// adena to spare.
func pfGiver(t *testing.T, edit func(*botclient.UserInfo), after func(*logged)) (*logged, *botclient.PartyClaims) {
	t.Helper()
	claims := botclient.NewPartyClaims()
	cfg := specConfig()
	claims.Apply(&cfg)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: hereSpot, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}}, 1)
	cfg.Nav = botclient.FixtureNav(t)
	l := newLogged(t, cfg)
	ui := me(0, 20, 0)
	if edit != nil {
		edit(&ui)
	}
	l.enter(ui, leader, itemGained(0x30000009, 57, 9000))
	l.slot(botclient.CommandJoin, leaderName)
	l.feed(botclient.AskJoinParty{Requester: leaderName})
	l.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	l.feed(joinedBy)
	if after != nil {
		after(l)
	}
	claims.CallFareOf(leaderName, leaderID, leaderName, 800, 1000)
	return l, claims
}

// Features: party, trade, fares.
//
// A giver whose party ends or that leaves it before its trade fails the debt:
// the party's leader then falls back, and the giver asks no one for the trade.
func TestSpecPartyFareGiverLeaves(t *testing.T) {
	l, claims := pfGiver(t, nil, nil)
	l.until(30*time.Second, botwire.ClientTradeRequest{ObjectID: leaderID})
	l.feed(botclient.PartySmallWindowDeleteAll{})
	l.plPlay(5 * time.Second)
	if why := l.record("party fare: hand-over failed")["why"]; why != "left the party" {
		t.Fatalf("the hand-over failed for %v, want the party left", why)
	}
	if failed, _, _, _ := claims.FareState(leaderName); !failed {
		t.Fatal("the debt is not failed")
	}
}

// Features: party, trade, fares.
//
// A bot takes the debt of its party's fare only when it can give it: with
// adena to spare it asks the receiver to trade, while one with karma (the
// server may refuse its trade), in a store, in combat or dead takes none, and
// asks no one and leaves the debt for another giver.
func TestSpecPartyFareGiverGates(t *testing.T) {
	for _, tt := range []struct {
		name  string
		edit  func(*botclient.UserInfo)
		after func(*logged)
		gives bool
	}{
		{name: "adena to spare", gives: true},
		{name: "karma", edit: func(ui *botclient.UserInfo) { ui.Karma = 5 }},
		{name: "a store open", edit: func(ui *botclient.UserInfo) { ui.StoreType = 1 }},
		{name: "in combat", after: func(l *logged) { l.feed(botclient.AutoAttackStart{ObjectID: selfID}) }},
		{name: "dead", after: func(l *logged) { l.feed(botclient.Die{ObjectID: selfID}) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, claims := pfGiver(t, tt.edit, tt.after)
			fs := l.plPlay(time.Minute)
			if n := fs.count(botwire.ClientTradeRequest{ObjectID: leaderID}); (n > 0) != tt.gives {
				t.Fatalf("%d trade requests to the receiver, want gives %v", n, tt.gives)
			}
			// The debt is left open for another giver unless the bot took it.
			if open := claims.TakeFare(leaderName, leaderName, psTalbotID); open == tt.gives {
				t.Fatalf("another giver takes the debt: %v, want %v", open, !tt.gives)
			}
		})
	}
}

// pfFar is where a partner stands out of the trade's range (150 less the
// margin of 30), a receiver that walked on after its leader.
var pfFar = botclient.Point{X: 315}

// Features: party, trade, trip, spots, fares.
//
// A fare's trade confirms only within the trade's range, which the server
// holds (a first confirm out of range cancels the whole trade,
// network/trade.go): the giver whose receiver accepted and stands out of range
// adds its row, walks to it and confirms once in range; the receiver confirms
// after its giver's confirm only while the giver is in range.
func TestSpecPartyFareTradeRange(t *testing.T) {
	adenaRow := botclient.TradeItem{ObjectID: adenaObj, TemplateID: adenaID, Count: 5000}
	confirm := botwire.ClientTradeDone{Confirm: true}
	t.Run("the giver walks to its receiver", func(t *testing.T) {
		l, _ := pfCarried(t, 5000, 0)
		l.until(30*time.Second, botwire.ClientTradeRequest{ObjectID: psAbelID})
		l.feed(botclient.TeleportToLocation{ObjectID: psAbelID, Pos: pfFar})
		l.feed(botclient.TradeStart{PartnerID: psAbelID, Items: []botclient.TradeItem{adenaRow}})
		l.want(5*time.Second, "prompt", botwire.ClientAddTradeItem{ObjectID: adenaObj, Count: int32(pfPrice)})
		l.feed(botclient.TradeOwnAdd{Item: botclient.TradeItem{ObjectID: adenaObj, TemplateID: adenaID, Count: int32(pfPrice)}})
		fs := l.plPlay(5 * time.Second)
		if fs.count(confirm) != 0 {
			t.Fatal("the giver confirmed with its receiver out of range")
		}
		var walked bool
		for _, f := range fs {
			if m, ok := f.pkt.(botwire.ClientMoveBackwardToLocation); ok && f.rule == "prompt" && int32(m.To.X) > 150 {
				walked = true
			}
		}
		if !walked {
			t.Fatal("the giver did not walk to its receiver")
		}
		l.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: 250}})
		l.want(5*time.Second, "prompt", confirm)
	})
	t.Run("the receiver waits for the giver in range", func(t *testing.T) {
		claims := botclient.NewPartyClaims()
		s := pfAbel(t, claims, 10*time.Second)
		claims.CallFareOf("Abel", psAbelID, "bot1", pfPrice, pfPrice)
		if !claims.TakeFare("Abel", "bot1", selfID) {
			t.Fatal("the leader cannot take Abel's debt")
		}
		s.feed(botclient.SendTradeRequest{SenderID: selfID})
		s.want(5*time.Second, "prompt", botwire.ClientAnswerTradeRequest{Accept: true})
		s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: pfFar})
		s.feed(botclient.TradeStart{PartnerID: selfID}, botclient.TradeOtherAdd{Item: botclient.TradeItem{ObjectID: 900, TemplateID: adenaID, Count: int32(pfPrice)}}, botclient.TradePressOtherOk{})
		if fs := s.plPlay(10 * time.Second); fs.count(confirm) != 0 {
			t.Fatal("the receiver confirmed with its giver out of range")
		}
		s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: botclient.Point{}})
		s.want(5*time.Second, "prompt", confirm)
	})
}

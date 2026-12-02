package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The party fare (#970) from a Gludio-like replay: newPartyTripLeader
// stands where no spot of its party's band is in walking reach, the only
// way to one is testTravelMap's destination 2 for 1000 adena, and Abel,
// carried (it joined stranded), holds less.

// fareLeader is newPartyTripLeader leading Abel, carried with purse adena
// in sight at (50, 0), carrying adena itself, its trip to destination 2
// planned.
func fareLeader(t *testing.T, adena int32, purse int64) *Brain {
	t.Helper()
	b := newPartyTripLeader(t, mate(abelID, 20))
	b.world.Self.Name = "Lead"
	b.cfg.PartyClaims = NewPartyClaims()
	b.cfg.PartyClaims.carry("Abel", true, purse)
	b.world.Inventory.Items = map[int32]Item{1: {ObjectID: 1, TemplateID: adenaID, Count: adena}}
	handleAt(t, b, t0, CharInfo{ObjectID: abelID, Name: "Abel", Pos: Point{X: 50}, RunSpeed: 100, WalkSpeed: 50})
	b.ruleSpot(at(time.Second))
	if !b.trip.v.active() || b.trip.dest.index != 2 || b.trip.price != 1000 {
		t.Fatalf("trip %+v: want the trip to destination 2 for 1000", b.trip)
	}
	return b
}

// TestPartyFareLeaderGives checks the leader's fare (#970): it holds its
// trip, calls Abel's fare (1000 less its 200), takes the debt itself (its
// 5000 less the fee keeps it a way back), sends one trade request, adds
// the 800 adena in one row, confirms, and once Abel holds the fee walks to
// the gatekeeper.
func TestPartyFareLeaderGives(t *testing.T) {
	b := fareLeader(t, 5000, 200)
	adenaRow := botwire.TradeItem{ObjectID: 1, TemplateID: adenaID, Count: 5000}
	runTrainerSteps(t, b, []trainerStep{
		{name: "the call holds the trip", at: 2 * time.Second, wantRule: "travel"},
		{
			name: "the leader takes the debt: trade request", at: 3 * time.Second, wantRule: "fare", wantKind: actTradeRequest,
			wantPayload: botwire.EncodeTradeRequest(abelID),
		},
		{name: "waits for the answer", at: 4 * time.Second, wantRule: "fare"},
		{
			name: "adds the fare", at: 5 * time.Second, events: []Event{TradeStart{PartnerID: abelID, Items: []TradeItem{adenaRow}}},
			wantRule: "prompt", wantKind: actTradeAdd, wantPayload: botwire.EncodeAddTradeItem(1, 800),
		},
		{
			name: "confirms its row", at: 6 * time.Second, events: []Event{TradeOwnAdd{Item: TradeItem{ObjectID: 1, TemplateID: adenaID, Count: 800}}},
			wantRule: "prompt", wantKind: actTradeConfirm, wantPayload: botwire.EncodeTradeDone(true),
		},
	})
	handleAt(t, b, at(7*time.Second), TradePressOwnOk{}, TradePressOtherOk{}, SendTradeDone{Success: true})
	if d, ok := b.cfg.PartyClaims.fare("Abel"); !ok || !d.paid || b.give.name != "" {
		t.Fatalf("debt %+v %v give %+v: want it paid, the giver free", d, ok, b.give)
	}
	// Abel's brain publishes its purse (purseTick).
	b.cfg.PartyClaims.setPurse("Abel", 1000)
	runTrainerSteps(t, b, []trainerStep{{name: "fee held: to the gatekeeper", at: 8 * time.Second, wantRule: "travel", wantKind: actMove}})
	if _, ok := b.cfg.PartyClaims.fare("Abel"); ok || !b.trip.fareAt.IsZero() {
		t.Fatalf("debt kept or call open %v: want them gone", b.trip.fareAt)
	}
}

// TestPartyFareFallback checks a fare call that fails ends the leader's
// trip and holds its next for fareRetry (#970): a debt nobody takes in
// fareClaimWait (the leader's adena past the fee spares nothing), and a
// trade request the receiver declines; a member holding the fee calls
// nothing.
func TestPartyFareFallback(t *testing.T) {
	tests := []struct {
		name   string
		adena  int32
		purse  int64
		events []Event
		// at is when the call is over, by fallback or not at all.
		at time.Duration
		// fallback: the trip ended, no trip for fareRetry.
		fallback bool
	}{
		{name: "nobody can spare it", adena: 1000, purse: 200, at: 2*time.Second + fareClaimWait, fallback: true},
		{
			name: "the receiver declines", adena: 5000, purse: 200, events: []Event{SystemMessage{ID: msgTradeDeclined}},
			at: 4 * time.Second, fallback: true,
		},
		{name: "the member holds the fee", adena: 1000, purse: 1000, at: 2 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := fareLeader(t, tt.adena, tt.purse)
			b.decide(at(2 * time.Second))
			if a, ok := b.ruleFare(at(3 * time.Second)); ok && a.kind == actTradeRequest {
				if sent, err := b.send(a, at(3*time.Second)); err != nil || !sent {
					t.Fatalf("send = %v, %v", sent, err)
				}
			}
			handleAt(t, b, at(tt.at), tt.events...)
			rule, _ := b.decide(at(tt.at))
			if tt.fallback != !b.trip.v.active() || tt.fallback != b.trip.unpaidUntil.Equal(at(tt.at).Add(fareRetry)) {
				t.Fatalf("rule %q trip %v unpaid until %v: want fallback %v", rule, b.trip.v.active(), b.trip.unpaidUntil, tt.fallback)
			}
			if _, ok := b.cfg.PartyClaims.fare("Abel"); ok {
				t.Fatal("debt kept: want none")
			}
			if !tt.fallback {
				return
			}
			b.trip.endedAt = time.Time{}
			b.ruleSpot(at(tt.at + spotRetry))
			if b.trip.v.active() {
				t.Fatal("trip planned within fareRetry")
			}
			b.trip.endedAt = time.Time{}
			b.spot.retryAt = time.Time{}
			b.ruleSpot(at(tt.at + fareRetry))
			if !b.trip.v.active() {
				t.Fatal("no trip past fareRetry")
			}
		})
	}
}

// TestPartyFareReceiver checks the carried member's side (#970): it accepts
// the trade request of its fare's giver only, offers nothing, confirms
// once the giver confirmed its adena, and cancels a giver's offer of
// anything but adena.
func TestPartyFareReceiver(t *testing.T) {
	adena := TradeItem{ObjectID: 9, TemplateID: adenaID, Count: 800}
	tests := []struct {
		name    string
		giver   int32
		offer   TradeItem
		accepts bool
		want    actionKind
	}{
		{name: "its giver's adena", giver: slotLeaderID, offer: adena, accepts: true, want: actTradeConfirm},
		{name: "its giver's other item", giver: slotLeaderID, offer: TradeItem{ObjectID: 10, TemplateID: 1060, Count: 1}, accepts: true, want: actTradeCancel},
		{name: "no debt from that player", giver: slotMateID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newPartyTripMember(t, 200, Point{X: 50})
			b.world.Self.Name = "Carried"
			b.cfg.PartyClaims = NewPartyClaims()
			b.setCarried(true)
			b.cfg.PartyClaims.callFare("Carried", fareDebt{leader: "Leader", receiver: selfID, amount: 800, price: 1000})
			if !b.cfg.PartyClaims.takeFare("Carried", "Leader", tt.giver) {
				t.Fatal("takeFare = false")
			}
			handleAt(t, b, at(time.Second), SendTradeRequest{SenderID: slotLeaderID})
			a, ok := b.ruleTrade(at(time.Second))
			if want := answerTradeAction(tt.accepts, slotLeaderID); !ok || string(a.payload) != string(want.payload) {
				t.Fatalf("answer %+v %v, want accept %v", a, ok, tt.accepts)
			}
			if !tt.accepts {
				return
			}
			b.tradeSent(a, at(time.Second))
			handleAt(t, b, at(2*time.Second), TradeStart{PartnerID: slotLeaderID})
			if a, ok := b.ruleTrade(at(2 * time.Second)); !ok || a.kind != actHold {
				t.Fatalf("before the giver's add: %+v %v, want a hold", a, ok)
			}
			handleAt(t, b, at(3*time.Second), TradeOtherAdd{Item: tt.offer}, TradePressOtherOk{})
			if a, ok := b.ruleTrade(at(3 * time.Second)); !ok || a.kind != tt.want {
				t.Fatalf("after the giver's confirm: %+v %v, want kind %d", a, ok, tt.want)
			}
		})
	}
}

// TestPartyFareFarWalk checks the fallback's far walk for a leader
// carrying a stranded member (#970): the route must be safe for the lowest
// member, so an aggressive level 7 spot across the way, safe for the
// level 5 leader alone, keeps a party with a level 3 carried member in
// place; with nothing across it the leader claims the far spot for both.
func TestPartyFareFarWalk(t *testing.T) {
	far := testSpot("far", 6500, 500, 3, 5, 9)
	aggro7 := aggroSpot("wolves", across, 7, 300)
	aggro7.MaxLevel = 8
	tests := []struct {
		name  string
		spots []datapack.Spot
		party bool
		claim bool
	}{
		{name: "solo, level 7 across", spots: []datapack.Spot{far, aggro7}, claim: true},
		{name: "carrying a level 3, level 7 across", spots: []datapack.Spot{far, aggro7}, party: true},
		{name: "carrying a level 3, nothing across", spots: []datapack.Spot{far}, party: true, claim: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newSpotBrain(t, 5, tt.spots...)
			b.world.Self.move = stopAt(farFrom)
			nearPolicy(b)
			b.persona.Spots.FarWalk = 10000
			if tt.party {
				b.cfg.link = newSlotLink(standing{})
				b.setPartySlot(lead("Abel"))
				feed(t, b, 0, leadWindow(mate(abelID, 3)))
				b.cfg.PartyClaims = NewPartyClaims()
				b.cfg.PartyClaims.carry("Abel", true, 0)
			}
			b.ruleSpot(at(time.Second))
			if b.spot.held != tt.claim || tt.claim && b.spot.idx != 0 {
				t.Fatalf("held %v idx %d, want claim %v of the far spot", b.spot.held, b.spot.idx, tt.claim)
			}
			if want := 1 + len(b.world.Party.Members); tt.claim && b.spot.weight != want {
				t.Fatalf("weight %d, want %d", b.spot.weight, want)
			}
		})
	}
}

// TestPartyLeaderNotCarried checks a stranded bot that forms its own party
// as its leader is not carried, so it may hand the fares (#970); one that
// joins another's party stranded is.
func TestPartyLeaderNotCarried(t *testing.T) {
	tests := []struct {
		name    string
		window  PartySmallWindowAll
		carried bool
	}{
		{name: "leads", window: leadWindow(mate(abelID, 20))},
		{name: "joins", window: PartySmallWindowAll{LeaderID: abelID, Loot: lootByTurn, Members: []PartyMember{mate(abelID, 20)}}, carried: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newSpotBrain(t, 8)
			b.world.Self.Name = "Lead"
			b.cfg.PartyClaims = NewPartyClaims()
			b.spot.why = noSpotNone
			feed(t, b, 0, tt.window)
			if b.partyStrand.carried != tt.carried {
				t.Fatalf("carried %v, want %v", b.partyStrand.carried, tt.carried)
			}
		})
	}
}

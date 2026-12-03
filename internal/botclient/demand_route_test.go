package botclient

import (
	"bytes"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The routing and fulfillment fixture (DH6, #1059): a customer's demand
// piece drPiece no merchant sells, at drRef reference price (a merchant
// pays half), the customer paying drPays of its most drMost.
const (
	drPiece    int32 = 9301
	drPieceObj int32 = 0x10000e01
	drRef      int32 = 4000
	drMost     int64 = 9000
	drPays     int64 = 6000
	drCustomer int32 = 0x10000e11
	drAdena    int32 = 20000
)

// setNow moves b's fake clock to now.
func setNow(b *Brain, now time.Time) {
	c := b.clock.(*fakeClock)
	c.mu.Lock()
	c.now = now
	c.mu.Unlock()
}

// drPair is a holder (selfID) carrying drPiece with a town arrival behind
// it and a customer (hoCustomer) posting it at drPays, both at the origin
// of one board town, neither a workshop, the customer's floor 0; each
// sees the other.
func drPair(t *testing.T) (holder, cust *Brain, r *StoreRegistry) {
	t.Helper()
	r = NewStoreRegistry([]Point{{}, {X: 100000}}, nil, 5, 150)
	holder = withSale(newPrivateBrain(t, adenaStack(1000), lootStack(drPieceObj, drPiece, 1)))
	holder.cfg.Market = r
	holder.cfg.Travel.prices[drPiece] = drRef
	holder.townArrival()
	cust = withSale(newPrivateBrain(t, adenaStack(drAdena)))
	cust.world.Self.ObjectID = hoCustomer
	cust.cfg.Market = r
	keepNoFloor(cust)
	cust.demand.sent = []demandPiece{{item: drPiece, most: drMost, pays: drPays, units: 1}}
	r.setDemand(hoCustomer, cust.demand.sent)
	hoDeliver(t, holder, t0, CharInfo{ObjectID: hoCustomer, Name: "customer", Pos: Point{X: 20}})
	hoDeliver(t, cust, t0, CharInfo{ObjectID: selfID, Name: "holder", Pos: Point{}})
	return holder, cust, r
}

// TestCustomerSaleFlow runs a customer sale end to end (DH6): a finder that
// holds a piece a customer demands posts it on a town arrival at the
// customer's pays, naming the customer; the customer claims it in that
// town and stands ready; the finder sends its one trade request; the
// customer adds the price in adena first, the finder the piece, the
// customer confirms and the finder last. Both sides end the sale.
func TestCustomerSaleFlow(t *testing.T) {
	holder, cust, r := drPair(t)
	now := at(time.Second)
	if _, ok := holder.ruleHandover(now); !ok || !holder.hand.sells || holder.hand.sale != drPiece || int64(holder.hand.price) != drPays {
		t.Fatalf("holder hand-over %+v, want the piece's sale posted at the customer's pays", holder.hand)
	}
	v := boardView(t, r, now)
	if len(v.handovers) != 1 {
		t.Fatalf("hand-overs %+v, want one", v.handovers)
	}
	if e := v.handovers[0]; e.item != drPiece || int64(e.price) != drPays || e.customer != selfID || !slices.Equal(e.crafters, []int32{hoCustomer}) || e.recipe != 0 {
		t.Fatalf("post %+v, want the piece at the pays naming the customer", e)
	}

	now = at(2 * time.Second)
	if a, ok := cust.ruleHandover(now); !ok || a.kind != 0 || !cust.hand.buys || cust.hand.scroll != drPiece || int64(cust.hand.pays) != drPays {
		t.Fatalf("customer %+v %+v %v, want the sale claimed and the turn held", cust.hand, a, ok)
	}
	if st, _ := (hoPair{r: r}).state(now); st != handoverReady {
		t.Fatalf("board %v, want ready", st)
	}

	now = at(3 * time.Second)
	a, ok := holder.ruleHandover(now)
	if !ok || a.kind != actTradeRequest || !reflect.DeepEqual(a.payload, botwire.EncodeTradeRequest(hoCustomer)) {
		t.Fatalf("holder action %+v %v, want a trade request to the customer", a, ok)
	}
	holder.tradeSent(a, now)
	hoDeliver(t, cust, now, SendTradeRequest{SenderID: selfID})
	if a, ok := cust.ruleTrade(now); !ok || a.kind != actAnswerTrade || !bytes.Equal(a.payload, answerTradeAction(true, selfID).payload) {
		t.Fatalf("customer answer %+v, want an accept", a)
	}
	cust.tradeSent(answerTradeAction(true, selfID), now)
	pieceRow := TradeItem{ObjectID: drPieceObj, TemplateID: drPiece, Count: 1}
	adenaRow := TradeItem{ObjectID: 100, TemplateID: adenaID, Count: int32(drPays)}
	hoDeliver(t, holder, now, TradeStart{PartnerID: hoCustomer, Items: []TradeItem{{ObjectID: 100, TemplateID: adenaID, Count: 1000}, pieceRow}})
	hoDeliver(t, cust, now, TradeStart{PartnerID: selfID, Items: []TradeItem{{ObjectID: 100, TemplateID: adenaID, Count: drAdena}}})

	now = at(4 * time.Second)
	if a := holder.tradeStep(now); a.kind != 0 {
		t.Fatalf("holder step %+v before the price, want none", a)
	}
	a = cust.tradeStep(now)
	if a.kind != actTradeAdd || !reflect.DeepEqual(a.payload, botwire.EncodeAddTradeItem(100, int32(drPays))) {
		t.Fatalf("customer step %+v, want the price's add", a)
	}
	cust.tradeSent(a, now)
	hoDeliver(t, cust, now, TradeOwnAdd{Item: adenaRow})
	hoDeliver(t, holder, now, TradeOtherAdd{Item: adenaRow})
	a = holder.tradeStep(now)
	if a.kind != actTradeAdd || !reflect.DeepEqual(a.payload, botwire.EncodeAddTradeItem(drPieceObj, 1)) {
		t.Fatalf("holder step %+v, want the piece's add", a)
	}
	holder.tradeSent(a, now)
	hoDeliver(t, holder, now, TradeOwnAdd{Item: pieceRow})
	hoDeliver(t, cust, now, TradeOtherAdd{Item: pieceRow})
	if a := holder.tradeStep(now); a.kind != 0 {
		t.Fatalf("holder step %+v before the customer's confirm, want none", a)
	}
	if a := cust.tradeStep(now); a.kind != actTradeConfirm {
		t.Fatalf("customer step %+v, want its confirm", a)
	}
	cust.tradeSent(tradeConfirmAction(), now)
	hoDeliver(t, cust, now, TradePressOwnOk{})
	hoDeliver(t, holder, now, TradePressOtherOk{})
	if a := holder.tradeStep(now); a.kind != actTradeConfirm {
		t.Fatalf("holder step %+v, want its confirm", a)
	}
	holder.tradeSent(tradeConfirmAction(), now)

	now = at(5 * time.Second)
	hoDeliver(t, cust, now, TradePressOtherOk{}, SendTradeDone{Success: true}, InventoryUpdate{Changes: []ItemChange{
		{State: ItemAdded, Item: lootStack(0x2a02, drPiece, 1)}, {State: ItemModified, Item: adenaStack(drAdena - int32(drPays))},
	}})
	hoDeliver(t, holder, now, TradePressOwnOk{}, SendTradeDone{Success: true}, InventoryUpdate{Changes: []ItemChange{
		{State: ItemRemoved, Item: lootStack(drPieceObj, drPiece, 1)}, {State: ItemModified, Item: adenaStack(1000 + int32(drPays))},
	}})
	if st, _ := (hoPair{r: r}).state(now); st != handoverDone || holder.hand.id != 0 || holder.hand.sells || cust.hand.claim != 0 || cust.hand.buys {
		t.Fatalf("board %v holder %+v customer %+v, want done and both sides over", st, holder.hand, cust.hand)
	}
	if _, held := cust.ruleHandover(now); held {
		t.Fatal("customer held after its purchase")
	}
}

// TestCustomerSalePost checks the finder's post and the customer's claim
// (DH6): no post when the pays is no more than a merchant pays, when the
// only buyer is the finder itself, with no buyer, or of a piece the finder
// keeps for its own use (keepsOwn); the customer claims
// only while the adena past its gear floor pays the price, its demand
// still holds the piece at that price and it carries none yet, and only in
// the post's town.
func TestCustomerSalePost(t *testing.T) {
	tests := []struct {
		name        string
		edit        func(holder, cust *Brain, r *StoreRegistry)
		post, claim bool
	}{
		{name: "posted and claimed", post: true, claim: true},
		{name: "pays at the merchant's", edit: func(h, _ *Brain, _ *StoreRegistry) { h.cfg.Travel.prices[drPiece] = int32(drPays) * 2 }},
		{name: "no buyer", edit: func(_, _ *Brain, r *StoreRegistry) { r.setDemand(hoCustomer, nil) }},
		{name: "the finder's own demand", edit: func(h, _ *Brain, r *StoreRegistry) {
			r.setDemand(hoCustomer, nil)
			r.setDemand(selfID, []demandPiece{{item: drPiece, most: drMost, pays: drPays, units: 1}})
		}},
		{name: "a workshop finder", edit: func(h, _ *Brain, _ *StoreRegistry) { h.persona.Workshop.TownMax = 1 }},
		{name: "the piece kept for the finder's use", edit: func(h, _ *Brain, _ *StoreRegistry) { h.persona.Shop.Keep = []int32{drPiece} }},
		{name: "the customer carries the piece already", edit: func(_, c *Brain, _ *StoreRegistry) {
			c.world.Inventory.Items[0x2a02] = lootStack(0x2a02, drPiece, 1)
		}, post: true},
		{name: "the customer short of the price", edit: func(_, c *Brain, _ *StoreRegistry) {
			c.world.Inventory.Items[100] = adenaStack(int32(drPays) - 1)
		}, post: true},
		{name: "the customer's demand dropped", edit: func(_, c *Brain, _ *StoreRegistry) { c.demand.sent = nil }, post: true},
		{name: "the customer in another town", edit: func(_, c *Brain, _ *StoreRegistry) {
			c.world.Self.move = motion{from: Point{X: 100000}, to: Point{X: 100000}}
		}, post: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			holder, cust, r := drPair(t)
			if tt.edit != nil {
				tt.edit(holder, cust, r)
			}
			holder.ruleHandover(at(time.Second))
			if got := holder.hand.sells; got != tt.post {
				t.Fatalf("posted %v (%+v), want %v", got, holder.hand, tt.post)
			}
			cust.ruleHandover(at(2 * time.Second))
			if got := cust.hand.buys; got != tt.claim {
				t.Fatalf("claimed %v (%+v), want %v", got, cust.hand, tt.claim)
			}
		})
	}
}

// drDemandBrain is newDemandBrain with no workshop want and a customer's
// demand piece drPiece at pays, which the Turek drops at 2.48 %, its
// ledger rebuilt.
func drDemandBrain(t *testing.T, pays int64, spots ...datapack.Spot) *Brain {
	t.Helper()
	b := newDemandBrain(t, 27, spots...)
	m, r := b.cfg.Travel, b.cfg.Market
	m.prices[drPiece] = drRef
	m.drops = indexDrops(map[int32]datapack.NPC{dhTurek: dropsOf(datapack.DropKindDrop, 100, drPiece, 2.48, 1, 1)})
	r.setWants(dhWorkshop, nil)
	r.setDemand(drCustomer, []demandPiece{{item: drPiece, most: 400_000, pays: pays, units: 1}})
	r.rebuildLedger(t0)
	return b
}

// TestDemandCustomerPieceRanks checks who hunts a customer's piece (DH6): a
// level 27 Scavenger with no workshop ranks the Turek spot that drops a
// piece a customer posts over its adena-best one, at the customer's pays
// times the demand weight. A customer at its adena floor keeps its piece on
// the board at pays 0 and draws no hunter; nor does the bot's own demand,
// a workshop's or a claim bound full.
func TestDemandCustomerPieceRanks(t *testing.T) {
	const other1, other2 int32 = 0x10000f11, 0x10000f12
	tests := []struct {
		name  string
		pays  int64
		edit  func(b *Brain)
		worth float64
	}{
		{name: "the piece", pays: 200_000, worth: 200_000},
		{name: "pays 0 at the floor", pays: 0},
		{name: "the bot's own demand", pays: 200_000, edit: func(b *Brain) {
			b.demand.sent = []demandPiece{{item: drPiece, most: 400_000, pays: 200_000, units: 1}}
		}},
		{name: "a workshop", pays: 200_000, edit: func(b *Brain) { b.persona.Workshop.TownMax = 1 }},
		{name: "claims full", pays: 200_000, edit: func(b *Brain) {
			b.cfg.Market.claimWant(other1, drPiece, false, wantClaimTTL, t0)
			b.cfg.Market.claimWant(other2, drPiece, false, wantClaimTTL, t0)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := drDemandBrain(t, tt.pays, dhSpot("adena", 1000, dhBandMob, 25), dhSpot("turek", 3000, dhTurek, 24))
			if tt.edit != nil {
				tt.edit(b)
			}
			if got := b.huntWants()[drPiece]; got != tt.worth {
				t.Fatalf("piece worth %v, want %v", got, tt.worth)
			}
			want := []int{0, 1}
			if tt.worth > 0 {
				want = []int{1, 0}
			}
			if order, _ := b.claimOrder(dhCands(b), at(time.Second)); !slices.Equal(order, want) {
				t.Fatalf("claim order %v, want %v", order, want)
			}
			v := boardView(t, b.cfg.Market, at(time.Second))
			if !slices.ContainsFunc(v.demand, func(d marketDemand) bool { return d.item == drPiece && d.pays == tt.pays }) {
				t.Fatalf("board demand %+v, want the piece kept at pays %d", v.demand, tt.pays)
			}
		})
	}
}

// TestDemandPiecesPays checks the customer's pays (DH6): its most bounded
// by the adena past its gear tier's floor, 0 at the floor with the piece
// kept, and the ledger hunting the piece at the pays, not the most.
func TestDemandPiecesPays(t *testing.T) {
	for _, adena := range []int32{1000000, 300000, 0} {
		c := newBoardTripBrain(t, sellerObj, marketSellRow{item: salamanderMail, count: 1, price: mailPrice})
		for id, it := range c.world.Inventory.Items {
			if it.TemplateID == adenaID {
				it.Count = adena
				c.world.Inventory.Items[id] = it
			}
		}
		left := max(int64(adena)-c.floor(tierGear), 0)
		c.readBoard(t0)
		ps := c.demandPieces()
		if len(ps) != 1 || ps[0].item != salamanderMail || ps[0].most != 429000*3/2 || ps[0].pays != min(ps[0].most, left) {
			t.Fatalf("adena %d: pieces %+v, want the mail at most %d pays %d", adena, ps, 429000*3/2, min(int64(429000*3/2), left))
		}
		r := c.cfg.Market
		r.setDemand(selfID, ps)
		r.rebuildLedger(t0)
		if it, ok := r.Ledger().Item(salamanderMail); !ok || it.Hunt != ps[0].pays {
			t.Fatalf("adena %d: ledger %+v, want hunt %d", adena, it, ps[0].pays)
		}
	}
}

// TestDemandKeepJunk checks the demand keep (DH6): a carried item a buyer
// posts more for than a merchant pays is no junk for DemandSettings.Keep
// from its loot, while the load stays under the half-speed band; past the
// keep, in that band, with keep 0 or a pays no more than a merchant pays
// it is junk as before.
func TestDemandKeepJunk(t *testing.T) {
	tests := []struct {
		name string
		pays int64
		edit func(b *Brain)
		at   time.Duration
		junk bool
	}{
		{name: "kept", pays: 200_000, at: time.Hour},
		{name: "keep passed", pays: 200_000, at: 2 * time.Hour, junk: true},
		{name: "the half-speed band", pays: 200_000, at: time.Minute, edit: func(b *Brain) {
			b.world.Self.Load, b.world.Self.MaxLoad = 700, 1000
		}, junk: true},
		{name: "keep 0", pays: 200_000, at: time.Minute, edit: func(b *Brain) {
			b.cfg.Spots.SetDemand(DemandSettings{Weight: 1, Hold: time.Hour})
		}, junk: true},
		{name: "pays at the merchant's", pays: int64(drRef) / 2, at: time.Minute, junk: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := drDemandBrain(t, tt.pays)
			b.persona.Shop.SellAt = 1
			if tt.edit != nil {
				tt.edit(b)
			}
			b.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: lootStack(drPieceObj, drPiece, 1)}}}, t0)
			b.demandKeepTick(t0)
			setNow(b, at(tt.at))
			if _, junk := b.junk()[drPieceObj]; junk != tt.junk {
				t.Fatalf("junk %v at %v, want %v", junk, tt.at, tt.junk)
			}
		})
	}
}

// TestDemandPartyRouting checks a demand party's routing (DH6) to a
// receiver that is no workshop: a mate leaves the order's item of its kill
// on the ground for the receiver holding the order lease, which picks it
// up; once the party ends the mate trades over what it took of the order's
// items, and the receiver accepts and takes them.
func TestDemandPartyRouting(t *testing.T) {
	recv, mate := craftLootPair(t)
	recv.persona.Workshop = WorkshopPolicy{}
	recv.cfg.Ground.keepOrder(pcID, []int32{huntPlate}, t0)
	recv.keeperTick(t0)
	if !slices.Equal(recv.ploot.orders, []int32{huntPlate}) || !recv.keeperTakes(plateOnGround) {
		t.Fatalf("receiver orders %v, want the plate kept", recv.ploot.orders)
	}
	handleAll(t, mate, mateKill(plateOnGround))
	if rule, a := mate.decide(at(time.Second)); rule == "loot" {
		t.Fatalf("mate loots %+v, want the plate left for the receiver", a)
	}
	if mate.ploot.recv != pcID {
		t.Fatalf("mate receiver %d, want %d", mate.ploot.recv, pcID)
	}
	handleAll(t, recv, selfKill(plateOnGround))
	if a, ok := recv.ruleLoot(at(time.Second)); !ok || a.kind != actPickup || a.object != plateOnGround.ObjectID {
		t.Fatalf("receiver ruleLoot = %+v %v, want the plate's pickup", a, ok)
	}

	// The mate took one plate while the receiver was away; the party ends.
	plate := Item{ObjectID: 0x30000031, TemplateID: huntPlate, Count: 1}
	mate.world.Apply(InventoryUpdate{Changes: []ItemChange{{State: ItemAdded, Item: plate}}}, at(time.Second))
	mate.world.Party = Party{}
	mate.world.Objects[pcID] = &Object{Kind: KindPlayer}
	recv.world.Objects[selfID] = &Object{Kind: KindPlayer}
	rule, a := mate.decide(at(2 * time.Second))
	if rule != "craftgive" || !bytes.Equal(a.payload, botwire.EncodeTradeRequest(pcID)) || !mate.ploot.toRecv {
		t.Fatalf("decide = %q % x (%+v), want craftgive's trade request to the receiver", rule, a.payload, mate.ploot)
	}
	mate.tradeSent(a, at(2*time.Second))
	handleAt(t, recv, at(2*time.Second), SendTradeRequest{SenderID: selfID})
	if a, ok := recv.ruleTrade(at(2 * time.Second)); !ok || !bytes.Equal(a.payload, answerTradeAction(true, selfID).payload) {
		t.Fatalf("receiver answer %+v %v, want an accept", a, ok)
	}
	row := TradeItem{ObjectID: plate.ObjectID, TemplateID: huntPlate, Count: 1}
	handleAt(t, mate, at(3*time.Second), TradeStart{PartnerID: pcID, Items: []TradeItem{row}})
	a, _ = mate.ruleTrade(at(3 * time.Second))
	if !bytes.Equal(a.payload, botwire.EncodeAddTradeItem(plate.ObjectID, 1)) {
		t.Fatalf("mate adds % x, want the plate", a.payload)
	}
	mate.tradeSent(a, at(3*time.Second))
	handleAt(t, mate, at(4*time.Second), TradeOwnAdd{Item: row})
	if a, _ := mate.ruleTrade(at(4 * time.Second)); a.kind != actTradeConfirm {
		t.Fatalf("mate after its add: %+v, want a confirm", a)
	}
	handleAt(t, recv, at(3*time.Second), TradeStart{PartnerID: selfID})
	handleAt(t, recv, at(4*time.Second), TradeOtherAdd{Item: row}, TradePressOtherOk{})
	if a, _ := recv.ruleTrade(at(4 * time.Second)); a.kind != actTradeConfirm {
		t.Fatalf("receiver after the mate's confirm: %+v, want a confirm", a)
	}
	handleAt(t, mate, at(5*time.Second), TradePressOwnOk{}, TradePressOtherOk{}, SendTradeDone{Success: true})
	if mate.ploot.to != 0 || mate.ploot.toRecv || len(mate.ploot.aside) != 0 {
		t.Fatalf("mate %+v after the trade, want the hand-over over", mate.ploot)
	}
}

// TestDemandPartyLeader checks the demand party leader's part (DH6): at its
// hunt's spot it holds the order lease for the receiver its hunt names and
// a want claim on the order's item under the receiver's id; with the hunt
// gone the hunting claim is released.
func TestDemandPartyLeader(t *testing.T) {
	band, low := testSpot("band", 1000, 0, 32, 35, 9), testSpot("low", 3000, 0, 22, 24, 9)
	b := newLeadSpotBrain(t, 34, []PartyMember{mate(abelID, 34)}, band, low)
	r := NewStoreRegistry(nil, b.cfg.Travel, 5, 150)
	b.cfg.Market, b.cfg.Ground = r, NewGroundClaims()
	b.world.Party.Loot = partyLootFindersKeepers
	r.setDemand(drCustomer, []demandPiece{{item: drPiece, most: drMost, pays: drPays, units: 1}})
	name := leadNames[abelID]
	b.setPartySlot(Command{Kind: CommandLead, Arg: "Abel Beth Cole", Hunt: &PartyHunt{NPC: 20001, Level: 24, Spot: "low", Items: []int32{drPiece}, Receiver: name}})
	now := at(time.Second)
	b.pickSpot(now)
	if !b.huntHolds() || b.huntReceiver() != abelID {
		t.Fatalf("hunt holds %v receiver %d, want the hunt's spot and %d", b.huntHolds(), b.huntReceiver(), abelID)
	}
	b.keeperTick(now)
	if got := b.cfg.Ground.orderItems(abelID, now); !slices.Equal(got, []int32{drPiece}) {
		t.Fatalf("receiver's lease %v, want the piece", got)
	}
	b.partyClaims(now)
	want := []wantClaim{{bot: abelID, item: drPiece}}
	if v := boardView(t, r, now); !reflect.DeepEqual(v.claims, want) {
		t.Fatalf("claims %+v, want %+v", v.claims, want)
	}
	b.setPartySlot(lead("Abel Beth Cole"))
	b.partyClaims(at(2 * time.Second))
	if v := boardView(t, r, at(2*time.Second)); len(v.claims) != 0 {
		t.Fatalf("claims %+v after the hunt, want none", v.claims)
	}
}

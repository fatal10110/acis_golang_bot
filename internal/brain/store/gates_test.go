package store

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
)

// TestStartGatesOfTheState holds the opening to the bot's own state and what it carries: a bot on the
// move, casting, in a trade window, or carrying only an item the shop keeps, opens no store.
func TestStartGatesOfTheState(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
	}{
		{"moving", func(r *rig) {
			r.w.Apply(botclient.MoveToLocation{ObjectID: selfID, Dest: Point{X: 5000}}, at(time.Second))
		}},
		{"casting", func(r *rig) {
			r.w.Apply(botclient.MagicSkillUse{CasterID: selfID, HitTime: time.Minute}, at(time.Second))
		}},
		{"a trade window", func(r *rig) {
			r.w.Apply(botclient.TradeStart{PartnerID: leaderID}, at(time.Second))
		}},
		{"only an item the shop keeps", func(r *rig) {
			r.cfg.Persona.Shop.Keep = []int32{skinID}
			r.s.d.Shop = shop.New(shop.Deps{World: r.w, Persona: &r.cfg.Persona, Travel: r.cfg.Travel})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 1000, adena(1000), skinLoot)
			r.stoodAt = at(-time.Hour)
			tt.setup(r)
			if a, ok := r.decide(at(time.Second)); ok || a.Kind() != 0 || r.s.Active() || r.cfg.Stores.Open() != 0 {
				t.Errorf("wrote %v %v active %v, want no opening", a.Kind(), ok, r.s.Active())
			}
		})
	}
}

// TestADroppedManageFrameKeepsItsPlace holds the opening whose manage frame the pacer dropped: its place
// stays claimed (a full town does not turn it away) and the frame is written again, and the place goes back
// the moment the bot may open no more.
func TestADroppedManageFrameKeepsItsPlace(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.stoodAt = at(-time.Hour)
	r.cfg.Stores = botclient.NewStoreRegistry([]Point{{}}, nil, 1, 150)
	for i := range 2 {
		// Written by the rule and never told to Sent: the pacer dropped it.
		if a, ok := r.s.Rule(at(time.Duration(i+1) * time.Second)); !ok || a.Kind() != botclient.ActStoreManage {
			t.Fatalf("decision %d: %v %v, want the manage frame again", i, a.Kind(), ok)
		}
	}
	if r.cfg.Stores.Open() != 1 {
		t.Fatalf("%d places claimed, want the one", r.cfg.Stores.Open())
	}
	r.w.Self.InCombat = true
	if a, ok := r.s.Rule(at(3 * time.Second)); ok || a.Kind() != 0 {
		t.Fatalf("in combat: %v %v, want no opening", a.Kind(), ok)
	}
	if r.cfg.Stores.Open() != 0 || r.s.claimed {
		t.Errorf("%d places claimed (claimed %v), want it given back once the bot may not open", r.cfg.Stores.Open(), r.s.claimed)
	}
}

// TestAttackedByAnAttacker quits the store of a bot a creature hit recently, though it is in no combat
// and nobody walked up to it.
func TestAttackedByAnAttacker(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.opened(at(time.Second), skinCand)
	if a, ok := r.decide(at(time.Minute)); !ok || a.Kind() != 0 || !r.s.Active() {
		t.Fatalf("nobody hit it: %v %v active %v, want the store held", a.Kind(), ok, r.s.Active())
	}
	r.w.HitBy(wolfID, 5, at(time.Minute))
	if a, ok := r.decide(at(time.Minute)); !ok || a.Kind() != botclient.ActStoreQuit {
		t.Fatalf("hit: %v %v, want the quit", a.Kind(), ok)
	}
}

// TestCalledAfterTheQuitForAnAttackStillStands holds the session already quit for an attack: a call
// afterwards writes no second quit, and the stand-up goes on.
func TestCalledAfterTheQuitForAnAttackStillStands(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.opened(at(time.Second), skinCand)
	r.w.Self.Sitting, r.w.Self.InCombat = true, true
	if a, ok := r.decide(at(time.Minute)); !ok || a.Kind() != botclient.ActStoreQuit || !r.s.Stands() {
		t.Fatalf("attacked: %v %v stands %v, want the quit and the stand-up pending", a.Kind(), ok, r.s.Stands())
	}
	r.w.Party.LeaderID = leaderID
	if a, ok := r.decide(at(time.Minute + time.Second)); !ok || a.Kind() != 0 || !r.s.Stands() {
		t.Errorf("called: %v %v stands %v, want no second quit and the stand-up kept", a.Kind(), ok, r.s.Stands())
	}
}

// TestCalledAfterTheStoreClosed holds a store the server shows closed (sold out): a call afterwards writes
// no quit, the session ends counting its sales.
func TestCalledAfterTheStoreClosed(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.opened(at(time.Second), skinCand)
	r.w.Self.StoreType = 0
	r.w.Party.LeaderID = leaderID
	if a, ok := r.decide(at(time.Minute)); !ok || a.Kind() != 0 || r.s.Active() {
		t.Errorf("called after it closed: %v %v active %v, want it ended with no quit", a.Kind(), ok, r.s.Active())
	}
}

// TestCalledByAPanelOrder holds the panel orders: a GM's follow or assist takes a bot that leads no party
// out of its store, a bot with no order stays.
func TestCalledByAPanelOrder(t *testing.T) {
	const gm = int32(0x10000009)
	for _, text := range []string{"follow", "assist", ""} {
		t.Run(text, func(t *testing.T) {
			r := newRig(t, 1000, adena(1000), skinLoot)
			r.w.Apply(botclient.CharInfo{ObjectID: gm, Name: "Gm", Pos: Point{X: 100}, RunSpeed: 100, WalkSpeed: 50, Running: true}, t0)
			r.cfg.Persona.Features |= 1<<botclient.FeaturePanelOrders | 1<<botclient.FeatureParty
			r.cfg.AttachLink()
			r.cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{gm}})
			o := orders.New(orders.Deps{World: r.w, Persona: &r.cfg.Persona, Cfg: r.cfg})
			r.s.d.Orders = o
			r.opened(at(time.Second), skinCand)
			if text != "" {
				o.Heard(botclient.CreatureSay{ObjectID: gm, Type: botclient.ChatTell, Name: "Gm", Text: text}, at(time.Second))
				if o.Followed() == 0 && o.Assisted() == 0 {
					t.Fatalf("the order %q was not taken", text)
				}
			}
			a, ok := r.decide(at(time.Minute))
			called := text != ""
			if got := a.Kind() == botclient.ActStoreQuit; !ok || got != called {
				t.Errorf("order %q: wrote %v %v, want a quit %v", text, a.Kind(), ok, called)
			}
		})
	}
}

// TestStandUpWithNoToggle holds the session quit for an attack on a store with no stand-up toggle wired:
// the session ends where the toggle would be called.
func TestStandUpWithNoToggle(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.s.Wire(nil)
	r.opened(at(time.Second), skinCand)
	r.w.Self.Sitting, r.w.Self.InCombat = true, true
	r.decide(at(time.Minute))
	r.w.Self.StoreType = 0
	if a, ok := r.decide(at(time.Minute + time.Second)); ok || a.Kind() != 0 || r.s.Active() {
		t.Errorf("closed, seated, no toggle: %v %v active %v, want the session ended", a.Kind(), ok, r.s.Active())
	}
}

// TestAnAttackOnTheOpeningDoesNotStandALaterStore holds that the stand-up a session quit for an attack
// asked for ends with it: the bot that stood out of nothing (an opening with no store shown) leaves no
// stand-up behind for a later session that a call takes down.
func TestAnAttackOnTheOpeningDoesNotStandALaterStore(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.stoodAt = at(-time.Hour)
	if a, ok := r.decide(at(time.Second)); !ok || a.Kind() != botclient.ActStoreManage {
		t.Fatalf("opening: %v %v", a.Kind(), ok)
	}
	r.w.Self.InCombat = true
	if a, ok := r.decide(at(2 * time.Second)); !ok || a.Kind() != botclient.ActStoreQuit {
		t.Fatalf("attacked: %v %v, want the quit", a.Kind(), ok)
	}
	r.w.Self.InCombat = false
	r.opened(at(time.Hour), skinCand)
	r.w.Self.Sitting = true
	r.w.Party.LeaderID = leaderID
	if a, ok := r.decide(at(time.Hour + time.Minute)); !ok || a.Kind() != botclient.ActStoreQuit {
		t.Fatalf("called: %v %v, want the quit", a.Kind(), ok)
	}
	if r.s.Stands() || r.s.Active() {
		t.Errorf("stands %v active %v, want the call's quit to end the session with no stand-up of the attack's", r.s.Stands(), r.s.Active())
	}
}

// TestStopLeavesTheMarket holds the stop: the bot's listing on the market board goes with it.
func TestStopLeavesTheMarket(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.cfg.Market = botclient.NewStoreRegistry([]Point{{}}, nil, 5, 150)
	claim, ok := r.cfg.Market.Claim(Point{}, false)
	if !ok {
		t.Fatal("no place on the market")
	}
	var l Listing
	l.SetOwner(selfID)
	l.SetName("bot7")
	if !r.cfg.Market.Publish(claim, l, t0) {
		t.Fatal("the listing was not published")
	}
	listed := func() bool {
		v, _ := r.cfg.Market.Snapshot(0, t0)
		_, ok := v.Listing(selfID, 0)
		return ok
	}
	if !listed() {
		t.Fatal("the listing is not on the board")
	}
	r.s.Stop()
	if listed() {
		t.Error("the bot's listing is still on the board after its stop")
	}
}

// TestMetrics holds the counters a session moves: a session opened, and each listed row that sold.
func TestMetrics(t *testing.T) {
	reg := botmetrics.NewRegistry()
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.s.d.Metrics = reg.NewBot()
	r.opened(at(time.Second), skinCand)
	if got := reg.Collect(at(time.Second)).MarketStoreSessions["sell"]; got != 1 {
		t.Errorf("%d sell sessions counted, want 1", got)
	}
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemModified, Item: adena(1070)}, {State: botclient.ItemRemoved, Item: skinLoot},
	}}, at(time.Minute))
	r.s.CloseStore(at(time.Minute))
	if got := reg.Collect(at(time.Minute)).MarketStoreSells; got != 1 {
		t.Errorf("%d store sells counted, want 1", got)
	}
}

// TestExportedReadings holds the two readings the valuables and the workshop make of the store: whether the
// bot is called away, and whether it may start an opening's errand.
func TestExportedReadings(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	if r.s.Called() || !r.s.TradeReady(at(time.Second)) {
		t.Fatalf("a bot in no party: called %v, trade ready %v, want false and true", r.s.Called(), r.s.TradeReady(at(time.Second)))
	}
	r.w.Party.LeaderID = leaderID
	if !r.s.Called() || r.s.TradeReady(at(time.Second)) {
		t.Errorf("called by its leader: called %v, trade ready %v, want true and false", r.s.Called(), r.s.TradeReady(at(time.Second)))
	}
	r.w.Party.LeaderID = 0
	r.w.Self.InCombat = true
	if r.s.TradeReady(at(time.Second)) {
		t.Error("a bot in combat is trade ready")
	}
}

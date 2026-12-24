package store

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// quitCount is how many store quits the rig's kernel wrote.
func (r *rig) quitCount() int {
	n := 0
	for _, a := range r.sent {
		if a.Kind() == botclient.ActStoreQuit {
			n++
		}
	}
	return n
}

// TestOpeningFails takes a failed opening down: the manage list and the store shown are each waited for ReplyTimeout.
func TestOpeningFails(t *testing.T) {
	t.Run("no manage list", func(t *testing.T) {
		r := newRig(t, 1000, adena(1000), skinLoot)
		r.stoodAt = at(-time.Hour)
		r.decide(at(time.Second))
		if a, ok := r.decide(at(time.Second + ReplyTimeout)); !ok || a.Kind() != 0 {
			t.Fatalf("at the timeout: %v %v, want to wait still", a.Kind(), ok)
		}
		a, ok := r.decide(at(2*time.Second + ReplyTimeout))
		if !ok || a.Kind() != botclient.ActStoreQuit {
			t.Fatalf("past the timeout: %v %v, want the quit", a.Kind(), ok)
		}
		if r.s.Active() || r.cfg.Stores.Open() != 0 || !r.s.nextAt.Equal(at(2*time.Second+ReplyTimeout+5*time.Minute)) {
			t.Errorf("after the quit: active %v, %d places open, next %v, want it ended, released and Retry away", r.s.Active(), r.cfg.Stores.Open(), r.s.nextAt)
		}
	})
	t.Run("the store never shown", func(t *testing.T) {
		r := newRig(t, 1000, adena(1000), skinLoot)
		r.stoodAt = at(-time.Hour)
		r.decide(at(time.Second))
		r.manage(skinCand)
		r.decide(at(time.Second))
		r.decide(at(time.Second))
		if r.s.step != listed {
			t.Fatalf("step %d, want listed", r.s.step)
		}
		if a, ok := r.decide(at(2*time.Second + ReplyTimeout)); !ok || a.Kind() != botclient.ActStoreQuit {
			t.Fatalf("past the timeout: %v %v, want the quit", a.Kind(), ok)
		}
	})
	t.Run("a list the server refused", func(t *testing.T) {
		r := newRig(t, 1000, adena(1000), skinLoot)
		r.stoodAt = at(-time.Hour)
		r.decide(at(time.Second))
		r.manage(skinCand)
		r.decide(at(time.Second))
		r.decide(at(time.Second))
		// The server answers a refused row with the manage list again (FillSell): the opening is taken down.
		r.manage(skinCand)
		if a, ok := r.decide(at(2 * time.Second)); !ok || a.Kind() != botclient.ActStoreQuit {
			t.Fatalf("after the second manage list: %v %v, want the quit", a.Kind(), ok)
		}
	})
	t.Run("nothing to list", func(t *testing.T) {
		r := newRig(t, 1000, adena(1000), arrowsLoot)
		r.stoodAt = at(-time.Hour)
		// Nothing sells, so no opening starts at all.
		if a, ok := r.decide(at(time.Second)); ok || a.Kind() != 0 {
			t.Fatalf("with no loot: %v %v, want no decision", a.Kind(), ok)
		}
		// A manage list of candidates that price to nothing: the list is empty, the opening quits.
		r.s.setStep(askManage)
		r.manage(arrowsCand)
		r.decide(at(2 * time.Second))
		if a, ok := r.decide(at(2 * time.Second)); !ok || a.Kind() != botclient.ActStoreQuit {
			t.Fatalf("an empty list: %v %v, want the quit", a.Kind(), ok)
		}
	})
}

// TestManageListIgnored holds the manage list to the opening it asked for, of the bot's own sell store.
func TestManageListIgnored(t *testing.T) {
	for _, tt := range []struct {
		name  string
		owner int32
		kind  Kind
		step  step
	}{{"another owner's", leaderID, Sell, askManage}, {"a buy store's session", selfID, Buy, askManage}, {"no opening", selfID, Sell, idle}} {
		r := newRig(t, 1000, adena(1000), skinLoot)
		r.s.kind = tt.kind
		r.s.setStep(tt.step)
		r.s.ManageList(botclient.PrivateStoreManageListSell{OwnerID: tt.owner, Candidates: []botclient.StoreItem{skinCand}})
		if r.s.step != tt.step || r.s.candidates != nil {
			t.Errorf("%s: step %d, candidates %v, want it ignored", tt.name, r.s.step, r.s.candidates)
		}
	}
}

// TestSellCandidates adds the rows the server kept listed to the candidates, once.
func TestSellCandidates(t *testing.T) {
	kept := botclient.StoreItem{ObjectID: swordObj, TemplateID: swordID, Count: 1, Price: 700, ReferencePrice: 1000}
	got := sellCandidates(botclient.PrivateStoreManageListSell{
		Candidates: []botclient.StoreItem{skinCand},
		Listed:     []botclient.StoreItem{kept, {ObjectID: skinObj, TemplateID: skinID, Count: 4, Price: 7}, {ObjectID: 1, Count: 0}},
	})
	if len(got) != 2 || got[0].Count != 14 || got[1].ObjectID != swordObj || got[1].Price != 1000 {
		t.Errorf("candidates %+v, want the skin's 14 and the sword at its reference price", got)
	}
	if skinCand.Count != 10 {
		t.Error("the merge wrote into the caller's candidates")
	}
	if cands := []botclient.StoreItem{skinCand}; len(sellCandidates(botclient.PrivateStoreManageListSell{Candidates: cands})) != 1 {
		t.Error("a manage list with nothing kept changed the candidates")
	}
}

// TestHoldsAStoreItDidNotOpen holds a bot the server shows in a store: no decision below, and no frame.
func TestHoldsAStoreItDidNotOpen(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.w.Self.StoreType = storeShown
	for i := range 3 {
		if a, ok := r.decide(at(time.Duration(i) * time.Second)); !ok || a.Kind() != 0 {
			t.Fatalf("decision %d: %v %v, want to hold with no frame", i, a.Kind(), ok)
		}
	}
	if len(r.sent) != 0 {
		t.Errorf("frames %v, want none", r.kinds())
	}
}

// TestCalledLeaves quits a store of the bot that its party leader called away, counting what it sold and giving the
// place back, and leaves the bot seated, the follow rules' to stand up.
func TestCalledLeaves(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.opened(at(time.Second), skinCand)
	r.w.Party.LeaderID = leaderID
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemModified, Item: adena(1070)}, {State: botclient.ItemRemoved, Item: skinLoot},
	}}, at(time.Minute))
	a, ok := r.decide(at(time.Minute))
	if !ok || a.Kind() != botclient.ActStoreQuit || string(a.Payload()) != string(botwire.EncodeRequestPrivateStoreQuitSell()) {
		t.Fatalf("called: %v %v, want the quit", a.Kind(), ok)
	}
	if r.s.Active() || r.s.sold != 70 || r.cfg.Stores.Open() != 0 {
		t.Errorf("active %v sold %d open %d, want it ended with 70 sold and the place back", r.s.Active(), r.s.sold, r.cfg.Stores.Open())
	}
}

// TestLeaderDoesNotCallItself holds a bot that leads its party in its store.
func TestLeaderDoesNotCallItself(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.opened(at(time.Second), skinCand)
	r.w.Party.LeaderID = selfID
	if a, ok := r.decide(at(time.Minute)); !ok || a.Kind() != 0 || !r.s.Active() {
		t.Fatalf("leading: %v %v active %v, want the store held", a.Kind(), ok, r.s.Active())
	}
}

// TestCalledQuitsAForeignStoreOncePerRetry quits a store the server shows that the bot did not open, once, and again
// only Retry later; with the sent hook not wired (the always part only) the rule tells the quit itself.
func TestCalledQuitsAForeignStoreOncePerRetry(t *testing.T) {
	for _, wired := range []bool{true, false} {
		r := newRig(t, 1000, adena(1000), skinLoot)
		if !wired {
			r.s.wired, r.s.stand = false, nil
		}
		r.w.Self.StoreType = storeShown
		r.w.Party.LeaderID = leaderID
		for i := range 10 {
			now := at(time.Duration(i) * time.Minute / 2)
			a, ok := r.s.Rule(now)
			if ok && a.Kind() != 0 {
				r.sent = append(r.sent, a)
				if wired {
					r.s.Sent(a, now)
				}
			}
		}
		// The first decision quits; Retry (5 minutes) later, the tenth (at 4.5 minutes) is still within it.
		if got := r.quitCount(); got != 1 {
			t.Errorf("wired %v: %d quits in 4.5 minutes, want one", wired, got)
		}
		if a, ok := r.s.Rule(at(6 * time.Minute)); !ok || a.Kind() != botclient.ActStoreQuit {
			t.Errorf("wired %v: after Retry %v %v, want the quit again", wired, a.Kind(), ok)
		}
	}
}

// TestAttackedQuitsAndStands quits the store of a bot in combat, waits for the server to show it closed, stands the
// bot up and gives the turn back.
func TestAttackedQuitsAndStands(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.opened(at(time.Second), skinCand)
	r.w.Self.Sitting, r.w.Self.InCombat = true, true
	a, ok := r.decide(at(time.Minute))
	if !ok || a.Kind() != botclient.ActStoreQuit || !r.s.Stands() {
		t.Fatalf("attacked: %v %v stands %v, want the quit and the stand-up pending", a.Kind(), ok, r.s.Stands())
	}
	if a, ok := r.decide(at(time.Minute + time.Second)); !ok || a.Kind() != 0 {
		t.Fatalf("store still shown: %v %v, want to wait", a.Kind(), ok)
	}
	r.w.Self.StoreType = 0
	if a, ok := r.decide(at(time.Minute + 2*time.Second)); !ok || a.Kind() != botclient.ActSitStand {
		t.Fatalf("store closed: %v %v, want the stand-up", a.Kind(), ok)
	}
	r.w.Self.Sitting = false
	if a, ok := r.decide(at(time.Minute + 3*time.Second)); ok || a.Kind() != 0 || r.s.Active() {
		t.Fatalf("standing: %v %v active %v, want the turn handed back", a.Kind(), ok, r.s.Active())
	}
}

// TestStandWaitsOutTheStoreTimeout gives the server ReplyTimeout to show the store closed, then stands.
func TestStandWaitsOutTheStoreTimeout(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.opened(at(time.Second), skinCand)
	r.w.Self.InCombat = true
	r.decide(at(time.Minute))
	// The store is shown open still, past the wait: the session ends without a toggle (nothing to stand from).
	if a, ok := r.decide(at(time.Minute + ReplyTimeout + time.Second)); ok || a.Kind() != 0 || r.s.Active() {
		t.Fatalf("past the wait: %v %v active %v, want the session ended", a.Kind(), ok, r.s.Active())
	}
}

// TestThreat holds a monster and a flagged player walking up to the store to be an attack coming; a customer is none.
func TestThreat(t *testing.T) {
	for _, tt := range []struct {
		name string
		o    *botclient.Object
		want bool
	}{
		{"a monster", &botclient.Object{Kind: botclient.KindNPC, Attackable: true}, true},
		{"a summon", &botclient.Object{Kind: botclient.KindNPC, Attackable: true, Summon: true}, false},
		{"a merchant", &botclient.Object{Kind: botclient.KindNPC}, false},
		{"a flagged player", &botclient.Object{Kind: botclient.KindPlayer, PvPFlag: 1}, true},
		{"a player with karma", &botclient.Object{Kind: botclient.KindPlayer, Karma: 5}, true},
		{"a customer", &botclient.Object{Kind: botclient.KindPlayer}, false},
	} {
		r := newRig(t, 1000, adena(1000), skinLoot)
		r.opened(at(time.Second), skinCand)
		r.w.Objects[wolfID] = tt.o
		r.s.Threat(wolfID)
		if r.s.threat != tt.want {
			t.Errorf("%s: threat %v, want %v", tt.name, r.s.threat, tt.want)
		}
	}
	// Nobody walks up to no store, and an unknown creature is none.
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.w.Objects[wolfID] = &botclient.Object{Kind: botclient.KindNPC, Attackable: true}
	r.s.Threat(wolfID)
	r.s.setStep(open)
	r.s.Threat(999)
	if r.s.threat {
		t.Error("a threat noted with no store, or for an unknown creature")
	}
	// A store the server shows counts as one.
	r.s.setStep(idle)
	r.w.Self.StoreType = storeShown
	r.s.Threat(wolfID)
	if !r.s.threat {
		t.Error("a monster walking up to a store the server shows is no threat")
	}
}

// TestDeadline draws the deadline of a session at its opening: at it the store reprices its unsold rows, quits and
// stands the bot up, and the next opening waits for the town visit.
func TestDeadline(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.cfg.Persona.Store.SessionMin, r.cfg.Persona.Store.SessionMax = 15*time.Minute, 15*time.Minute
	r.opened(at(time.Second), skinCand)
	if want := at(time.Second + 15*time.Minute); !r.s.deadline.Equal(want) {
		t.Fatalf("deadline %v, want %v", r.s.deadline, want)
	}
	r.w.Self.Sitting = true
	if a, ok := r.decide(at(time.Second + 15*time.Minute - time.Second)); !ok || a.Kind() != 0 {
		t.Fatalf("before the deadline: %v %v, want the store held", a.Kind(), ok)
	}
	if a, ok := r.decide(at(time.Second + 15*time.Minute)); !ok || a.Kind() != botclient.ActStoreQuit {
		t.Fatalf("at the deadline: %v %v, want the quit", a.Kind(), ok)
	}
	if !r.s.awayFromTown || r.s.unsold[skinID].markup != 126 {
		t.Errorf("awayFromTown %v unsold %v, want the town visit awaited and the skin lowered to 126", r.s.awayFromTown, r.s.unsold)
	}
	// No other store before the bot left town and came back.
	r.w.Self.StoreType = 0
	r.decide(at(16 * time.Minute))
	r.w.Self.Sitting = false
	r.decide(at(17 * time.Minute))
	if a, ok := r.decide(at(2 * time.Hour)); ok || a.Kind() != 0 {
		t.Fatalf("in town: %v %v, want no opening", a.Kind(), ok)
	}
}

// TestNoDeadlineWithoutSessionMax sets none.
func TestNoDeadlineWithoutSessionMax(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.opened(at(time.Second), skinCand)
	if !r.s.deadline.IsZero() {
		t.Errorf("deadline %v, want none", r.s.deadline)
	}
	r.cfg.Persona.Store.SessionMin, r.cfg.Persona.Store.SessionMax = time.Minute, 5*time.Minute
	if d := r.s.deadlineFrom(t0); d.Before(at(time.Minute)) || d.After(at(5*time.Minute)) {
		t.Errorf("deadline %v, want within one to five minutes", d)
	}
}

// TestStartGates holds an opening to the state checks.
func TestStartGates(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
	}{
		{"dead", func(r *rig) { r.w.Self.Dead = true }},
		{"in combat", func(r *rig) { r.w.Self.InCombat = true }},
		{"a PvP flag", func(r *rig) { r.w.Self.PvPFlag = 1 }},
		{"a cast asked for", func(r *rig) { r.cast = true }},
		{"an errand under way", func(r *rig) { r.errand = true }},
		{"a trade request pending", func(r *rig) { r.w.Apply(botclient.SendTradeRequest{SenderID: leaderID}, t0) }},
		{"called by the party leader", func(r *rig) { r.w.Party.LeaderID = leaderID }},
		{"no registry", func(r *rig) { r.cfg.Stores = nil }},
		{"no travel map", func(r *rig) { r.cfg.Travel = nil }},
		{"the reopen wait", func(r *rig) { r.s.nextAt = at(time.Hour) }},
		{"a hold of the valuables", func(r *rig) { r.held = true }},
		{"no budget", func(r *rig) { r.cfg.Persona.Store.Budget = 0 }},
		{"the store off in the persona", func(r *rig) { r.cfg.Persona.Features = 1 << botclient.FeatureCombat }},
		{"standing up", func(r *rig) { r.stoodAt = t0 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 1000, adena(1000), skinLoot)
			r.stoodAt = at(-time.Hour)
			tt.setup(r)
			a, ok := r.decide(at(time.Second))
			// Standing up waits with the turn held; every other gate hands the turn on.
			if a.Kind() != 0 || r.s.Active() || ok != (tt.name == "standing up") {
				t.Errorf("wrote %v %v active %v, want no opening", a.Kind(), ok, r.s.Active())
			}
		})
	}
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.stoodAt = at(-time.Hour)
	if a, ok := r.decide(at(time.Second)); !ok || a.Kind() != botclient.ActStoreManage {
		t.Fatalf("the ungated start wrote %v %v, want the opening", a.Kind(), ok)
	}
}

// TestOpensOnlyWithRoom holds the registry's room: a full town opens no store, a claim is taken once.
func TestOpensOnlyWithRoom(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.stoodAt = at(-time.Hour)
	r.cfg.Stores = botclient.NewStoreRegistry([]Point{{}}, nil, 0, 150)
	if a, ok := r.decide(at(time.Second)); ok || a.Kind() != 0 {
		t.Fatalf("a town with no room: %v %v, want no opening", a.Kind(), ok)
	}
	// A seated bot in a town with no room stays seated: it does not stand up for a store it cannot open.
	r.w.Self.Sitting = true
	if a, ok := r.decide(at(time.Second)); ok || a.Kind() != 0 {
		t.Fatalf("seated in a town with no room: %v %v, want no decision", a.Kind(), ok)
	}
	r = newRig(t, 1000, adena(1000), skinLoot)
	r.w.Self.Sitting = true
	r.stoodAt = at(-time.Hour)
	if a, ok := r.decide(at(time.Second)); !ok || a.Kind() != botclient.ActSitStand {
		t.Fatalf("seated: %v %v, want the stand-up first", a.Kind(), ok)
	}
	if r.cfg.Stores.Open() != 0 {
		t.Error("a place claimed before the stand-up")
	}
}

// TestDiedClosesTheStore closes the store of the bot that died, counting its sales, and no other's.
func TestDiedClosesTheStore(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.opened(at(time.Second), skinCand)
	r.s.Died(botclient.Die{ObjectID: leaderID}, at(time.Minute))
	if !r.s.Active() {
		t.Fatal("another's death closed the store")
	}
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: adena(1070)}}}, at(time.Minute))
	r.s.Died(botclient.Die{ObjectID: selfID}, at(time.Minute))
	if r.s.Active() || r.s.sold != 70 || r.cfg.Stores.Open() != 0 {
		t.Errorf("active %v sold %d open %d, want it closed with 70 sold", r.s.Active(), r.s.sold, r.cfg.Stores.Open())
	}
	r.s.Died(botclient.Die{ObjectID: selfID}, at(time.Hour))
}

// TestStop gives the claim back and tells the market what the store's stop holds.
func TestStop(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	left := 0
	r.s.Hooks().Leave = func() { left++ }
	r.cfg.Market = botclient.NewStoreRegistry([]Point{{}}, nil, 5, 150)
	r.opened(at(time.Second), skinCand)
	if r.cfg.Stores.Open() != 1 {
		t.Fatalf("%d places open, want the store's", r.cfg.Stores.Open())
	}
	r.s.Stop()
	if r.s.claimed || r.cfg.Stores.Open() != 0 || left != 1 {
		t.Errorf("claimed %v open %d left %d, want the place back and the market told once", r.s.claimed, r.cfg.Stores.Open(), left)
	}
}

// TestErrand is the errand the kernel holds: "store", no town errand, under way while the store opens or is open and
// while the server shows one.
func TestErrand(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	e := r.s.Errand()
	if e.Name() != "store" || e.Town() || e.Visits() != nil || e.Active() {
		t.Fatalf("errand %q town %v visits %v active %v", e.Name(), e.Town(), e.Visits(), e.Active())
	}
	r.w.Self.StoreType = storeShown
	if !e.Active() {
		t.Error("a store the server shows is no errand under way")
	}
	r.w.Self.StoreType = 0
	r.s.setStep(askManage)
	if !e.Active() {
		t.Error("an opening is no errand under way")
	}
	e.Drop()
	if !e.Active() {
		t.Error("Drop ended the store")
	}
}

// TestAwayFromTownEnds holds the reopen wait after a deadline until the bot stood out of every store town, and no
// longer: out of town it clears, and the bot opens on its return.
func TestAwayFromTownEnds(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.stoodAt = at(-time.Hour)
	r.s.awayFromTown = true
	if a, ok := r.decide(at(time.Second)); ok || a.Kind() != 0 || !r.s.awayFromTown {
		t.Fatalf("in town: %v %v away %v, want the wait kept", a.Kind(), ok, r.s.awayFromTown)
	}
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Pos: Point{X: 5 * botclient.StoreTownRadius}, Fast: true}, at(2*time.Second))
	r.decide(at(2 * time.Second))
	if r.s.awayFromTown {
		t.Fatal("out of every store town the wait is kept")
	}
	r.w.Apply(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, at(3*time.Second))
	if a, ok := r.decide(at(3 * time.Second)); !ok || a.Kind() != botclient.ActStoreManage {
		t.Errorf("back in town: %v %v, want the opening", a.Kind(), ok)
	}
}

// TestPublishes sets the open store's rows on the market board with the units each has left, and the listing is
// dropped when the place goes back.
func TestPublishes(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	var listing *Listing
	r.s.Hooks().Publish = func(l *Listing) { listing = l }
	r.opened(at(time.Second), skinCand)
	r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemModified, Item: botclient.Item{ObjectID: skinObj, TemplateID: skinID, Count: 4, SubCategory: 5}},
	}}, at(time.Minute))
	r.decide(at(time.Minute))
	v, ok := r.cfg.Stores.Snapshot(0, at(time.Minute))
	if !ok || len(v.Listings()) != 1 {
		t.Fatalf("the board holds %d listings (%v), want the store's", len(v.Listings()), ok)
	}
	l := v.Listings()[0]
	sell := l.Sell()
	if l.Owner() != selfID || len(sell) != 1 || sell[0].Item() != skinID || sell[0].Count() != 4 || sell[0].Price() != 7 {
		t.Errorf("listing owner %d rows %+v, want the skins left: 4 at 7", l.Owner(), sell)
	}
	if listing == nil {
		t.Error("the hook's part of the listing was not asked for")
	}
	r.s.Stop()
	if v, _ := r.cfg.Stores.Snapshot(0, at(2*time.Minute)); len(v.Listings()) != 0 {
		t.Errorf("the board holds %d listings after the stop, want none", len(v.Listings()))
	}
}

// TestSales counts what the open store brought in: the gain while it is listed or open, the loot's sales and the
// products' apart, and a buy store's none.
func TestSales(t *testing.T) {
	for _, products := range []bool{false, true} {
		r := newRig(t, 1000, adena(1000), skinLoot)
		r.s.SetProducts(products)
		r.s.Hooks().Packets = func(k Kind, p bool) Packets {
			return Packets{Title: func() []byte { return botwire.EncodeSetPrivateStoreMsgSell("products") }, List: func() []byte { return botwire.EncodeSetPrivateStoreListSell(false, r.s.storeRows()) }}
		}
		r.s.Hooks().Start = func(now time.Time) (Action, bool) { return r.s.Open(now, Sell) }
		r.opened(at(time.Second), skinCand)
		if r.s.Gain() != 0 || !r.s.Counting() {
			t.Fatalf("products %v: gain %d counting %v at the start", products, r.s.Gain(), r.s.Counting())
		}
		r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: adena(1070)}}}, at(time.Minute))
		if r.s.Gain() != 70 {
			t.Errorf("products %v: gain %d, want 70", products, r.s.Gain())
		}
		r.s.CloseStore(at(time.Minute))
		sold, productsSold := r.s.Sold(), r.s.ProductsSold()
		if products && (sold != 0 || productsSold != 70) || !products && (sold != 70 || productsSold != 0) {
			t.Errorf("products %v: sold %d products sold %d, want 70 in the one budget", products, sold, productsSold)
		}
		r.s.kind = Buy
		if r.s.Gain() != 0 {
			t.Error("a buy store gained adena")
		}
	}
}

// TestDeadlineHookIsForTheOtherKinds leaves the loot store's deadline as the persona's policy draws it.
func TestDeadlineHookIsForTheOtherKinds(t *testing.T) {
	r := newRig(t, 1000, adena(1000), skinLoot)
	r.cfg.Persona.Store.SessionMin, r.cfg.Persona.Store.SessionMax = 15*time.Minute, 15*time.Minute
	r.s.Hooks().Deadline = func(time.Time) time.Time { return at(time.Hour) }
	r.opened(at(time.Second), skinCand)
	if want := at(time.Second + 15*time.Minute); !r.s.deadline.Equal(want) {
		t.Errorf("deadline %v, want the policy's %v", r.s.deadline, want)
	}
}

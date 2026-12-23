package botclient_test

// The half-speed stash's specs (docs/new-brain.md section 2, package warehouse;
// #1449 item 1): a farmer slowed by weight, whose supply trip ends in town, takes
// the kept items it does not use to its private warehouse. Its history is a
// supply trip's, which the warehouse's own specs (spec_warehouse_test.go) do not
// have: the bot reads its Scroll of Escape at the Turek spot, lands in Gludio
// with the keeper's spawn a short walk away, and the deposit goes out once the
// trip's arrival, the shop visit and the preparation gate are over.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

const (
	// stashLoad is a load in the half-speed band of the bot's 100000, and
	// stashUnder one under it.
	stashLoad  int32 = 67000
	stashUnder int32 = 60000
	// stashMaterialObj is the object of the kept stack of turekMaterial.
	stashMaterialObj int32 = 0x30000040
	// stashHold is how long a stash that moved nothing holds the next one off.
	stashHold = time.Hour
)

// stashClick fails the spec unless the next frame of the warehouse is a click
// on the keeper (the select, then the talk; the origin is where the bot stands).
func (s *spec) stashClick() {
	s.t.Helper()
	got, err := botwire.DecodeClientPacket(s.whFrame(time.Minute).Frame)
	if a, ok := got.(botwire.ClientAction); err != nil || !ok || a.ObjectID != whKeeper {
		s.t.Fatalf("next frame of the warehouse = %#v (%v), want a click on the keeper", got, err)
	}
}

// stashTrip enters cfg's bot at the Turek spot at load with the adena, a Scroll of
// Escape and more, plays its supply trip home and lands it in Gludio.
func stashTrip(t *testing.T, cfg botclient.BrainConfig, adena, load int32, more ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	self := me(0, 10, 0)
	self.Pos, self.Load, self.MaxLoad = turek, load, 100000
	s.enter(append([]botclient.Event{self, itemGained(0x30000002, 57, adena), supplyScroll()}, more...)...)
	s.untilRule(time.Minute, "supply")
	s.feed(recall, removed(itemGained(scrollEscapeObj, scrollEscape, 1)))
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: gludioSpawn})
	return s
}

// stashAtKeeper plays a stash on from the landing: the bot walks to the keeper's
// spawn, finds the keeper there, walks up to it, clicks and talks to it, and
// takes the private deposit link of its page.
func (s *spec) stashAtKeeper() {
	s.t.Helper()
	s.whFrame(time.Minute)
	s.feed(botclient.NPCInfo{ObjectID: whKeeper, NPCID: botclient.KeeperNPC, Pos: gludioGK})
	s.walksTo(botwire.ClientMoveBackwardToLocation{}, func(at botclient.Point) bool { return at.X > gludioGK.X-1000 })
	s.stashClick()
	s.feed(botclient.MyTargetSelected{ObjectID: whKeeper})
	s.stashClick()
	s.feed(botclient.KeeperPage(whKeeper))
	s.whWant(10*time.Second, whLink("DepositP"))
}

// stashMaterial is the kept stack of the history: a thousand of turekMaterial.
func stashMaterial() botclient.InventoryUpdate {
	return itemGained(stashMaterialObj, turekMaterial, 1000)
}

// depositList is the private deposit list of the carried stacks of items.
func depositList(items ...botclient.InventoryUpdate) botclient.WarehouseDepositList {
	l := botclient.WarehouseDepositList{Type: whPrivate}
	for _, u := range items {
		it := u.Changes[0].Item
		l.Items = append(l.Items, botclient.WarehouseItem{ObjectID: it.ObjectID, TemplateID: it.TemplateID, Count: it.Count})
	}
	return l
}

// removed is the InventoryUpdate that takes u's stack out of the bag.
func removed(u botclient.InventoryUpdate) botclient.InventoryUpdate {
	return botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemRemoved, Item: u.Changes[0].Item}}}
}

// Features: warehouse, supplytrip, shop, trip.
//
// TestSpecStashDeposit: a bot in the half-speed band under a kept stack that
// its supply trip lands in town with sends nothing to the warehouse on the way
// or at the landing, then walks to the keeper, deposits the stack in its private
// warehouse (the private link, the list of the private type, the one request)
// and Status.Stash shows the deposit done with its rows.
func TestSpecStashDeposit(t *testing.T) {
	kept := stashMaterial()
	s := stashTrip(t, keeping(t), 100000, stashLoad, kept)
	if st := s.d.Bot().Status().Stash; st.Outcome != botclient.WarehouseNone {
		t.Fatalf("Status.Stash before the stash = %+v, want none", st)
	}
	s.stashAtKeeper()
	// A clan list is not the private open's answer.
	s.feed(botclient.WarehouseDepositList{Type: botclient.ClanWarehouse, Items: depositList(kept).Items})
	if !s.whSilent(2 * time.Second) {
		t.Fatal("a request on a clan list answering a private open")
	}
	s.feed(depositList(kept))
	s.whWantRaw(10*time.Second, whDeposit(botwire.WarehouseRow{Object: stashMaterialObj, Item: turekMaterial, Count: 1000}))
	s.feed(removed(kept))
	s.framesFor(5 * time.Second)
	want := botclient.WarehouseRow{TemplateID: turekMaterial, Count: 1000, Object: stashMaterialObj}
	if st := s.d.Bot().Status().Stash; st.Outcome != botclient.WarehouseDone || len(st.Rows) != 1 || st.Rows[0] != want {
		t.Fatalf("Status.Stash = %+v, want done with %+v", st, want)
	}
	if !s.whSilent(10 * time.Minute) {
		t.Fatal("the warehouse went on after the stash")
	}
}

// Features: warehouse, supplytrip, shop, trip.
//
// TestSpecStashRows: what the stash deposits. The heaviest stack goes first,
// ties by object id; the rows are as many as the adena pays the fee of 30 a
// row for, and at most 80 (the most a request holds); a bot that cannot pay the
// fee of one row stashes nothing, and Status.Stash says it is short.
func TestSpecStashRows(t *testing.T) {
	const light, heavy, other int32 = 1865, 1866, 1867
	stack := func(obj, item int32) botclient.InventoryUpdate { return itemGained(obj, item, 100) }
	many := func(n int) (keep []int32, weights map[int32]int32, items []botclient.InventoryUpdate) {
		weights = make(map[int32]int32)
		for i := range n {
			item := 3000 + int32(i)
			keep, weights[item] = append(keep, item), 10
			items = append(items, stack(0x30000100+int32(i), item))
		}
		return keep, weights, items
	}
	manyKeep, manyWeights, manyItems := many(85)
	rowOf := func(u botclient.InventoryUpdate) botwire.WarehouseRow {
		it := u.Changes[0].Item
		return botwire.WarehouseRow{Object: it.ObjectID, Item: it.TemplateID, Count: it.Count}
	}
	ls, hv, ot := stack(0x30000050, light), stack(0x30000051, heavy), stack(0x30000052, other)
	tests := []struct {
		name    string
		keep    []int32
		weights map[int32]int32
		items   []botclient.InventoryUpdate
		adena   int32
		// want are the rows of the request, none for no stash; outcome the
		// Status.Stash it ends in when none.
		want    []botwire.WarehouseRow
		outcome botclient.WarehouseOutcome
	}{
		{
			name: "heaviest first, equal weights by object", keep: []int32{light, heavy, other},
			weights: map[int32]int32{light: 10, heavy: 30, other: 10},
			items:   []botclient.InventoryUpdate{ls, hv, ot}, adena: 100000,
			want: []botwire.WarehouseRow{rowOf(hv), rowOf(ls), rowOf(ot)},
		},
		{
			name: "as many rows as the fee is paid for", keep: []int32{light, heavy, other},
			weights: map[int32]int32{light: 10, heavy: 30, other: 10},
			items:   []botclient.InventoryUpdate{ls, hv, ot}, adena: 70,
			want: []botwire.WarehouseRow{rowOf(hv), rowOf(ls)},
		},
		{
			name: "at most the rows a request holds", keep: manyKeep, weights: manyWeights, items: manyItems, adena: 100000,
		},
		{
			name: "the fee of one row short", keep: []int32{light}, weights: map[int32]int32{light: 10},
			items: []botclient.InventoryUpdate{ls}, adena: 29, outcome: botclient.WarehouseShort,
		},
	}
	// The 85 stacks of the third row weigh the same: the first 80 by object.
	for _, u := range manyItems[:80] {
		tests[2].want = append(tests[2].want, rowOf(u))
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := keeping(t)
			cfg.Persona.Shop.Keep = tc.keep
			botclient.SetWeights(cfg.Travel, tc.weights)
			more := make([]botclient.Event, len(tc.items))
			for i, u := range tc.items {
				more[i] = u
			}
			s := stashTrip(t, cfg, tc.adena, stashLoad, more...)
			if tc.want == nil {
				if !s.whSilent(10 * time.Minute) {
					t.Fatal("a stash the fee is not paid for")
				}
				if st := s.d.Bot().Status().Stash; st.Outcome != tc.outcome {
					t.Fatalf("Status.Stash = %+v, want outcome %d", st, tc.outcome)
				}
				return
			}
			s.stashAtKeeper()
			s.feed(depositList(tc.items...))
			s.whWantRaw(10*time.Second, whDeposit(tc.want...))
		})
	}
}

// Features: warehouse, supplytrip, shop, trip.
//
// TestSpecStashArrival: any supply trip's arrival stashes while the bot is in
// the half-speed band, not under it, and only once the shop visit of the
// arrival is over: the trip here is a death penalty's, home for the Scroll:
// Recovery its town sells, and the bot walks to the merchant first. The
// merchant is gone from its spawn, which ends the visit.
func TestSpecStashArrival(t *testing.T) {
	tests := []struct {
		name    string
		load    int32
		stashes bool
	}{
		{name: "slowed", load: stashLoad, stashes: true},
		{name: "under the half-speed band", load: stashUnder},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := stashTrip(t, keeping(t), 100000, tc.load, stashMaterial(), botclient.EtcStatusUpdate{DeathPenalty: 1})
			frames := s.timed(26 * time.Second)
			walk := walks(byRule(frames, "shop"))
			if len(walk) == 0 || len(byRule(frames, "warehouse")) > 0 {
				t.Fatalf("frames while the shop visit walks: %v, want the shop's walk alone", frames)
			}
			to := walk[0].p.(botwire.ClientMoveBackwardToLocation)
			s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(to.Origin), Dest: botclient.Point(to.To)})
			// The keeper stands where the merchant should: in sight once the
			// bot is there, and not the shop's to talk to.
			s.feed(botclient.NPCInfo{ObjectID: whKeeper, NPCID: botclient.KeeperNPC, Pos: gludioGK})
			if !tc.stashes {
				if !s.whSilent(5 * time.Minute) {
					t.Fatal("a frame of the warehouse under the half-speed band")
				}
				return
			}
			s.stashClick()
		})
	}
}

// Features: warehouse, supplytrip, shop, trip.
//
// TestSpecStashHold: a stash that moved nothing (its request unanswered) holds
// the next one off for an hour: the bot back at its spot with the load that sent
// it, and a second Scroll, goes home for the stash again only once the hour is
// over, and Status.Stash shows the timeout until then.
func TestSpecStashHold(t *testing.T) {
	kept := stashMaterial()
	s := stashTrip(t, keeping(t), 100000, stashLoad, kept)
	s.stashAtKeeper()
	s.feed(depositList(kept))
	s.whWantRaw(10*time.Second, whDeposit(botwire.WarehouseRow{Object: stashMaterialObj, Item: turekMaterial, Count: 1000}))
	// No InventoryUpdate: the server refused in silence.
	s.framesFor(whReplyTimeout + time.Second)
	failed := s.now
	if st := s.d.Bot().Status().Stash; st.Outcome != botclient.WarehouseTimeout {
		t.Fatalf("Status.Stash = %+v, want the timeout", st)
	}
	// Back at the spot, with a second Scroll in the bag.
	s.feed(botclient.TeleportToLocation{ObjectID: selfID, Pos: turek}, itemGained(scrollEscapeObj+1, scrollEscape, 1))
	held := s.timed(failed.Add(stashHold - time.Minute).Sub(s.now))
	if len(reads(byRule(held, "supply"), scrollEscapeObj+1)) > 0 {
		t.Fatalf("a stash trip within the hour: %v", byRule(held, "supply"))
	}
	if st := s.d.Bot().Status().Stash; st.Outcome != botclient.WarehouseTimeout {
		t.Fatalf("Status.Stash within the hour = %+v, want the timeout", st)
	}
	after := s.timed(10 * time.Minute)
	if len(reads(byRule(after, "supply"), scrollEscapeObj+1)) == 0 {
		t.Fatalf("no stash trip after the hour: %v", after)
	}
}

package loot

import (
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestClaimsPassOverAndTakeBack holds the claims the bots of a process share:
// an item another bot claims is passed over for the next, and taken back once
// that claim lapses.
func TestClaimsPassOverAndTakeBack(t *testing.T) {
	r := newRig(t, nil)
	if !r.cfg.Ground.Claim(itemA, otherID, at(5*time.Second)) {
		t.Fatal("claim refused")
	}
	r.see(lies(itemA, adena, 20), at(0))
	r.see(lies(itemB, adena, 25), at(0))
	if got := r.pick(at(lootGrace)); got != itemB {
		t.Fatalf("clicked %d, want %d while %d is claimed", got, itemB, itemA)
	}
	r.feed(botclient.GetItem{PickerID: selfID, ObjectID: itemB}, at(lootGrace+time.Second))
	if got := r.pick(at(lootGrace + 2*time.Second)); got != 0 {
		t.Fatalf("clicked %d while the other bot's claim still runs", got)
	}
	if got := r.pick(at(20 * time.Second)); got != itemA {
		t.Fatalf("clicked %d once the claim lapsed, want %d taken back", got, itemA)
	}
	if r.cfg.Ground.Claim(itemA, otherID, at(21*time.Second)) {
		t.Error("the bot holds no claim on the item it clicks")
	}
}

// TestKeeperHooks holds the party's keeper: an item left for the keeper is
// taken out of the queue and put back by Requeue, one the keeper does not fit
// is given up, and with no hook nothing is set aside.
func TestKeeperHooks(t *testing.T) {
	var aside map[int32]bool
	fits := map[int32]bool{itemA: true, itemB: true}
	r := newRig(t, nil)
	left := map[int32]bool{itemA: true}
	r.hooks = Hooks{
		KeptForKeeper: func(id int32, _ time.Time) bool { return left[id] },
		KeepForKeeper: func(id int32, own bool) {
			if aside == nil {
				aside = map[int32]bool{}
			}
			aside[id] = own
		},
		KeeperFits: func(id int32, _ time.Time) bool { return fits[id] },
		RequeueKept: func(time.Time) {
			for id, own := range aside {
				if !left[id] {
					r.loot().Requeue(id, own)
					delete(aside, id)
				}
			}
		},
	}
	r.fight(mobID, at(0))
	r.kill(mobID, lies(itemA, adena, 20), at(0))
	r.kill(mobID, lies(itemB, adena, 25), at(0))
	if got := r.pick(at(time.Second)); got != itemB {
		t.Fatalf("clicked %d, want %d with %d left for the keeper", got, itemB, itemA)
	}
	if own, ok := aside[itemA]; !ok || !own {
		t.Fatalf("aside = %v, want the kill's drop %d recorded as the bot's own", aside, itemA)
	}
	r.feed(botclient.GetItem{PickerID: selfID, ObjectID: itemB}, at(2*time.Second))
	left[itemA] = false
	if got := r.pick(at(3 * time.Second)); got != itemA || !r.loot().Own(itemA) {
		t.Fatalf("clicked %d (own %v), want %d back in the queue as an own drop", got, r.loot().Own(itemA), itemA)
	}
	fits[itemA] = false
	r.loot().Sent(botclient.Action{}, at(4*time.Second))
	r.feed(botclient.GetItem{PickerID: selfID, ObjectID: itemA}, at(4*time.Second))
	r.kill(mobID, lies(itemC, adena, 30), at(5*time.Second))
	if got := r.pick(at(6 * time.Second)); got != 0 {
		t.Errorf("clicked %d, an item the keeper's fit refuses", got)
	}
}

// TestMateDrops holds the drop of a party mate: taken whatever the policy,
// left with a line in the log, once per reason, when it does not fit, and
// logged by an order to stay, which queues nothing.
func TestMateDrops(t *testing.T) {
	r := newRig(t, func(p *botclient.Persona) { p.Loot.Ground = botclient.GroundNone })
	r.w.Party = botclient.Party{LeaderID: selfID, Members: map[int32]*botclient.PartyMate{mateID: {}}}
	r.w.Self.Load, r.w.Self.MaxLoad = 640, 1000
	r.kill(mateID, botclient.GroundItem{ObjectID: itemA, TemplateID: heavyTpl, Pos: botclient.Point{X: 20}, Stackable: true, Count: 1}, at(0))
	if got := r.pick(at(lootGrace)); got != 0 {
		t.Fatalf("clicked %d, an item over the load cap", got)
	}
	r.pick(at(lootGrace + time.Second))
	if n := strings.Count(r.log.String(), "its weight would take the load past the cap"); n != 1 {
		t.Errorf("the refusal was logged %d times, want once: %s", n, r.log.String())
	}

	r = newRig(t, func(p *botclient.Persona) { p.Loot.Ground = botclient.GroundNone })
	r.w.Party = botclient.Party{LeaderID: selfID, Members: map[int32]*botclient.PartyMate{mateID: {}}}
	r.kill(mateID, lies(itemA, adena, 20), at(0))
	r.loot().StayLeavesMateDrops(at(lootGrace - time.Second))
	if r.log.Len() != 0 {
		t.Errorf("logged inside the grace: %s", r.log.String())
	}
	r.loot().StayLeavesMateDrops(at(lootGrace))
	r.loot().StayLeavesMateDrops(at(lootGrace + time.Second))
	if n := strings.Count(r.log.String(), "the bot is ordered to stay"); n != 1 {
		t.Errorf("the stay was logged %d times, want once: %s", n, r.log.String())
	}
	if got := r.pick(at(lootGrace + 2*time.Second)); got != itemA {
		t.Errorf("the mate's drop is queued by the log: clicked %d, want %d taken once the bot may move", got, itemA)
	}
}

// TestForgetsWhatLeavesSight holds the bound of the records: an item that
// leaves the ground, picked up or deleted, leaves the ground record, and a
// warp behind a loading screen clears them.
func TestForgetsWhatLeavesSight(t *testing.T) {
	r := newRig(t, nil)
	r.see(lies(itemA, adena, 20), at(0))
	r.see(lies(itemB, adena, 20), at(0))
	r.see(lies(itemC, adena, 20), at(0))
	r.feed(botclient.GetItem{PickerID: otherID, ObjectID: itemA}, at(time.Second))
	r.feed(botclient.DeleteObject{ObjectID: itemB}, at(time.Second))
	if got := len(r.loot().q.ground); got != 1 {
		t.Fatalf("%d items recorded, want only %d", got, itemC)
	}
	r.feed(botclient.TeleportToLocation{ObjectID: selfID, Fast: true}, at(2*time.Second))
	if len(r.loot().q.ground) != 1 {
		t.Error("a fast teleport cleared the record")
	}
	r.feed(botclient.TeleportToLocation{ObjectID: selfID}, at(3*time.Second))
	if len(r.loot().q.ground) != 0 {
		t.Error("a warp left the record")
	}
}

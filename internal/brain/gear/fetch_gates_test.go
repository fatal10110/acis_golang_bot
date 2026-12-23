package gear

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/brain/warehouse"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// scrollOfEscape is the Scroll of Escape, which the fetch rig's merchant sells.
const scrollOfEscape = int32(736)

// fakeClock is a botclient.Clock that never fires: a visit sets no timer.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) NewTimer(time.Duration) botclient.Timer {
	panic("gear: a visit sets no timer")
}

// visitor is the approach of a visit on the rig's world, with no navigation.
func (r *rig) visitor() *errand.Visitor {
	wk := walk.New(r.w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nil, walk.Hooks{})
	return errand.NewVisitor(errand.Config{World: r.w, Walker: wk, Cfg: r.cfg, AppearedAt: func() time.Time { return t0 }})
}

// warehouseWalking gives the rig a warehouse that walks to its keeper and talks to it.
func (r *rig) warehouseWalking() {
	r.wh = warehouse.New(warehouse.Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg, Visitor: r.visitor(), Recorder: errand.NewRecorder(r.w, nil, nil),
	})
	r.rebuild()
}

// opened drives a look of the warehouse to the open link it sends at the keeper, then
// cancels it before its request: the warehouse is left with no request running and its
// last open at the returned time, a minute from due again.
func (r *rig) opened(now time.Time) time.Time {
	r.t.Helper()
	req := warehouse.Request{Look: true, Anchor: r.w.Self.Position(now), Reach: r.p.Warehouse.Reach}
	if !r.wh.StartPrivate(warehouse.SourceLook, req, now) {
		r.t.Fatal("the look did not start")
	}
	for range 30 {
		now = now.Add(2 * time.Second)
		a, ok := r.wh.Step(now)
		if !ok {
			continue
		}
		r.wh.Sent(a, now)
		switch a.Kind() {
		case botclient.ActSelect:
			r.told(botclient.MyTargetSelected{ObjectID: keeperObj}, now)
		case botclient.ActTalk:
			r.told(botclient.NpcHtmlMessage{
				ObjectID: keeperObj,
				HTML:     `<html><body><a action="bypass -h npc_` + itoa(keeperObj) + `_WithdrawP">w</a></body></html>`,
			}, now)
		}
		if !r.wh.OpenDue(now) {
			if !r.wh.CancelPrivate() {
				r.t.Fatal("the look could not be cancelled")
			}
			return now
		}
	}
	r.t.Fatal("the look never sent its open")
	return now
}

// told applies the server's packet ev to the world and tells the warehouse.
func (r *rig) told(ev botclient.Event, now time.Time) {
	r.w.Apply(ev, now)
	r.wh.Event(ev, now)
}

func itoa(n int32) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// withShop gives the rig a shop that walks to merchants, wanting piece id of the gear tier.
func (r *rig) withShop(id int32) *needs.List {
	a := r.w.Inventory.Items[0x10000900]
	a.Count = 500000
	r.w.Inventory.Items[0x10000900] = a
	r.w.Apply(botclient.NPCInfo{ObjectID: 0x20000050, NPCID: merchant, Pos: Point{X: 1000}}, t0)
	list := &needs.List{}
	list.Add(needs.Provider{Feature: "gear", Wants: func() []needs.Want {
		return []needs.Want{{Row: needs.Row{Item: id, Count: 1}, Tier: needs.TierGear}}
	}})
	r.shop = shop.New(shop.Deps{
		World: r.w, Persona: r.p, Travel: r.cfg.Travel, Needs: list,
		Visitor: r.visitor(), Recorder: errand.NewRecorder(r.w, nil, nil),
	})
	r.rebuild()
	return list
}

// TestQueueSetFetchGates holds what keeps the second set's withdrawal from starting at an
// arrival, each with the due flag left set so the queue tries again: a shop visit under
// way, the town preparation, a request queued ahead, an open not due, the retry time of a
// failed request not reached.
func TestQueueSetFetchGates(t *testing.T) {
	now := t0.Add(time.Hour)
	tests := []struct {
		name string
		hold func(r *rig) time.Time
	}{
		{name: "a request ahead", hold: func(r *rig) time.Time {
			r.wh.Put(warehouse.SourceStash, warehouse.Request{Look: true})
			return now
		}},
		{name: "the retry time of a failed request", hold: func(r *rig) time.Time {
			far := warehouse.Request{Look: true, Anchor: Point{X: 900000}, Reach: 10}
			if r.wh.StartPrivate(warehouse.SourceLook, far, now) || r.wh.Running() || !now.Before(r.wh.RetryAt()) {
				r.t.Fatalf("the look at no keeper: running %v retry at %v", r.wh.Running(), r.wh.RetryAt())
			}
			return now
		}},
		{name: "an open not due", hold: func(r *rig) time.Time {
			r.warehouseWalking()
			at := r.opened(now)
			if r.wh.OpenDue(at) || r.wh.Running() || !at.After(r.wh.RetryAt()) {
				t.Fatalf("after the open: due %v running %v retry at %v", r.wh.OpenDue(at), r.wh.Running(), r.wh.RetryAt())
			}
			return at
		}},
		{name: "a shop visit under way", hold: func(r *rig) time.Time {
			r.withShop(strChest)
			if _, ok := r.shop.Rule(now); !ok || !r.shop.Active() {
				r.t.Fatalf("the shop started no visit: due %v floor %d", r.shop.DueWants(false), r.shop.Floor(needs.TierGear))
			}
			return now
		}},
		{name: "the town preparation", hold: func(r *rig) time.Time {
			r.withShop(strChest)
			m := usemeter.New(usemeter.Deps{World: r.w, Persona: r.p, Travel: r.cfg.Travel})
			r.supply = supplytrip.New(supplytrip.Deps{World: r.w, Persona: r.p, Cfg: r.cfg, Shop: r.shop, Meter: m})
			r.p.Supply.Escapes, r.p.Supply.Refill = 2, 25
			r.supply.Arm(now)
			r.rebuild()
			if !r.supply.Preparing() {
				r.t.Fatal("the preparation gate is not held")
			}
			return now
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := fetchRig(t, true)
			r.g.spot = spotHarmless + 1
			at := tt.hold(r)
			r.g.Arrival()
			r.g.QueueSetFetch(at)
			if r.wh.Running() || !r.g.run.fetchDue {
				t.Errorf("running %v from %v, due %v: want nothing started and the arrival still due", r.wh.Running(), r.wh.From(), r.g.run.fetchDue)
			}
		})
	}
}

// farms gives the rig real spots over the split ground of the gate trip's fixture, a spot of
// the bot's level in walking reach of it (its monsters the harmless spot's, so the set the
// held spot values is the STR set), and plays them until the bot holds a spot: it
// stands at it when arrive is set, else it is still on its way.
func (r *rig) farms(now time.Time, arrive bool) {
	r.t.Helper()
	nav := splitNav(r.t)
	r.w.SetGround(nav.Engine)
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: Point{X: 1000, Y: 2000}}, t0)
	r.cfg.Spots = botclient.NewSpotRegistry(append(slices.Clone(r.cfg.Spots.Spots()),
		datapack.Spot{
			Maker: "near", Center: datapack.Point{X: 2500, Y: 2000}, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3,
			Monsters: []datapack.Mob{spotMob(90001, 0, 6)},
		}), 1)
	wk := walk.New(r.w, &fakeClock{now: t0}, nil, botmetrics.NewRegistry().NewBot(), nav, walk.Hooks{})
	r.spots = spots.New(spots.Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg, Walker: wk, Clock: &fakeClock{now: t0},
		Build: func() facts.Build { return facts.Build{Build: botclient.Build{Kit: r.kit, Role: r.p.Role}} },
	})
	r.rebuild()
	for range 8 {
		now = now.Add(time.Second)
		r.spots.Rule(now)
		f := r.spots.Farm()
		if !f.Held && !f.Beside {
			continue
		}
		if !arrive {
			return
		}
		if f.Arrived {
			return
		}
		r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: f.At}, now)
	}
	r.t.Fatalf("the bot holds no spot (arrived %v): %+v", arrive, r.spots.Farm())
}

// TestQueueSetFetchSpot holds the spot gate: a bot back at the spot it farms (held, and
// reached) starts no warehouse visit and spends the arrival's due flag, one that claimed its
// spot and is still on its way has the withdrawal queued.
func TestQueueSetFetchSpot(t *testing.T) {
	now := t0.Add(time.Hour)
	for _, arrived := range []bool{false, true} {
		r := fetchRig(t, true)
		r.farms(now, arrived)
		if f := r.spots.Farm(); !f.Held || f.Arrived != arrived {
			t.Fatalf("the bot farms %+v, want a spot held, reached %v", f, arrived)
		}
		r.g.Arrival()
		r.g.QueueSetFetch(now)
		if running := r.wh.Running() && r.wh.From() == warehouse.SourceSet; running == arrived || r.g.run.fetchDue {
			t.Errorf("arrived %v: withdrawal running %v, due %v; want it queued only on its way, the flag spent", arrived, running, r.g.run.fetchDue)
		}
	}
}

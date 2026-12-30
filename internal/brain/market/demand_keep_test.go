package market

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// ledgerOnce builds reg's ledger once, as RunLedger's first tick does, and ends the goroutine.
func ledgerOnce(reg *botclient.StoreRegistry) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		reg.RunLedger(ctx, idleClock{})
	}()
	for reg.Ledger() == nil {
		runtime.Gosched()
	}
	cancel()
	<-done
}

// idleClock is a clock at t0 whose timers never fire.
type idleClock struct{}

func (idleClock) Now() time.Time                         { return t0 }
func (idleClock) NewTimer(time.Duration) botclient.Timer { return idleTimer{} }

type idleTimer struct{}

func (idleTimer) C() <-chan time.Time { return nil }
func (idleTimer) Stop()               {}
func (idleTimer) Reset(time.Duration) {}

// TestDemandKeepPrice holds what the customer sale's keep reads (buyerPrice, #1657): an item a
// buyer on the board posts more for than a merchant pays is kept, whether or not the ledger
// names it, by the finder too, and so is one only the ledger names; one with no sale or no buyer
// over the merchant is not. The load and DemandSettings.Keep bound it.
func TestDemandKeepPrice(t *testing.T) {
	const buyer = int32(0x10000e21)
	wants := func(reg *botclient.StoreRegistry, item int32, price int64) {
		var w botclient.WantPiece
		w.SetItem(item)
		w.SetUnits(1)
		w.SetPrice(price)
		reg.SetWants(buyer, []botclient.WantPiece{w})
	}
	piece := func(item int32, pays int64) []botclient.DemandPiece {
		var p botclient.DemandPiece
		p.SetItem(item)
		p.SetMost(9000)
		p.SetPays(pays)
		p.SetUnits(1)
		return []botclient.DemandPiece{p}
	}
	tick := func(r *rig, d time.Duration) {
		r.m.d.Now = func() time.Time { return at(d) }
		r.m.DemandTick(at(d))
	}
	tests := []struct {
		name string
		item int32 // skinTpl for none; a merchant pays 5 for it
		run  func(r *rig, reg *botclient.StoreRegistry)
		want bool
	}{
		{name: "a want only", want: true, run: func(r *rig, reg *botclient.StoreRegistry) {
			wants(reg, skinTpl, 6)
			tick(r, time.Second)
			if got := reg.Ledger().HuntWorth(skinTpl); got != 0 {
				t.Fatalf("the ledger names the item at %d, want the wants alone", got)
			}
		}},
		{name: "a customer's pays only", want: true, run: func(r *rig, reg *botclient.StoreRegistry) {
			reg.SetDemand(buyer, piece(skinTpl, 6))
			tick(r, time.Second)
		}},
		{name: "the ledger only", want: true, run: func(r *rig, reg *botclient.StoreRegistry) {
			wants(reg, skinTpl, 6)
			ledgerOnce(reg)
			reg.SetWants(buyer, nil)
			if got := reg.Ledger().HuntWorth(skinTpl); got <= 5 {
				t.Fatalf("the ledger's hunt worth %d, want over the merchant's 5", got)
			}
			tick(r, time.Second)
		}},
		{name: "the finder's own find", want: true, run: func(r *rig, reg *botclient.StoreRegistry) {
			wants(reg, skinTpl, 6)
			r.w.Apply(botclient.ItemList{Items: []botclient.Item{adena(5000)}}, t0)
			tick(r, time.Second)
			r.w.Apply(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 301, TemplateID: skinTpl, Count: 1}}}}, at(2*time.Second))
			tick(r, 10*time.Second)
			if c := r.m.hunt.claims[skinTpl]; !c.found {
				t.Fatalf("claims %v, want the find's", r.m.hunt.claims)
			}
			tick(r, 20*time.Second)
		}},
		{name: "a want at the merchant's price", run: func(r *rig, reg *botclient.StoreRegistry) {
			wants(reg, skinTpl, 5)
			tick(r, time.Second)
		}},
		{name: "the bot's own demand", run: func(r *rig, reg *botclient.StoreRegistry) {
			r.m.pub.sent = piece(skinTpl, 6)
			reg.SetDemand(selfID, r.m.pub.sent)
			tick(r, time.Second)
		}},
		{name: "a scroll with no sale route", item: scrollTop, run: func(r *rig, reg *botclient.StoreRegistry) {
			r.p.Project.SellScrolls = false
			wants(reg, scrollTop, 1500)
			tick(r, time.Second)
		}},
		{name: "the want withdrawn", run: func(r *rig, reg *botclient.StoreRegistry) {
			wants(reg, skinTpl, 6)
			tick(r, time.Second)
			reg.SetWants(buyer, nil)
			tick(r, 10*time.Second)
		}},
		{name: "half speed", run: func(r *rig, reg *botclient.StoreRegistry) {
			wants(reg, skinTpl, 6)
			tick(r, time.Second)
			r.w.Self.Load, r.w.Self.MaxLoad = 900, 1000
		}},
		{name: "past the keep", run: func(r *rig, reg *botclient.StoreRegistry) {
			wants(reg, skinTpl, 6)
			tick(r, time.Second)
			r.m.d.Now = func() time.Time { return at(time.Second + r.m.demandSettings().Keep) }
		}},
		// Shop.Keep stands for an open project's keep (#1596): the clock starts when it lets go.
		{name: "held for its own use past the keep, then let go", want: true, run: func(r *rig, reg *botclient.StoreRegistry) {
			wants(reg, skinTpl, 6)
			keep := r.m.demandSettings().Keep
			r.p.Shop.Keep = []int32{skinTpl}
			tick(r, time.Second)
			tick(r, keep+time.Minute)
			r.p.Shop.Keep = nil
			r.m.d.Now = func() time.Time { return at(keep + 2*time.Minute) }
		}},
		{name: "past the keep since the own use let go", run: func(r *rig, reg *botclient.StoreRegistry) {
			wants(reg, skinTpl, 6)
			keep := r.m.demandSettings().Keep
			r.p.Shop.Keep = []int32{skinTpl}
			tick(r, time.Second)
			tick(r, keep+time.Minute)
			r.p.Shop.Keep = nil
			tick(r, keep+2*time.Minute)
			tick(r, keep+30*time.Minute)
			r.m.d.Now = func() time.Time { return at(2*keep + 5*time.Minute) }
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := skinTpl
			if tt.item != 0 {
				item = tt.item
			}
			r, reg := scrollRig(t, adena(5000), botclient.Item{ObjectID: 301, TemplateID: item, Count: 1})
			tt.run(r, reg)
			if got := r.m.Keeps(item); got != tt.want {
				t.Fatalf("Keeps = %v, want %v (kept %v)", got, tt.want, r.m.hunt.kept)
			}
		})
	}
}

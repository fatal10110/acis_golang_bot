package shots

import (
	"cmp"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// packed is a persona that keeps n soulshots within 45 % of its weight limit.
func packed(n int32) func(*botclient.Persona) {
	return func(p *botclient.Persona) {
		p.Shop.Soulshots = botclient.ShotStock{Max: n}
		p.Supply.BuyLoad = 45
	}
}

// packing wields the D sword with 1000 of its shots at load of 10000.
func packing(r *rig, load int32) {
	r.bag(wielding(swordD), carrying(soulshotD, 1000))
	r.w.Self.Load, r.w.Self.MaxLoad = load, 10000
}

// TestStock: the shots the bot keeps for its next hunt are a trip's worth of
// the weapons it keeps them for, the wielded one's as the meter saw them fired
// where that is more.
func TestStock(t *testing.T) {
	// fought is d of fighting in which the carried shots of template id fall
	// from 1000 to left.
	fought := func(r *rig, id, left int32, d time.Duration) {
		r.w.Self.InCombat = true
		r.m.Accrue(t0)
		r.m.Fight()
		it := carrying(id, left)
		r.m.Spent(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: it}}})
		r.m.Accrue(at(d))
	}
	first := func(r *rig) int32 {
		return view.TripCount(r.p, r.m.FirstShotRate(r.s.meterWeapon(r.s.WeaponOf(swordD), 0)))
	}
	measured := func(r *rig) int32 { return r.s.meter.ShotNeed(r.s.meterWeapon(r.s.WeaponOf(swordD), 0)) }
	fallback := func(r *rig) { r.s.Hooks().FallsBack = func(it botclient.Item) bool { return it.TemplateID == swordD } }
	for _, tt := range []struct {
		name  string
		mod   func(*botclient.Persona)
		setup func(*rig)
		want  func(*rig) int32
	}{
		{name: "the wielded weapon's, before any fight", setup: func(r *rig) { r.bag(wielding(swordD)) }, want: first},
		{name: "the wielded weapon's, fired faster than its first estimate", setup: func(r *rig) {
			r.bag(wielding(swordD), carrying(soulshotD, 1000))
			fought(r, soulshotD, 10, time.Minute)
		}, want: measured},
		{name: "the wielded weapon's, fired slower than its first estimate", setup: func(r *rig) {
			r.bag(wielding(swordD), carrying(soulshotD, 1000))
			fought(r, soulshotD, 900, 10*time.Minute)
		}, want: first},
		{name: "a weapon wielded after fighting with another", setup: func(r *rig) {
			r.bag(wielding(sword), carrying(soulshot, 1000))
			fought(r, soulshot, 100, 3*time.Hour)
			r.bag(wielding(swordD), carrying(soulshotD, 1000))
		}, want: first},
		{name: "a weapon kept to fall back to, never fired", setup: func(r *rig) {
			r.bag(wielding(sword), carrying(swordD, 1), carrying(soulshot, 1000))
			fallback(r)
			fought(r, soulshot, 900, 10*time.Minute)
		}, want: first},
		{name: "the weapon worn next", setup: func(r *rig) {
			r.bag(wielding(sword), carrying(soulshot, 1000))
			r.s.Hooks().NextWeapon = func() botclient.Item { return carrying(swordD, 1) }
			fought(r, soulshot, 900, 10*time.Minute)
		}, want: first},
		{
			name: "a ShotStock", mod: func(p *botclient.Persona) { p.Shop.Soulshots = botclient.ShotStock{Max: 500} },
			setup: func(r *rig) { r.bag(wielding(swordD)) }, want: func(*rig) int32 { return 500 },
		},
		{name: "a Restock row", mod: func(p *botclient.Persona) {
			p.Shop.Soulshots = botclient.ShotStock{Max: 500}
			p.Shop.Restock = []botclient.Restock{{Item: soulshotD, Max: 700}}
		}, setup: func(r *rig) { r.bag(wielding(swordD)) }, want: func(*rig) int32 { return 700 }},
		// A stack of 1000 of 2 weight each, the rest of the load beside it,
		// under a BuyLoad of 45 % of 10000.
		{name: "room for a trip's worth", mod: packed(1000), setup: func(r *rig) { packing(r, 4000) }, want: func(*rig) int32 { return 1000 }},
		{name: "what the weight leaves room for", mod: packed(1000), setup: func(r *rig) { packing(r, 5000) }, want: func(*rig) int32 { return 750 }},
		{name: "never below what it restocks at", mod: packed(1000), setup: func(r *rig) { packing(r, 9000) }, want: func(*rig) int32 { return 250 }},
		{name: "no weapon charges it", setup: func(r *rig) { r.bag(wielding(sword), carrying(swordD, 1)) }},
		{name: "no meter", setup: func(r *rig) { r.bag(wielding(swordD)); r.s.meter = nil }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighterClass, tt.mod)
			tt.setup(r)
			var want int32
			if tt.want != nil {
				want = tt.want(r)
			}
			n, ok := r.s.Stock(soulshotD)
			if n != want || ok != (tt.want != nil) {
				t.Errorf("Stock = %d %v, want %d %v", n, ok, want, tt.want != nil)
			}
		})
	}
	// The measured trip is on the side of the first estimate each case above
	// says, so the case tells which of the two was read.
	for _, tt := range []struct {
		left int32
		d    time.Duration
		side int
	}{{10, time.Minute, 1}, {900, 10 * time.Minute, -1}} {
		r := newRig(t, fighterClass, nil)
		r.bag(wielding(swordD), carrying(soulshotD, 1000))
		fought(r, soulshotD, tt.left, tt.d)
		if got := cmp.Compare(measured(r), first(r)); got != tt.side {
			t.Fatalf("fixture: %d left after %v measures %d beside the first estimate %d", tt.left, tt.d, measured(r), first(r))
		}
	}
}

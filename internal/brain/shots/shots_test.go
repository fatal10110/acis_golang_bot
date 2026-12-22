package shots

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// toggle is what Rule asked for: the template and whether on, none for no match.
func toggle(a Action, ok bool) (int32, bool, bool) {
	if !ok {
		return 0, false, false
	}
	return a.Item(), a.Kind() == botclient.ActAutoShot, true
}

// TestRule holds the rule to the specs' lines at the unit: on for the shot the
// wielded weapon charges, once, off for any other the server has on, again only
// for a template the bot itself turned off.
func TestRule(t *testing.T) {
	tests := []struct {
		name   string
		mod    func(*botclient.Persona)
		bag    []botclient.Item
		server map[int32]bool
		item   int32
		on     bool
		match  bool
	}{
		{name: "armed", bag: []botclient.Item{wielding(sword), carrying(soulshot, 500)}, item: soulshot, on: true, match: true},
		{name: "beginner's shots first", bag: []botclient.Item{wielding(sword), carrying(soulshot, 500), carrying(soulBeginner, 9)}, item: soulBeginner, on: true, match: true},
		{name: "the sword in the bag", bag: []botclient.Item{{ObjectID: 1, TemplateID: sword, Count: 1}, carrying(soulshot, 500)}},
		{name: "no shots", bag: []botclient.Item{wielding(sword)}},
		{name: "persona off", mod: func(p *botclient.Persona) { p.AutoShots = false }, bag: []botclient.Item{wielding(sword), carrying(soulshot, 500)}},
		{name: "the shot it has on", bag: []botclient.Item{wielding(sword), carrying(soulshot, 500)}, server: map[int32]bool{soulshot: true}},
		{
			name: "a mismatched one it has on goes off", bag: []botclient.Item{wielding(sword), carrying(soulshot, 500), carrying(soulshotD, 9)},
			server: map[int32]bool{soulshot: true, soulshotD: true}, item: soulshotD, match: true,
		},
		{
			name: "the sword taken out turns it off", bag: []botclient.Item{{ObjectID: 1, TemplateID: sword, Count: 1}, carrying(soulshot, 500)},
			server: map[int32]bool{soulshot: true}, item: soulshot, match: true,
		},
		{
			name: "one the server disabled stays off", bag: []botclient.Item{wielding(sword), carrying(soulshot, 500)},
			server: map[int32]bool{soulshot: false},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighterClass, tt.mod)
			r.bag(tt.bag...)
			for id, on := range tt.server {
				r.w.Apply(botclient.ExAutoSoulShot{TemplateID: id, Enabled: on}, t0)
			}
			item, on, match := toggle(r.s.Rule(t0))
			if item != tt.item || on != tt.on || match != tt.match {
				t.Errorf("Rule = %d on %v match %v, want %d on %v match %v", item, on, match, tt.item, tt.on, tt.match)
			}
		})
	}
}

// TestRuleRetry holds the request to one per change: none while a request is
// unanswered for ShotRetry, the same again after it, and a template the bot
// turned off is asked on again when it is wanted, the mark lasting until the
// server reports it enabled.
func TestRuleRetry(t *testing.T) {
	r := newRig(t, fighterClass, nil)
	r.bag(wielding(sword), carrying(soulshot, 500))
	a, ok := r.s.Rule(t0)
	if item, on, _ := toggle(a, ok); !ok || item != soulshot || !on {
		t.Fatalf("first Rule = %v %v, want soulshot on", a, ok)
	}
	r.s.Sent(a, t0)
	for _, d := range []time.Duration{time.Second, view.ShotRetry - time.Second} {
		if a, ok := r.s.Rule(at(d)); ok {
			t.Fatalf("Rule at %v = %v, want none before the retry", d, a)
		}
	}
	a, ok = r.s.Rule(at(view.ShotRetry))
	if item, on, _ := toggle(a, ok); !ok || item != soulshot || !on {
		t.Fatalf("Rule at the retry = %v %v, want soulshot on again", a, ok)
	}

	// The server answers on; the sword leaves the hand: one request off, then
	// the template is the bot's own off.
	r.w.Apply(botclient.ExAutoSoulShot{TemplateID: soulshot, Enabled: true}, at(time.Minute))
	r.s.Enabled(botclient.ExAutoSoulShot{TemplateID: soulshot, Enabled: true})
	r.bag(botclient.Item{ObjectID: 1, TemplateID: sword, Count: 1}, carrying(soulshot, 500))
	a, ok = r.s.Rule(at(time.Minute))
	if item, on, _ := toggle(a, ok); !ok || item != soulshot || on {
		t.Fatalf("Rule with the sword out = %v %v, want soulshot off", a, ok)
	}
	r.s.Sent(a, at(time.Minute))
	r.w.Apply(botclient.ExAutoSoulShot{TemplateID: soulshot, Enabled: false}, at(time.Minute))
	r.bag(wielding(sword), carrying(soulshot, 500))
	// Off by the server's word and the bot's own: wanted again, and asked on.
	a, ok = r.s.Rule(at(time.Minute))
	if item, on, _ := toggle(a, ok); !ok || item != soulshot || !on {
		t.Fatalf("Rule with the sword back = %v %v, want soulshot on", a, ok)
	}
	r.s.Sent(a, at(time.Minute))
	r.w.Apply(botclient.ExAutoSoulShot{TemplateID: soulshot, Enabled: false}, at(time.Minute+time.Second))
	// The server turned it off after its own stock ran out: the bot's own off
	// was forgotten by the enable the server answered, so it stays off.
	r.s.Enabled(botclient.ExAutoSoulShot{TemplateID: soulshot, Enabled: true})
	if a, ok := r.s.Rule(at(time.Minute + time.Second + view.ShotRetry)); ok {
		t.Errorf("Rule after the server's own off = %v, want none until a new stack", a)
	}
}

// TestDisabled holds the stadium's strip: a template the bot has marked off is
// asked on again only when the server reports it off and the bot wants it.
func TestDisabled(t *testing.T) {
	r := newRig(t, fighterClass, nil)
	r.bag(wielding(sword), carrying(soulshot, 500))
	r.w.Apply(botclient.ExAutoSoulShot{TemplateID: soulshot, Enabled: false}, t0)
	if a, ok := r.s.Rule(t0); ok {
		t.Fatalf("Rule with a template the server disabled = %v, want none", a)
	}
	r.s.Disabled(soulshot)
	a, ok := r.s.Rule(t0)
	if item, on, _ := toggle(a, ok); !ok || item != soulshot || !on {
		t.Fatalf("Rule with the strip's mark = %v %v, want soulshot on", a, ok)
	}
}

// TestShotsFor holds the shots a weapon charges for each class: the weapon's
// grade and kinds, the beginners' first, then blessed before plain.
func TestShotsFor(t *testing.T) {
	tests := []struct {
		name   string
		class  int32
		weapon int32
		want   []int32
	}{
		{"a fighter's no-grade", fighterClass, sword, []int32{soulBeginner, soulshot}},
		{"a fighter's D", fighterClass, swordD, []int32{soulshotD}},
		{"a mystic's no-grade", mysticClass, sword, []int32{spiritBegin, blessedSpirit, spiritshot}},
		{"a mystic's wand", mysticClass, wand, []int32{spiritBegin, blessedSpirit, spiritshot}},
		{"a fighter with a wand has no room", fighterClass, wand, nil},
		{"a weapon without room", fighterClass, stick, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.class, nil)
			if got := r.s.ShotsFor(r.s.WeaponOf(tt.weapon)); !slices.Equal(got, tt.want) {
				t.Errorf("ShotsFor = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestWeaponOf holds the no-datapack answers: a weapon of no grade with room for
// both kinds, charged by the builtin shots.
func TestWeaponOf(t *testing.T) {
	r := newRig(t, fighterClass, nil, true)
	w := r.s.WeaponOf(sword)
	if w.Grade != 0 || w.Soulshots != 1 || w.Spiritshots != 1 {
		t.Errorf("WeaponOf with no travel map = %+v, want a no-grade weapon with room for both", w)
	}
	if got := r.s.ShotsFor(w); !slices.Equal(got, []int32{5789, 1835}) {
		t.Errorf("ShotsFor = %v, want the builtin beginner's and no-grade soulshots", got)
	}
	if r.s.Sourced(soulshot) || r.s.BuyShot(w) != soulshot {
		t.Errorf("a bot with no travel map sources a shot or buys %d, want none and the plain soulshot", r.s.BuyShot(w))
	}
	m := newRig(t, mysticClass, nil, true)
	if got := m.s.BuyShot(m.s.WeaponOf(sword)); got != 2509 {
		t.Errorf("a mystic with no travel map buys %d, want the plain spiritshot", got)
	}
	d := newRig(t, fighterClass, nil)
	if got := d.s.WeaponOf(swordD); got.Grade != 1 || got.Soulshots != 1 {
		t.Errorf("WeaponOf(D sword) = %+v, want grade 1", got)
	}
}

// TestSources holds where a shot comes from and which one the shop buys: a
// spawned merchant, the market's listing, never a beginner's.
func TestSources(t *testing.T) {
	tests := []struct {
		name   string
		class  int32
		prices map[int32]int64
		weapon int32
		buy    int32
	}{
		{"a fighter at a merchant", fighterClass, nil, sword, soulshot},
		{"a mystic takes the blessed ones", mysticClass, nil, sword, blessedSpirit},
		{"nobody sells D", fighterClass, nil, swordD, 0},
		{"a market listing", fighterClass, map[int32]int64{soulshotD: 40}, swordD, soulshotD},
		{"a market listing of nothing", fighterClass, map[int32]int64{soulshotD: 0}, swordD, 0},
		{"the market never buys a beginner's", fighterClass, map[int32]int64{soulBeginner: 1}, sword, soulshot},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.class, nil)
			if tt.prices != nil {
				r.s.Hooks().MarketPrices = func() map[int32]int64 { return tt.prices }
			}
			if got := r.s.BuyShot(r.s.WeaponOf(tt.weapon)); got != tt.buy {
				t.Errorf("BuyShot = %d, want %d", got, tt.buy)
			}
		})
	}
	r := newRig(t, fighterClass, nil)
	if !r.s.Sourced(soulshot) || r.s.Sourced(soulBeginner) || r.s.Sourced(soulshotD) || r.s.Sourced(1) {
		t.Error("Sourced is not the merchant's list alone")
	}
}

// TestBacked holds when a weapon is kept charged: by a source, or by enough
// shots carried, or by the shots the wielded weapon fires.
func TestBacked(t *testing.T) {
	tests := []struct {
		name    string
		bag     []botclient.Item
		weapon  int32
		carried bool
		want    bool
	}{
		{"a merchant sells them", nil, sword, false, true},
		{"nobody sells them", nil, swordD, true, false},
		{"carried ones do not count unless asked", []botclient.Item{carrying(soulshotD, 900)}, swordD, false, false},
		{"enough carried", []botclient.Item{carrying(soulshotD, 900)}, swordD, true, true},
		{"a few looted are not enough", []botclient.Item{wielding(sword), carrying(soulshotD, 50)}, swordD, true, false},
		{"a few of the wielded weapon's shots are", []botclient.Item{wielding(swordD), carrying(soulshotD, 50)}, swordD, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// A stock of 100 to 200 sets the target at its Min.
			r := newRig(t, fighterClass, func(p *botclient.Persona) { p.Shop.Soulshots = botclient.ShotStock{Min: 100, Max: 200} })
			r.bag(tt.bag...)
			if got := r.s.Backed(r.s.WeaponOf(tt.weapon), tt.carried); got != tt.want {
				t.Errorf("Backed = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestTarget holds the shots a weapon is backed by: a stock's Min, a Restock
// row's Max, else a trip's worth, clamped by the weight left.
func TestTarget(t *testing.T) {
	tests := []struct {
		name string
		mod  func(*botclient.Persona)
		self func(*botclient.SelfState)
		want int32
	}{
		// 60 minutes at the base attack speed: 60000 / (500000/333) attacks.
		{"a trip's worth", nil, nil, 2398},
		{"a stock's Min", func(p *botclient.Persona) { p.Shop.Soulshots = botclient.ShotStock{Min: 100, Max: 200} }, nil, 100},
		{"a restock row's Max", func(p *botclient.Persona) {
			p.Shop.Restock = []botclient.Restock{{Item: soulshot, Min: 10, Max: 700}}
		}, nil, 700},
		// 45 percent of 1000 less a load of 400 leaves 50, two a shot.
		{"within the weight left", func(p *botclient.Persona) { p.Supply.BuyLoad = 45 }, func(s *botclient.SelfState) { s.MaxLoad, s.Load = 1000, 400 }, 25},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighterClass, tt.mod)
			if tt.self != nil {
				tt.self(&r.w.Self)
			}
			got := r.s.Target(r.s.WeaponOf(sword))
			if tt.name == "a trip's worth" {
				if want := r.m.ShotNeed(meterOf(r.s, sword)); got != want || got == 0 {
					t.Errorf("Target = %d, want the meter's %d", got, want)
				}
				return
			}
			if got != tt.want {
				t.Errorf("Target = %d, want %d", got, tt.want)
			}
		})
	}
}

// meterOf is the meter's view of the weapon of template id.
func meterOf(s *Shots, id int32) usemeter.Weapon {
	w := s.WeaponOf(id)
	return s.meterWeapon(w, s.BuyShot(w))
}

// TestWeaponsAndMeter holds the weapons the shots are bought for: the wielded
// one and the gear errand's next, each as the meter reads it, and the meter's
// supplies holding the shot the shop buys for each.
func TestWeaponsAndMeter(t *testing.T) {
	r := newRig(t, fighterClass, nil)
	if len(r.s.Weapons()) != 0 || len(r.s.Meter()) != 0 {
		t.Fatal("a bot with no weapon holds one")
	}
	r.bag(wielding(sword))
	if got := r.s.Weapons(); len(got) != 1 || got[0].Soulshots != 1 {
		t.Fatalf("Weapons = %+v, want the wielded sword", got)
	}
	next := botclient.Item{ObjectID: 77, TemplateID: swordD, Count: 1}
	r.s.Hooks().NextWeapon = func() botclient.Item { return next }
	got := r.s.Meter()
	if len(got) != 2 || got[0].Buy != soulshot || !slices.Equal(got[0].Shots, []int32{soulBeginner, soulshot}) || got[1].Buy != 0 || !slices.Equal(got[1].Shots, []int32{soulshotD}) {
		t.Fatalf("Meter = %+v, want the sword buying the plain soulshot and the D sword's shots unsold", got)
	}
	supplies := r.m.Supplies()
	if i := slices.IndexFunc(supplies, func(s usemeter.Supply) bool { return s.Item == soulshot }); i < 0 || supplies[i].Count == 0 {
		t.Errorf("Supplies = %+v, want the soulshot with a trip target", supplies)
	}
	if !r.s.Usable(soulshot) || !r.s.Usable(soulshotD) || r.s.Usable(spiritshot) {
		t.Error("Usable is not the shots of the two weapons")
	}
}

// TestWants holds the shots the shop buys: up to a stock's Max under its Min,
// else up to the trip target under Refill percent of it, none for a Restock row.
func TestWants(t *testing.T) {
	tests := []struct {
		name  string
		mod   func(*botclient.Persona)
		carry int32
		want  []usemeter.Row
	}{
		{"under the stock's Min", func(p *botclient.Persona) { p.Shop.Soulshots = botclient.ShotStock{Min: 100, Max: 300} }, 50, []usemeter.Row{{Item: soulshot, Count: 250}}},
		{"over the stock's Min", func(p *botclient.Persona) { p.Shop.Soulshots = botclient.ShotStock{Min: 100, Max: 300} }, 150, nil},
		{"a restock row buys them", func(p *botclient.Persona) {
			p.Shop.Restock = []botclient.Restock{{Item: soulshot, Min: 10, Max: 700}}
		}, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighterClass, tt.mod)
			bag := []botclient.Item{wielding(sword)}
			if tt.carry > 0 {
				bag = append(bag, carrying(soulshot, tt.carry))
			}
			r.bag(bag...)
			if got := r.s.Wants(); !slices.Equal(got, tt.want) {
				t.Errorf("Wants = %v, want %v", got, tt.want)
			}
		})
	}

	r := newRig(t, fighterClass, nil)
	r.bag(wielding(sword), carrying(soulshot, 10))
	target := r.m.TripTarget(soulshot)
	if got := r.s.Wants(); target <= 10 || !slices.Equal(got, []usemeter.Row{{Item: soulshot, Count: target - 10}}) {
		t.Errorf("Wants with a few = %v, want the soulshot up to its trip target %d", got, target)
	}
	r.bag(wielding(sword), carrying(soulshot, target))
	if got := r.s.Wants(); got != nil {
		t.Errorf("Wants with a full stack = %v, want none", got)
	}
}

// TestKeeps holds the shots the bot keeps rather than sells: the beginners', the
// wielded weapon's and a weapon kept to fall back to.
func TestKeeps(t *testing.T) {
	r := newRig(t, fighterClass, nil)
	spare := botclient.Item{ObjectID: 88, TemplateID: swordD, Count: 1}
	r.bag(wielding(sword), spare)
	if !r.s.Keeps(soulBeginner) || !r.s.Keeps(soulshot) || r.s.Keeps(soulshotD) || r.s.Keeps(spiritshot) {
		t.Error("Keeps is not the beginners' and the wielded weapon's shots")
	}
	r.s.Hooks().FallsBack = func(it botclient.Item) bool { return it.ObjectID == spare.ObjectID }
	if !r.s.Keeps(soulshotD) {
		t.Error("the shots of a weapon kept to fall back to are junk")
	}
}

// TestCarriedOnly holds a weapon charged only by the shots the bot carries.
func TestCarriedOnly(t *testing.T) {
	r := newRig(t, fighterClass, func(p *botclient.Persona) { p.Shop.Soulshots = botclient.ShotStock{Min: 100, Max: 200} })
	r.bag(carrying(soulshotD, 900))
	if !r.s.CarriedOnly(swordD) || r.s.CarriedOnly(sword) || r.s.CarriedOnly(0) || r.s.CarriedOnly(9999) {
		t.Error("CarriedOnly is not the weapon whose shots only the bag has")
	}
	n := newRig(t, fighterClass, nil, true)
	if n.s.CarriedOnly(sword) {
		t.Error("a bot with no travel map has a carried-only weapon")
	}
}

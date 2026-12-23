package gear

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestGearTown holds the any-town trip's answers with no gatekeeper trip (the trip feature
// off: no town to start from, so the zero point and the adena alone decides): paid when the
// adena past the gear floor pays the goal, never with the purchase off, the goal narrowed by
// the exchange's hook, and the rental's town when no goal is paid.
func TestGearTown(t *testing.T) {
	rentalTown := Point{X: 5000, Y: 7}
	tests := []struct {
		name     string
		adena    int32
		edit     func(r *rig)
		wantPaid bool
		wantTown Point
	}{
		{name: "the goal is paid", adena: 100000, wantPaid: true},
		{name: "too little adena", adena: 1100},
		{name: "the purchase is off", adena: 100000, edit: func(r *rig) { r.p.Gear.Buy = false }},
		{name: "no travel map", adena: 100000, edit: func(r *rig) { r.cfg.Travel = nil }},
		{name: "the exchange takes the goal", adena: 100000, edit: func(r *rig) {
			r.g.d.Hooks.MerchantGoal = func([]int32) []int32 { return nil }
		}},
		{name: "a rental when no goal is paid", adena: 1100, edit: func(r *rig) {
			r.g.d.Hooks.MultisellTown = func() (Point, bool) { return rentalTown, true }
		}, wantPaid: true, wantTown: rentalTown},
		{name: "a paid goal before the rental", adena: 100000, edit: func(r *rig) {
			r.g.d.Hooks.MultisellTown = func() (Point, bool) { return rentalTown, true }
		}, wantPaid: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighter, fighterClass, adena(tt.adena))
			if tt.edit != nil {
				tt.edit(r)
			}
			if len(r.g.ShopGoal()) == 0 && r.cfg.Travel != nil && r.p.Gear.Buy {
				t.Fatal("the rig has no gear goal to pay")
			}
			town, paid := r.g.gearTown()
			if paid != tt.wantPaid || town != tt.wantTown || r.g.GearPaid() != tt.wantPaid || r.g.GearTown() != tt.wantTown {
				t.Errorf("gearTown = %v, %v (GearPaid %v), want %v, %v", town, paid, r.g.GearPaid(), tt.wantTown, tt.wantPaid)
			}
		})
	}
}

// TestPaidTowns holds the status's towns: none without a start, a trip or the gatekeepers'
// fares, nor for a bot with karma.
func TestPaidTowns(t *testing.T) {
	r := newRig(t, fighter, fighterClass, adena(100000))
	near := Point{}
	if got := r.g.PaidTowns(nil); got != nil {
		t.Errorf("no town given: %v", got)
	}
	if got := r.g.PaidTowns(&near); got != nil {
		t.Errorf("no gatekeeper trip: %v, want no town paid", got)
	}
	r.w.Self.Karma = 10
	if got := r.g.PaidTowns(&near); got != nil {
		t.Errorf("a bot with karma: %v", got)
	}
	r.cfg.Travel = botclient.NewTravelMap(datapackOf(), botclient.DefaultSupplyConfig())
	if r.g.travelTowns() != nil && len(r.g.travelTowns()) != 0 {
		t.Errorf("towns of a map with no gatekeeper: %v", r.g.travelTowns())
	}
}

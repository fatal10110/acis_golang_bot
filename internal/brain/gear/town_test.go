package gear

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/travel"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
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

// TestGearTownTrip holds the any-town trip with a real gatekeeper trip (#880, #915): the
// goal only Giran sells is paid with the fare there on top, a nearest town that sells it
// stays the choice with no fare, the cheapest fare of two towns that sell it wins, the way
// back from the town counts, and no fare within Travel.MaxPrice, no way back or karma pays
// nothing.
func TestGearTownTrip(t *testing.T) {
	probe := townRig(t, 100_000_000, nil)
	goal := probe.g.ShopGoal()
	if len(goal) == 0 {
		t.Fatal("the rig has no gear goal to pay")
	}
	price := int32(probe.g.spend(goal))
	tests := []struct {
		name     string
		adena    int32
		dp       func(dp *datapack.Datapack)
		edit     func(r *rig)
		wantTown Point
		wantPaid bool
	}{
		{name: "the fare counted: paid", adena: price + giranFare, wantTown: giranTown, wantPaid: true},
		{name: "the fare counted: one short", adena: price + giranFare - 1, wantTown: giranTown},
		{name: "the nearest town sells it: no fare", adena: price, wantPaid: true, dp: func(dp *datapack.Datapack) {
			m := dp.Spawnlist.Makers[0]
			m.Spawns = append(m.Spawns, datapack.Spawn{NPCID: merchant, Positions: []datapack.Position{{X: 2100}}})
		}},
		{name: "the cheapest fare of two towns that sell it", adena: price + adenFare, wantTown: adenTown, wantPaid: true, dp: addAden},
		{name: "the way back counts in the choice", adena: price + giranFare + backFare, wantTown: giranTown, wantPaid: true, edit: (*rig).farmsAtOren, dp: func(dp *datapack.Datapack) {
			addAden(dp)
			dp.Teleports[int(adenGK)] = []travel.Teleport{tele(5000, 2100)}
		}},
		{name: "fare above Travel.MaxPrice", adena: price + 100000, edit: func(r *rig) { r.p.Travel.MaxPrice = giranFare - 1 }},
		{name: "karma takes no gatekeeper", adena: price + 100000, edit: func(r *rig) { r.w.Self.Karma = 100 }},
		{name: "the way back is paid", adena: price + giranFare + backFare, wantTown: giranTown, wantPaid: true, edit: (*rig).farmsAtOren},
		{name: "one short of the way back", adena: price + giranFare + backFare - 1, wantTown: giranTown, edit: (*rig).farmsAtOren},
		{name: "no gatekeeper back", adena: price + 100000, dp: noWayBack, edit: (*rig).farmsAtOren},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := townRig(t, tt.adena, tt.dp)
			if tt.edit != nil {
				tt.edit(r)
			}
			r.rebuild()
			town, paid := r.g.gearTown()
			if town != tt.wantTown || paid != tt.wantPaid || r.g.GearPaid() != tt.wantPaid || r.g.GearTown() != tt.wantTown {
				t.Errorf("gearTown = %v %v (GearPaid %v), want %v %v", town, paid, r.g.GearPaid(), tt.wantTown, tt.wantPaid)
			}
		})
	}
}

// TestPaidTowns holds the status's towns (#995) with a real gatekeeper trip: the town the
// fare and the way back from there are carried for, none short of the fare, with no way
// back, past Travel.MaxPrice, for a bot with karma, or with no start town or no trip.
func TestPaidTowns(t *testing.T) {
	near := orenTown
	tests := []struct {
		name  string
		adena int32
		dp    func(dp *datapack.Datapack)
		edit  func(r *rig)
		near  *Point
		want  []Point
	}{
		{name: "the fare carried", adena: giranFare, want: []Point{giranTown}},
		{name: "short of the fare", adena: giranFare - 1},
		{name: "the way back carried", adena: giranFare + backFare, edit: (*rig).farmsAtOren, want: []Point{giranTown}},
		{name: "short of the way back", adena: giranFare + backFare - 1, edit: (*rig).farmsAtOren},
		{name: "no way back", adena: 5000, edit: (*rig).farmsAtOren, dp: noWayBack},
		{name: "past MaxPrice", adena: 5000, edit: func(r *rig) { r.p.Travel.MaxPrice = giranFare - 1 }},
		{name: "karma", adena: 5000, edit: func(r *rig) { r.w.Self.Karma = 100 }},
		{name: "two towns", adena: 5000, dp: addAden, want: []Point{giranTown, adenTown}},
		{name: "no town given", adena: 5000, near: &Point{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := townRig(t, tt.adena, tt.dp)
			if tt.edit != nil {
				tt.edit(r)
			}
			r.rebuild()
			from := &near
			if tt.near != nil {
				from = tt.near
			}
			got := r.g.PaidTowns(from)
			if tt.name == "no town given" {
				got = r.g.PaidTowns(nil)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("paid towns %v, want %v", got, tt.want)
			}
		})
	}
}

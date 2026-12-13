package botclient

import (
	"testing"
	"time"

	actorplayer "github.com/fatal10110/acis_golang/shared/model/actor/player"
	"github.com/fatal10110/acis_golang/shared/model/location"
	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// landIn gives b's travel map one restart region, the map tile of the world
// origin, whose Scroll of Escape lands at at.
func landIn(b *Brain, at Point) {
	b.cfg.Travel.restarts = restartTable([]datapack.RestartPoint{{
		Name: "region", Tiles: []datapack.MapTile{originTile},
		Spawns: []location.Location{{X: int(at.X), Y: int(at.Y)}},
	}}, nil)
}

// TestEscapeTown checks the restart point the server resolves at a position
// (restart.Table.CalculatedPoint): a restart area's for the race of the class
// played, else the map tile's, redirected for a banned base race; and the
// town nearest its places, the nearest town where there is none.
func TestEscapeTown(t *testing.T) {
	near, region, other := Point{}, Point{X: 50000}, Point{X: 100000}
	loc := func(p Point) []location.Location { return []location.Location{{X: int(p.X), Y: int(p.Y)}} }
	area, err := restart.NewArea([]location.Point{{X: 900, Y: 900}, {X: 1100, Y: 900}, {X: 1100, Y: 1100}, {X: 900, Y: 1100}}, -100, 100,
		map[actorplayer.Race]string{actorplayer.RaceHuman: "other"})
	if err != nil {
		t.Fatal(err)
	}
	table := restartTable([]datapack.RestartPoint{
		{
			Name: "region", Tiles: []datapack.MapTile{originTile}, Spawns: loc(region),
			HasBannedRace: true, BannedRace: actorplayer.RaceDarkElf, BannedPoint: "other",
		},
		{Name: "other", Spawns: loc(other)},
	}, []restart.Area{area})
	inArea := Point{X: 1000, Y: 1000}
	const humanFighter, darkFighter, orcFighter int32 = 0, 31, 44
	tests := []struct {
		name        string
		at          Point
		race, class int32
		karma       int32
		noTable     bool
		want        Point
	}{
		{name: "the region's point", at: Point{X: 10}, class: humanFighter, want: region},
		{name: "karma: the same point", at: Point{X: 10}, karma: 100, want: region},
		{name: "a banned base race", at: Point{X: 10}, race: 2, class: darkFighter, want: other},
		{name: "an area over the region", at: inArea, class: humanFighter, want: other},
		{name: "the area goes by the class played", at: inArea, class: orcFighter, want: near},
		{name: "above the area", at: Point{X: 1000, Y: 1000, Z: 500}, class: humanFighter, want: region},
		{name: "no region", at: Point{X: -100000}, want: near},
		{name: "no restart points", at: Point{X: 10}, noTable: true, want: near},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newTripBrain(t)
			b.cfg.Travel.gatekeepers = []gatekeeper{{at: near}, {at: region}, {at: other}}
			b.towns = nil
			if !tt.noTable {
				b.cfg.Travel.restarts = table
			}
			b.world.Self.Race, b.world.Self.ClassID, b.world.Self.Karma = tt.race, tt.class, tt.karma
			if got := b.escapeTown(tt.at); got == nil || *got != tt.want {
				t.Errorf("escapeTown(%v) = %v, want %v", tt.at, got, tt.want)
			}
		})
	}
}

// TestLandingTown checks the town of a restart point whose places lie by two
// towns: the one by the most of them.
func TestLandingTown(t *testing.T) {
	b := newTripBrain(t)
	b.cfg.Travel.gatekeepers = []gatekeeper{{at: Point{}}, {at: Point{X: 50000}}}
	b.towns = nil
	got := b.landingTown([]location.Location{{X: 100}, {X: 49000}, {X: 51000}})
	if got == nil || *got != (Point{X: 50000}) {
		t.Errorf("landingTown = %v, want the town by two of the three places", got)
	}
	if got := b.landingTown(nil); got != nil {
		t.Errorf("landingTown of no place = %v, want none", got)
	}
}

// TestSaleTownFromLanding checks the town a sale trip takes a scroll to when
// the bot stands nearest Oren and a Scroll of Escape lands it in Giran: with
// the scroll it is planned from Giran, without it from Oren, and a trip that
// turns to walking is planned again from Oren.
func TestSaleTownFromLanding(t *testing.T) {
	// The zero goal is the town the trip starts at.
	tests := []struct {
		name        string
		workshop    Point
		scroll      bool
		want, walks Point
	}{
		{name: "sold where the scroll lands", workshop: giranTown, scroll: true, walks: giranTown},
		{name: "sold in the nearest town", workshop: orenTown, scroll: true, want: orenTown},
		{name: "no scroll: sold in the other town", workshop: giranTown, want: giranTown, walks: giranTown},
		{name: "no scroll: sold in the nearest town", workshop: orenTown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newSaleTownBrain(t, 100000, saleListing, tt.workshop)
			landIn(b, giranTown)
			if tt.scroll {
				b.world.Inventory.Items[0x2a03] = lootStack(0x2a03, scrollOfEscape, 1)
			}
			b.supplyTrip = supplyTrip{since: t0, cause: causeSale}
			b.planGoal(at0())
			if got := b.supplyTrip.goal; got != tt.want {
				t.Fatalf("goal = %v, want %v", got, tt.want)
			}
			b.walkInstead(at0())
			if got := b.supplyTrip.goal; got != tt.walks {
				t.Errorf("walking goal = %v, want %v", got, tt.walks)
			}
		})
	}
}

// TestRecallThatTookNowherePlansAgain checks a recall with no teleport: the
// trip walks, its goal planned from the town it walks to.
func TestRecallThatTookNowherePlansAgain(t *testing.T) {
	b, _ := newSaleTownBrain(t, 100000, saleListing, giranTown)
	landIn(b, giranTown)
	b.world.Inventory.Items[0x2a03] = lootStack(0x2a03, scrollOfEscape, 1)
	b.supplyTrip = supplyTrip{since: t0, cause: causeSale, escapeAt: t0}
	if b.escaping(t0.Add(time.Minute)) {
		t.Fatal("still escaping a minute after the scroll went out")
	}
	if v := b.supplyTrip; !v.walk || v.goal != giranTown {
		t.Errorf("walk %v goal %v, want a walk on to %v", v.walk, v.goal, giranTown)
	}
}

// TestBuyTownFromLanding checks a customer sale's call: a post in the town a
// Scroll of Escape lands in calls the customer to the trip's own town, not on
// by gatekeeper.
func TestBuyTownFromLanding(t *testing.T) {
	for _, scroll := range []bool{true, false} {
		holder, cust, _ := drPair(t)
		holder.world.Self.move = stopAt(drFar)
		holder.ruleHandover(at(time.Second))
		cust.cfg.Travel.gatekeepers = []gatekeeper{{at: Point{}}, {at: drFar}}
		cust.towns = nil
		landIn(cust, drFar)
		want := drFar
		if scroll {
			cust.world.Inventory.Items[0x2a03] = lootStack(0x2a03, scrollOfEscape, 1)
			want = Point{}
		}
		setNow(cust, at(2*time.Second))
		if goal, ok := cust.buyTown(at(2 * time.Second)); !ok || goal != want {
			t.Errorf("scroll %v: buyTown = %v %v, want %v true", scroll, goal, ok, want)
		}
	}
}

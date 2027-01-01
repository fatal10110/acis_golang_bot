package party

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/geo/block"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/geo/geotest"
)

// wideNav is splitNav's ground and wall out past the substitute-town tests' towns.
// Built once.
func wideNav(t *testing.T) *botclient.Nav {
	t.Helper()
	wideOnce.Do(func() {
		g := (&geotest.Terrain{}).Raise(512, 0, 515, block.RegionBlocksY*block.CellsY-1, geotest.Wall)
		wideShared, wideErr = buildTestNav(g, navWindow(0, 0, 15, 7))
	})
	if wideErr != nil {
		t.Fatal(wideErr)
	}
	return wideShared
}

var (
	wideOnce   sync.Once
	wideShared *botclient.Nav
	wideErr    error
)

// The towns of the substitute-town tests (#1720), east of the wall but for the
// walled one: the member's town, the landed town the trip goes to, the leader's town and a
// side town, both of which only send players out. walledTown is the landed town nearest
// the leader, across the wall.
var (
	mateTown   = Point{X: 30000, Y: 2000}
	shortTown  = Point{X: 20000, Y: 2000}
	sendTown   = Point{X: 10000, Y: 2000}
	sideTown   = Point{X: 13000, Y: 12000}
	walledTown = Point{X: 5000, Y: 2000}
	sendLeader = Point{X: 10500, Y: 2000}
)

// besideTown is a place in the town at, clear of its gatekeeper.
func besideTown(at Point) Point { return Point{X: at.X + 50, Y: at.Y} }

// outOnly are towns no teleport lands in but the member's, the short one and the walled.
func outOnly() []gate {
	to := func(i int, at Point, price int32) gdest { return gdest{index: i, at: besideTown(at), price: price} }
	return []gate{
		{npc: gkNear, at: mateTown, dests: []gdest{to(0, shortTown, tripFee), to(1, walledTown, tripFee)}},
		{npc: gkFar, at: shortTown, dests: []gdest{to(0, mateTown, 900)}},
		{npc: 31003, at: sendTown, dests: []gdest{to(0, mateTown, 900)}},
		{npc: 31004, at: sideTown, dests: []gdest{to(0, mateTown, 900)}},
		{npc: 31005, at: walledTown, dests: []gdest{to(0, mateTown, 900)}},
	}
}

// walledOnly are outOnly whose one landed town is across the wall.
func walledOnly() []gate {
	gs := outOnly()
	for i := range gs {
		gs[i].dests = []gdest{{index: 0, at: besideTown(walledTown), price: tripFee}}
	}
	gs[4].dests = []gdest{{index: 0, at: Point{X: 90000, Y: 30000}, price: 900}}
	return gs
}

// spotBy is a spot of a level 20 bot's level by the town at.
func spotBy(name string, at Point) datapack.Spot { return spotAt(name, at.X, at.Y+1000, 18, 21) }

// shortRig is a member of its bot party standing at from, its leader reported at lead,
// out of sight, on the towns of gs with sps.
func shortRig(t *testing.T, adena int32, gs []gate, from, lead Point, sps ...datapack.Spot) *srig {
	t.Helper()
	r := newSRig(t, 20, adena, mapOf(nil, gs...), wideNav(t), sps...)
	r.cfg.Persona.Travel.Gap = time.Minute
	r.p.SetSlot(joinSlot("Leader"))
	r.window(leadID, row(leadID, "Leader", 25))
	r.w.Apply(botclient.StopMove{ObjectID: selfID, Pos: from}, t0)
	r.report(leadID, lead, t0)
	return r
}

// TestTripToATownShortOfTheLeaders (#1720): a join member whose leader is nearest a town
// no teleport lands in takes the gatekeeper to the landed town nearest the leader from
// which the walk to it plans, with the fare and way back rules of every such trip, or
// walks on once it is nearer than that.
func TestTripToATownShortOfTheLeaders(t *testing.T) {
	atHome := spotBy("home", sendTown)
	for _, tt := range []struct {
		name  string
		adena int32
		gates []gate
		from  Point
		lead  Point
		spots []datapack.Spot
		edit  func(r *srig)
		trips bool
		// logs is what the log holds once the bot left the party, "" when it stays.
		logs string
	}{
		{name: "the nearest landed town with a walk", adena: tripFee, trips: true},
		{name: "one short of the fare", adena: tripFee - 1, logs: "reason=fare town=\"{X:20000"},
		{name: "no landed town with a walk", adena: tripFee, gates: walledOnly(), logs: "reason=town_not_reached town=\"{X:10000"},
		// Far from every gatekeeper, as on a walk from the landing.
		{name: "in the substitute's cell", adena: tripFee, from: Point{X: 24000, Y: 9000}},
		{name: "a walk little longer than the substitute's", adena: tripFee + 900, from: sideTown},
		{name: "the walk done before it is dropped as behind", adena: tripFee, trips: true, edit: runs(20)},
		{name: "the walk too long to do before", adena: tripFee, logs: "reason=town_not_reached town=\"{X:10000", edit: runs(10)},
		{name: "in the substitute's cell, too slow for the walk", adena: tripFee, from: Point{X: 24000, Y: 9000}, edit: runs(10)},
		// At 17 the walk from the substitute alone is done in time. The way to a
		// gatekeeper in reach (2000) counts with it; out of reach it does not, and the
		// member is left to recall.
		{name: "too long with the way to the gatekeeper", adena: tripFee, from: Point{X: 30000, Y: 3900}, edit: runs(17), logs: "reason=town_not_reached town=\"{X:10000"},
		{name: "no gatekeeper in reach", adena: tripFee, from: Point{X: 30000, Y: 4100}, edit: runs(17), logs: "reason=no_gatekeeper_in_reach town=\"{X:20000"},
		// The way back is the leader's town's: 900 from it and the fee again, not the
		// substitute's.
		{name: "the way back from the leader's town", adena: 2*tripFee + 900, spots: []datapack.Spot{spotBy("short", shortTown)}, trips: true},
		{name: "one short of it", adena: 2*tripFee + 899, spots: []datapack.Spot{spotBy("short", shortTown)}, logs: "no way back to a spot of its level\" fee=1000 town=\"{X:20000"},
		{
			name: "a landing in the leader's town, the member nearer it", adena: tripFee, trips: true,
			from: Point{X: 16500, Y: 4000}, lead: Point{X: 17500, Y: 2000}, spots: []datapack.Spot{spotBy("short", shortTown)},
			gates: append(outOnly()[:2], gate{npc: 31004, at: Point{X: 16000, Y: 5500}, dests: []gdest{{index: 0, at: besideTown(mateTown), price: 0}}}),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.gates == nil {
				tt.gates = outOnly()
			}
			if tt.from == (Point{}) {
				tt.from = mateTown
			}
			if tt.lead == (Point{}) {
				tt.lead = sendLeader
			}
			if tt.spots == nil {
				tt.spots = []datapack.Spot{atHome}
			}
			r := shortRig(t, tt.adena, tt.gates, tt.from, tt.lead, tt.spots...)
			if tt.edit != nil {
				tt.edit(r)
			}
			r.p.TripToBotLeader(at(time.Second))
			if got := r.tr.Active() && r.tr.Follow(); got != tt.trips {
				t.Fatalf("planned the trip = %v, want %v\n%s", got, tt.trips, r.logs.String())
			}
			if got := r.left(); got != (tt.logs != "") {
				t.Fatalf("left the party = %v, want %v\n%s", got, tt.logs != "", r.logs.String())
			}
			if !strings.Contains(r.logs.String(), tt.logs) {
				t.Fatalf("log without %q:\n%s", tt.logs, r.logs.String())
			}
		})
	}
}

// runs sets the bot's run speed, and its walk speed under it.
func runs(speed int32) func(r *srig) {
	return func(r *srig) { r.w.Self.RunSpeed, r.w.Self.WalkSpeed = speed, speed/2 }
}

// TestRecallForATownShortOfTheLeaders (#1720): a member farther from every gatekeeper
// than the trip search walks recalls for the town its trip goes to.
func TestRecallForATownShortOfTheLeaders(t *testing.T) {
	r := shortRig(t, 3000, outOnly(), Point{X: 30000, Y: 12000}, sendLeader, spotBy("home", sendTown), spotBy("mate", mateTown))
	r.w.Apply(botclient.ItemList{Items: []botclient.Item{
		{ObjectID: 0x30000060, TemplateID: adenaTpl, Count: 3000}, {ObjectID: 0x30000061, TemplateID: scrollOfEscape, Count: 1},
	}}, t0)
	r.p.TripToBotLeader(at(time.Second))
	if c := r.p.follow.recall; !c.due || c.town != shortTown {
		t.Fatalf("recall %+v, want due for %v\n%s", c, shortTown, r.logs.String())
	}
}

// TestBehindForIsTheOrganizers holds the walk bound of a trip to the organizer's drop.
func TestBehindForIsTheOrganizers(t *testing.T) {
	if got := botparty.DefaultPolicy().BehindFor; got != behindFor {
		t.Fatalf("behindFor %v, the organizer drops after %v", behindFor, got)
	}
}

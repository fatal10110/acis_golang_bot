package townhops

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestPlanHop checks when a due hop plans a trip, and which.
func TestPlanHop(t *testing.T) {
	due := at(2 * time.Minute)
	tests := []struct {
		name  string
		adena int32
		setup func(r *rig)
		// wantGK is the gatekeeper's index (-1 for no hop); wantDests the
		// destination indexes the hop may pick.
		wantGK    int
		wantDests []int
	}{
		{name: "the town it can afford", adena: 5000, wantGK: 0, wantDests: []int{1}},
		{name: "every town it can afford", adena: 50000, wantGK: 0, wantDests: []int{0, 1}},
		{name: "persona price cap", adena: 50000, setup: func(r *rig) { r.p.Town.MaxPrice = 1000 }, wantGK: 0, wantDests: []int{1}},
		{name: "no adena", wantGK: -1},
		{name: "not due", adena: 5000, setup: func(r *rig) { r.th.hopAt = due.Add(time.Second) }, wantGK: -1},
		{name: "spell not started", adena: 5000, setup: func(r *rig) { r.th.hopAt = time.Time{} }, wantGK: -1},
		{name: "persona never hops", adena: 5000, setup: func(r *rig) { r.p.Town.HopMax = 0 }, wantGK: -1},
		{name: "no travel map", adena: 5000, setup: func(r *rig) { r.cfg.Travel = nil }, wantGK: -1},
		{name: "feature off", adena: 5000, setup: func(r *rig) { r.p.Features = 1 << botclient.FeatureGatekeeperTrip }, wantGK: -1},
		{name: "no gatekeeper trip", adena: 5000, setup: func(r *rig) { r.p.Features = 1 << botclient.FeatureTownHops }, wantGK: -1},
		{name: "a workshop never hops", adena: 5000, setup: func(r *rig) { r.p.Features |= 1 << botclient.FeatureWorkshop; r.p.Workshop.TownMax = time.Hour }, wantGK: -1},
		{name: "gatekeeper beyond reach", adena: 5000, setup: func(r *rig) { r.p.Town.Reach = 1999 }, wantGK: -1},
		{name: "gatekeeper shunned", adena: 5000, setup: func(r *rig) { r.tr.Shun(0, due.Add(time.Hour)) }, wantGK: -1},
		{name: "nearest gatekeeper", adena: 50000, setup: func(r *rig) {
			r.p.Town.Reach = 100000
			r.moveTo(botclient.Point{X: 95000})
		}, wantGK: 1, wantDests: []int{0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.adena)
			r.th.hopAt = due
			if tt.setup != nil {
				tt.setup(r)
			}
			planned := r.th.PlanHop(due)
			if !planned {
				if tt.wantGK >= 0 {
					t.Fatalf("no hop, want one from gatekeeper %d", tt.wantGK)
				}
				if r.tr.Active() {
					t.Fatal("a trip without a hop")
				}
				return
			}
			if got := r.tr.Gatekeeper(); tt.wantGK < 0 || got != tt.wantGK || !slices.Contains(tt.wantDests, r.tr.Dest().Index()) {
				t.Fatalf("hop from %d to %d, want from %d to one of %v", got, r.tr.Dest().Index(), tt.wantGK, tt.wantDests)
			}
			if !r.th.hopAt.IsZero() || !r.tr.Active() {
				t.Fatalf("hopAt %v, trip active %v: want a trip and the spell restarting after it", r.th.hopAt, r.tr.Active())
			}
		})
	}
}

// TestPlanHopSpell checks the idle spell: it starts at the first check, and a
// due hop with no gatekeeper to take it waits another.
func TestPlanHopSpell(t *testing.T) {
	r := newRig(t, 0)
	r.p.Town.HopMin, r.p.Town.HopMax = time.Minute, 2*time.Minute
	if r.th.PlanHop(at(time.Second)) {
		t.Fatal("first check hops, want the spell to start")
	}
	first := r.th.hopAt
	if first.Before(at(61*time.Second)) || !first.Before(at(121*time.Second)) {
		t.Fatalf("hop due at %v, want 1-2 minutes after the first check", first.Sub(t0))
	}
	if r.th.PlanHop(first) {
		t.Fatal("hop with no adena")
	}
	if !r.th.hopAt.After(first) {
		t.Fatalf("next hop at %v, want a spell after %v", r.th.hopAt.Sub(t0), first.Sub(t0))
	}
}

// TestPlanHopFixedSpellDrawsNothing holds the generator's order: a spell with
// no room (HopMin = HopMax) draws nothing, so the draws of the idle drift that
// shares the generator are the present brain's.
func TestPlanHopFixedSpellDrawsNothing(t *testing.T) {
	r := newRig(t, 5000)
	before := *r.th.d.Rand
	r.th.PlanHop(at(time.Second))
	if got := r.th.hopAt; !got.Equal(at(time.Second + time.Minute)) {
		t.Fatalf("hopAt %v, want exactly a minute after the first check", got.Sub(t0))
	}
	if after := *r.th.d.Rand; after != before {
		t.Error("a fixed spell drew from the generator")
	}
}

// TestPlanHopFromVillageMerchant checks that the town persona's default reach
// takes a bot standing at a village's merchant to that village's gatekeeper: on
// Talking Island the grocer Katerina (30004) spawns at (-84204,240403) and the
// gatekeeper Roxxy (30006) at (-84108,244604), 4202 apart, and a bot recalled to
// the grocer never hopped (#441).
func TestPlanHopFromVillageMerchant(t *testing.T) {
	due := at(2 * time.Minute)
	r := newRig(t, 50000)
	r.p.Town.Reach = botclient.TownPersona().Town.Reach
	r.moveTo(botclient.Point{X: town.X - 96, Y: -4201})
	r.th.hopAt = due
	if !r.th.PlanHop(due) || r.tr.Gatekeeper() != 0 {
		t.Fatalf("hop planned %v from gatekeeper %d, want one from gatekeeper 0 (reach %d)", r.tr.Active(), r.tr.Gatekeeper(), r.p.Town.Reach)
	}
}

// TestPlanHopRotating holds the hop of a rotating bot: it lands only where a
// spot of its level lies (hopFarms), and a farming spell takes none.
func TestPlanHopRotating(t *testing.T) {
	due := at(time.Hour)
	tests := []struct {
		name    string
		spotAt  int32
		farming bool
		wantHop bool
	}{
		{name: "a spot by the hop", spotAt: 95000, wantHop: true},
		{name: "no spot by the hop", spotAt: -500000},
		{name: "farming spell", spotAt: 95000, farming: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 5000)
			r.spotAt(tt.spotAt)
			r.th.farm, r.th.until = tt.farming, due.Add(time.Hour)
			r.th.hopAt = due
			if got := r.th.PlanHop(due); got != tt.wantHop {
				t.Fatalf("PlanHop = %v, want %v", got, tt.wantHop)
			}
			if !tt.wantHop && tt.farming && r.th.hopAt != due {
				t.Fatalf("hopAt %v moved in the farming spell", r.th.hopAt.Sub(t0))
			}
			if !tt.wantHop && !tt.farming && !r.th.hopAt.Equal(due.Add(time.Minute)) {
				t.Fatalf("hopAt %v, want a spell after the hop that found no town", r.th.hopAt.Sub(t0))
			}
		})
	}
}

// TestTown checks where idle drift goes (#567): a town bot with no farming spots
// drifts around the travel map's town nearest it, from the field as from inside
// the town; a rotating one does in its town spell and not in its farming spell;
// a bot of another persona and a town bot without a travel map drift around
// their anchor (no centre).
func TestTown(t *testing.T) {
	field := botclient.Point{X: 7000, Y: 2000}
	tests := []struct {
		name  string
		setup func(r *rig)
		from  botclient.Point
		want  botclient.Point
		ok    bool
	}{
		{name: "town bot in the field drifts to its town", from: field, want: town, ok: true},
		{name: "town bot in town drifts around it", from: botclient.Point{X: 3300, Y: 100}, want: town, ok: true},
		{name: "in its town spell", setup: func(r *rig) { r.spotAt(0) }, from: field, want: town, ok: true},
		{name: "in its farming spell", setup: func(r *rig) {
			r.spotAt(0)
			r.th.farm, r.th.until = true, at(time.Hour)
		}, from: field},
		{name: "no hops", setup: func(r *rig) { r.p.Town.HopMax = 0 }, from: field},
		{name: "no hops with spots", setup: func(r *rig) { r.p.Town.HopMax = 0; r.spotAt(0) }, from: field},
		{name: "StayMax 0 with spots", setup: func(r *rig) { r.p.Town.StayMax = 0; r.spotAt(0) }, from: field},
		{name: "feature off", setup: func(r *rig) { r.p.Features = 1 << botclient.FeatureGatekeeperTrip }, from: field},
		{name: "no travel map", setup: func(r *rig) { r.cfg.Travel = nil }, from: field},
		{name: "after a hop it is the landing town", from: botclient.Point{X: 95000}, want: far, ok: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 0)
			if tt.setup != nil {
				tt.setup(r)
			}
			got, ok := r.th.Town(tt.from)
			if ok != tt.ok || got != tt.want {
				t.Fatalf("Town(%+v) = %+v %v, want %+v %v", tt.from, got, ok, tt.want, tt.ok)
			}
		})
	}
}

// TestRotation walks a town bot through one rotation (#618): the first decision
// starts a town spell, the town spell over starts the farming spell, and the
// farming spell over in town starts the next town spell, which gives up the spot
// the bot holds and leaves the hop due to start over.
func TestRotation(t *testing.T) {
	const stay, farm = 10 * time.Minute, 30 * time.Minute
	r := newRig(t, 0)
	r.p.Town = rotaPolicy(stay, farm)
	r.spotAt(5000)
	start := at(time.Second)

	if !r.th.Rotate(start) || r.th.farm || r.th.until != start.Add(stay) {
		t.Fatalf("first decision: farm %v until %v, want the town spell until %v", r.th.farm, r.th.until, start.Add(stay))
	}
	if !r.th.TownSpell() || r.th.FarmSpell() || r.th.FarmOver(start) {
		t.Fatal("the town spell reads as a farming spell")
	}
	if r.th.Rotate(start.Add(stay-time.Second)) != true {
		t.Fatal("the town spell ended early")
	}

	farming := start.Add(stay)
	if r.th.Rotate(farming) || !r.th.farm || r.th.until != farming.Add(farm) {
		t.Fatalf("town spell over: farm %v until %v, want the farming spell until %v", r.th.farm, r.th.until, farming.Add(farm))
	}
	if r.th.TownSpell() || !r.th.FarmSpell() || r.th.FarmOver(farming) {
		t.Fatal("the farming spell reads as a town spell")
	}
	if _, err := r.sp.GoTo("s", farming); err != nil || r.reg.Held(0) != 1 {
		t.Fatalf("GoTo: %v, spot held %d, want one", err, r.reg.Held(0))
	}
	r.th.hopAt = farming

	over := farming.Add(farm)
	if !r.th.FarmOver(over) || !r.th.FarmOver(over.Add(time.Hour)) || r.th.FarmOver(over.Add(-time.Second)) {
		t.Fatal("the farming spell's end is not the supply trip's rotation cause")
	}
	// Over away from town: the bot stays in its farming spell with its spot.
	r.moveTo(botclient.Point{X: 40000})
	if r.th.Rotate(over) || !r.th.farm || r.reg.Held(0) != 1 {
		t.Fatalf("over in the field: farm %v spot held %d, want the farming spell kept", r.th.farm, r.reg.Held(0))
	}
	// Home: the next town spell, the spot released, the hop restarted.
	r.moveTo(town)
	land := over.Add(time.Minute)
	if !r.th.Rotate(land) || r.th.farm || r.th.until != land.Add(stay) {
		t.Fatalf("landed in town: farm %v until %v, want the next town spell until %v", r.th.farm, r.th.until, land.Add(stay))
	}
	if r.reg.Held(0) != 0 {
		t.Fatalf("spot held %d after the town spell started, want it given up", r.reg.Held(0))
	}
	if !r.th.hopAt.IsZero() {
		t.Fatalf("hopAt %v, want the idle spell to the hop to start over", r.th.hopAt.Sub(t0))
	}
}

// TestRotationSpellsHold: without a spot registry, with StayMax 0 or HopMax 0 the bot does not
// rotate, and Rotate advances nothing.
func TestRotationSpellsHold(t *testing.T) {
	now := at(time.Hour)
	tests := []struct {
		name    string
		setup   func(r *rig)
		rotates bool
	}{
		{name: "rotating", setup: func(r *rig) { r.spotAt(0) }, rotates: true},
		{name: "no spot registry", setup: func(r *rig) {}},
		{name: "HopMax 0", setup: func(r *rig) { r.spotAt(0); r.p.Town.HopMax = 0 }},
		{name: "StayMax 0", setup: func(r *rig) { r.spotAt(0); r.p.Town.StayMax = 0 }},
		{name: "a workshop rotates on its own", setup: func(r *rig) {
			r.spotAt(0)
			r.p.Features |= 1 << botclient.FeatureWorkshop
			r.p.Workshop.TownMax = time.Hour
		}},
		{name: "no travel map still rotates", setup: func(r *rig) { r.spotAt(0); r.cfg.Travel = nil }, rotates: true},
		{name: "feature off", setup: func(r *rig) { r.spotAt(0); r.p.Features = 1 << botclient.FeatureSpots }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 0)
			r.p.Town = rotaPolicy(10*time.Minute, 30*time.Minute)
			tt.setup(r)
			if got := r.th.rotates(); got != tt.rotates {
				t.Fatalf("rotates = %v, want %v", got, tt.rotates)
			}
			// The first decision of a rotating bot starts its town spell; no
			// other bot has a spell.
			got := r.th.Rotate(now)
			if got != tt.rotates || tt.rotates != (r.th.until == now.Add(10*time.Minute)) || !tt.rotates && !r.th.until.IsZero() {
				t.Fatalf("Rotate = %v until %v, want a town spell %v", got, r.th.until, tt.rotates)
			}
			if tt.rotates {
				return
			}
			if r.th.TownSpell() || r.th.FarmOver(now.Add(100*time.Hour)) {
				t.Fatal("a bot that does not rotate has a spell")
			}
		})
	}
}

// TestRotateFarmingSpellOverInTheField: the farming spell over away from town
// starts no town spell and never moves the rotation on.
func TestRotateFarmingSpellOverInTheField(t *testing.T) {
	now := at(time.Hour)
	r := newRig(t, 0)
	r.p.Town = rotaPolicy(10*time.Minute, 30*time.Minute)
	r.spotAt(0)
	r.moveTo(botclient.Point{X: 40000})
	r.th.farm, r.th.until = true, now.Add(-time.Minute)
	if r.th.Rotate(now) || !r.th.farm || r.th.until != now.Add(-time.Minute) {
		t.Fatalf("farm %v until %v, want the farming spell kept until the bot is in town", r.th.farm, r.th.until)
	}
}

// TestFarmNow: an order to a spot ends the town spell, or restarts a farming
// spell already over, and a farming spell under way goes on.
func TestFarmNow(t *testing.T) {
	const stay, farm = 10 * time.Minute, 30 * time.Minute
	now := at(time.Minute)
	tests := []struct {
		name      string
		farm      bool
		until     time.Time
		wantFarm  bool
		wantUntil time.Time
	}{
		{name: "town spell", until: now.Add(stay), wantFarm: true, wantUntil: now.Add(farm)},
		{name: "first decision not taken yet", wantFarm: true, wantUntil: now.Add(farm)},
		{name: "farming spell over", farm: true, until: now.Add(-time.Minute), wantFarm: true, wantUntil: now.Add(farm)},
		{name: "farming spell under way", farm: true, until: now.Add(time.Minute), wantFarm: true, wantUntil: now.Add(time.Minute)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 0)
			r.p.Town = rotaPolicy(stay, farm)
			r.spotAt(0)
			r.th.farm, r.th.until = tt.farm, tt.until
			r.th.FarmNow(now)
			if r.th.farm != tt.wantFarm || r.th.until != tt.wantUntil {
				t.Fatalf("farm %v until %v, want %v until %v", r.th.farm, r.th.until.Sub(t0), tt.wantFarm, tt.wantUntil.Sub(t0))
			}
			if r.th.FarmOver(now) {
				t.Fatal("farming spell over after the order")
			}
		})
	}
	// A bot that does not rotate has no spell to start.
	r := newRig(t, 0)
	r.th.FarmNow(now)
	if r.th.farm || !r.th.until.IsZero() {
		t.Fatal("a bot with no spot registry started a farming spell")
	}
}

// TestPureFacts holds the three facts the other packages read to no side effect:
// TownSpell, FarmSpell and FarmOver never advance the rotation, whatever its
// state, and Town and PlanHop leave it alone.
func TestPureFacts(t *testing.T) {
	r := newRig(t, 0)
	r.p.Town = rotaPolicy(time.Minute, time.Minute)
	r.spotAt(0)
	r.moveTo(town)
	now := at(time.Hour)
	for _, tt := range []struct {
		farm  bool
		until time.Time
	}{{false, time.Time{}}, {false, at(time.Minute)}, {true, at(time.Minute)}, {true, at(2 * time.Hour)}} {
		r.th.farm, r.th.until = tt.farm, tt.until
		r.th.hopAt = at(time.Second)
		r.th.TownSpell()
		r.th.FarmSpell()
		r.th.FarmOver(now)
		r.th.Town(town)
		if r.th.farm != tt.farm || r.th.until != tt.until || r.th.hopAt != at(time.Second) {
			t.Fatalf("a fact moved the rotation from %+v to farm %v until %v hopAt %v", tt, r.th.farm, r.th.until, r.th.hopAt)
		}
	}
}

// TestInTown holds the test of being in town: the town zone of a town of the
// map, else within StoreTownRadius of one.
func TestInTown(t *testing.T) {
	// The zone covers the home town's gatekeeper and reaches 6000 east of it,
	// past the circle (#974).
	zone := cuboid(t, 0, 8000, -500, 500)
	// A town zone with no gatekeeper in it: a bot inside it is in no town.
	empty := cuboid(t, -30000, -10000, -500, 500)
	tests := []struct {
		name  string
		zones []datapack.Zone
		at    botclient.Point
		want  bool
	}{
		{name: "at the gatekeeper", at: town, want: true},
		{name: "inside the circle", at: botclient.Point{X: 2000 + botclient.StoreTownRadius}, want: true},
		{name: "past the circle", at: botclient.Point{X: 2000 + botclient.StoreTownRadius + 1}},
		{name: "past the circle in the zone", zones: []datapack.Zone{zone}, at: botclient.Point{X: 7500}, want: true},
		{name: "past the circle outside the zone", zones: []datapack.Zone{zone}, at: botclient.Point{X: 7500, Y: 5000}},
		{name: "in a zone that holds no town", zones: []datapack.Zone{zone, empty}, at: botclient.Point{X: -20000}},
		{name: "by another town", at: botclient.Point{X: 95500 - 100}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, 0, tt.zones...)
			r.moveTo(tt.at)
			if got := r.th.inTown(t0); got != tt.want {
				t.Fatalf("inTown at %+v = %v, want %v", tt.at, got, tt.want)
			}
		})
	}
	r := newRig(t, 0)
	r.cfg.Travel = nil
	if r.th.inTown(t0) {
		t.Error("inTown with no travel map")
	}
}

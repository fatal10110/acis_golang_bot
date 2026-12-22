package spots

import (
	"context"
	"math"
	"runtime"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The value fixture's templates: a toad dropping ore (valueOreMob), one
// dropping gems (valueGemMob) and one spoiled for gems (valueSpoilMob), and its
// gem, priced 4,000 adena (a merchant pays 2,000).
const (
	valueOreMob         = toadNPC + 10
	valueGemMob         = toadNPC + 11
	valueSpoilMob       = toadNPC + 12
	valueOre      int32 = 1864
	valueGem      int32 = 1880
)

func dropsOf(kind datapack.DropKind, chance float64, item int32, drop float64, lo, hi int32) datapack.NPC {
	return datapack.NPC{Drops: []datapack.DropCategory{{Kind: kind, Chance: chance, Drops: []datapack.Drop{{ItemID: item, Min: lo, Max: hi, Chance: drop}}}}}
}

// valueSpots are three spots of five level 5 toads: the ore toads near, the
// spoiled gem toads and the gem dropping toads.
func valueSpots() []datapack.Spot {
	spot := func(name string, x int32, npc int32) datapack.Spot {
		s := tiToads27
		s.Maker, s.Center, s.MaximumNPCs = name, datapack.Point{X: x}, 6
		s.Mobs = []datapack.Mob{{NPCID: npc, Level: 5, Count: 5, Combat: giantToad}}
		s.Monsters = s.Mobs
		return s
	}
	return []datapack.Spot{spot("ore", 1000, valueOreMob), spot("spoil", 3000, valueSpoilMob), spot("gem", 5000, valueGemMob)}
}

// valueRig is a level 6 squire playing spots with no workshop: half the ore
// toads' kills drop one ore (75 adena sold, 37.5 a kill), half the gem toads'
// one gem (1,000 adena sold), and a spoiled toad gives three gems (6,000 adena
// sold).
func valueRig(t *testing.T) *rig {
	t.Helper()
	dp := &datapack.Datapack{
		NPCs: map[int32]datapack.NPC{
			valueOreMob:   dropsOf(datapack.DropKindDrop, 50, valueOre, 100, 1, 1),
			valueGemMob:   dropsOf(datapack.DropKindDrop, 50, valueGem, 100, 1, 1),
			valueSpoilMob: dropsOf(datapack.DropKindSpoil, 100, valueGem, 100, 3, 3),
		},
		Prices: map[int32]int32{valueOre: 150, valueGem: 4000},
	}
	return newRig(t, squire6, 0, dp, valueSpots()...)
}

func TestDropShare(t *testing.T) {
	for _, tt := range []struct {
		killer, mob int
		want        float64
	}{{10, 10, 1}, {15, 10, 1}, {16, 10, 0.82}, {20, 10, 0.1}, {40, 5, 0.1}} {
		if got := dropShare(tt.killer, tt.mob); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("dropShare(%d, %d) = %v, want %v", tt.killer, tt.mob, got, tt.want)
		}
	}
}

// TestSpotWorthCache checks a spot is priced once a level (#980): the cache is
// served while the share level holds and empties when it changes.
func TestSpotWorthCache(t *testing.T) {
	r := valueRig(t)
	s := r.spots()
	if n, drop := s.SpotWorth(2); drop != 1000 || n != 5 {
		t.Fatalf("gem spot worth %v of %v, want drop 1000 of 5", drop, n)
	}
	r.cfg.Travel.KillValues()[valueGemMob] = 0
	if _, drop := s.SpotWorth(2); drop != 1000 {
		t.Fatalf("cached gem spot worth %v, want 1000", drop)
	}
	r.w.Self.Level = 40
	if _, drop := s.SpotWorth(2); drop != 0 {
		t.Fatalf("gem spot worth %v at a new level, want the index again", drop)
	}
}

// TestHuntValue checks the spot value every farmer ranks the spots that fit by
// before the walk (#980): the adena an hour of a kill's DROP and CURRENCY
// worth, by HuntWeight, times the kills an hour; a spot priced at nothing is
// left out; the level 40 bot takes a tenth of the level 5 toads' drops.
func TestHuntValue(t *testing.T) {
	cands := []Cand{{I: 0}, {I: 1}, {I: 2}}
	for _, tt := range []struct {
		name   string
		weight float64
		level  int32
		// want is the value of spot 0 (ore), 1 (spoil), 2 (gem) as a multiple
		// of the gem spot's worth: ordered, absent ones 0.
		gemOverOre float64
	}{
		{"weight 1", 1, 6, 1000.0 / 37.5},
		{"weight 0 hunts nothing", 0, 6, 0},
		{"a level 40 bot takes a tenth", 1, 40, 1000.0 / 37.5},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := valueRig(t)
			r.p.Spots.HuntWeight = tt.weight
			r.w.Self.Level = tt.level
			vals := r.spots().HuntValues(cands, at(0))
			if tt.weight == 0 {
				if vals != nil {
					t.Fatalf("values %v with no weight, want none", vals)
				}
				return
			}
			if vals[1] != 0 {
				t.Errorf("the spoil spot is worth %v to a bot that does not spoil, want none", vals[1])
			}
			if got := vals[2] / vals[0]; math.Abs(got-tt.gemOverOre) > 1e-6 {
				t.Errorf("gem over ore = %v, want %v (values %v)", got, tt.gemOverOre, vals)
			}
		})
	}
}

// TestHuntWantsProject holds the project's drop-only ingredients as wanted
// items at their reference price by ProjectHuntWeight, which a hook supplies,
// and the want raising a spot's value above its sell price.
func TestHuntWantsProject(t *testing.T) {
	r := valueRig(t)
	r.p.Spots.ProjectHuntWeight = 2
	if got := r.spots().HuntWants(at(0)); got != nil {
		t.Fatalf("wants %v with no project", got)
	}
	r = valueRig(t)
	r.p.Spots.ProjectHuntWeight = 2
	r.hooks.ProjectHunt = func() map[int32]bool { return map[int32]bool{valueOre: true, 0: true} }
	got := r.spots().HuntWants(at(0))
	if len(got) != 1 || got[valueOre] != 300 {
		t.Fatalf("wants %v, want the ore at 150 by 2", got)
	}
	base := r.spots().HuntValue(0, nil)
	if v := r.spots().HuntValue(0, got); v <= base {
		t.Errorf("ore spot worth %v wanting the ore, want over %v", v, base)
	}
}

// TestHuntWantsDemand holds the scroll wants the market gives (Hooks.DemandWants)
// as none while the ledger holds no worth for them (the worth of a posted want is
// TestHuntWantsDemandWorth's).
func TestHuntWantsDemand(t *testing.T) {
	r := valueRig(t)
	r.hooks.DemandWants = func(time.Time) map[int32]int64 { return map[int32]int64{valueOre: 1} }
	if got := r.spots().HuntWants(at(0)); len(got) != 0 {
		t.Fatalf("wants %v with no ledger worth, want none", got)
	}
}

// TestSpoilKill holds the chance a Spoil cast lands and the casts a fight
// gives it.
func TestSpoilKill(t *testing.T) {
	if got := spoilLands(0, 0, 10, 10); got != 0.99 {
		t.Errorf("spoilLands at equal level = %v, want 0.99", got)
	}
	if got := spoilLands(10, 0, 10, 70); math.Abs(got-0.01) > 1e-9 {
		t.Errorf("spoilLands far above = %v, want 0.01", got)
	}
	c := spoilCast{magic: 10, reuse: 4 * time.Second}
	one, three := spoilKill(c, 10, 14, 1), spoilKill(c, 10, 14, 9)
	if three <= one {
		t.Errorf("spoilKill over 9 s = %v, want over a single cast's %v", three, one)
	}
	if got := spoilKill(spoilCast{magic: 10}, 10, 14, 100); got != spoilKill(c, 10, 14, 1) {
		t.Errorf("a skill with no reuse casts once: %v", got)
	}
}

// TestSpotItems holds the templates a spot's monsters drop and spoil, sorted.
func TestSpotItems(t *testing.T) {
	r := valueRig(t)
	s := r.spots()
	if d, sp := s.SpotItems(0); len(d) != 1 || d[0] != valueOre || len(sp) != 0 {
		t.Errorf("ore spot items %v %v", d, sp)
	}
	if d, sp := s.SpotItems(1); len(d) != 0 || len(sp) != 1 || sp[0] != valueGem {
		t.Errorf("spoil spot items %v %v", d, sp)
	}
	if d, sp := s.SpotItems(9); d != nil || sp != nil {
		t.Errorf("no spot 9: %v %v", d, sp)
	}
}

// TestHuntTargetsNoWorkshop: a bot that plays no workshop publishes none.
func TestHuntTargetsNoWorkshop(t *testing.T) {
	ids, spoils := valueRig(t).spots().HuntTargets(at(0))
	if ids != nil || spoils {
		t.Fatalf("targets %v %v for a bot that plays no workshop", ids, spoils)
	}
}

// runLedgerOnce builds reg's ledger once, as RunLedger's first tick does, on a
// clock whose timer never fires, and ends the goroutine.
func runLedgerOnce(t *testing.T, reg *botclient.StoreRegistry) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		reg.RunLedger(ctx, stillClock{})
	}()
	// The first build is before the first wait, so the ledger is there once
	// the goroutine is waiting; the cancel ends it, and done joins it.
	for reg.Ledger() == nil {
		runtime.Gosched()
	}
	cancel()
	<-done
}

// stillClock is a clock at t0 whose timers never fire.
type stillClock struct{}

func (stillClock) Now() time.Time                         { return t0 }
func (stillClock) NewTimer(time.Duration) botclient.Timer { return stillTimer{} }

type stillTimer struct{}

func (stillTimer) C() <-chan time.Time { return nil }
func (stillTimer) Stop()               {}
func (stillTimer) Reset(time.Duration) {}

// TestHuntWantsDemandWorth holds a demand want's worth: the ledger's hunt worth
// of the item, the price a buyer posted while units are outstanding, by
// DemandSettings.Weight, and the higher of it and any other want of the item.
func TestHuntWantsDemandWorth(t *testing.T) {
	r := valueRig(t)
	reg := botclient.NewStoreRegistry(nil, r.cfg.Travel, 1, 0)
	var piece botclient.WantPiece
	piece.SetItem(valueOre)
	piece.SetUnits(1)
	piece.SetPrice(7000)
	reg.SetWants(70, []botclient.WantPiece{piece})
	runLedgerOnce(t, reg)
	r.cfg.Market = reg
	r.hooks.DemandWants = func(time.Time) map[int32]int64 { return map[int32]int64{valueOre: 1} }
	weight := view.DemandSettings(r.cfg).Weight
	if weight <= 0 {
		t.Fatalf("demand weight %v, want some", weight)
	}
	if got, want := r.spots().HuntWants(at(0))[valueOre], 7000*weight; got != want {
		t.Fatalf("wanted ore worth %v, want the posted 7000 by the weight %v = %v", got, weight, want)
	}
	// An item the ledger holds no want of is worth nothing and not wanted.
	r.hooks.DemandWants = func(time.Time) map[int32]int64 { return map[int32]int64{valueGem: 1} }
	if _, ok := r.spots().HuntWants(at(0))[valueGem]; ok {
		t.Error("an item with no outstanding demand is wanted")
	}
}

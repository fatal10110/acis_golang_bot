package spots

// The replay skips without the server's datapack and a run's files; these hold the parts of it that
// read the run (#1501) on made-up lines.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

func TestReplayGapBand(t *testing.T) {
	for gap, want := range map[int]int{-3: bandOwn, 3: bandOwn, 4: bandNear, 7: bandNear, 8: bandFar, 14: bandFar, 15: bandDeep, 40: bandDeep} {
		if got := gapBand(60, 60-gap); got != want {
			t.Errorf("gap %d: band %s, want %s", gap, bandNames[got], bandNames[want])
		}
	}
}

// TestReplayStaysAndRows holds what the replay reads of outcomes.jsonl: every stay for the measured
// rows, the solo ones with the model's terms for the picks, a cut last line left out.
func TestReplayStaysAndRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "outcomes.jsonl")
	lines := strings.Join([]string{
		`{"spot":"deep","level":60,"party":1,"minutes":60,"deaths":2,"exp":100,"adena":10,"margin":3,"model_kill_seconds":1,"model_die_seconds":10,"brain":"new"}`,
		`{"spot":"deep","level":60,"party":1,"minutes":60,"deaths":4,"exp":300,"adena":30,"margin":3,"brain":"new"}`,
		`{"spot":"deep","level":60,"party":3,"minutes":30,"deaths":1,"brain":"new","margin":3,"model_kill_seconds":1,"model_die_seconds":10}`,
		`{"spot":"near","level":60,"party":1,"minutes":30,"deaths":5,"brain":"present","margin":3,"model_kill_seconds":1,"model_die_seconds":10}`,
		`{"spot":"elsewhere","level":60,"party":1,"minutes":30,"deaths":9,"brain":"new","margin":3,"model_kill_seconds":1,"model_die_seconds":10}`,
		`{"spot":"deep","level":60,"party":1,"minu`,
	}, "\n")
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	all := readAllStays(t, path)
	if len(all) != 5 {
		t.Fatalf("%d stays, want the 5 whole lines", len(all))
	}
	// The party stay and the one without the model's terms are no solo stay of the replay.
	solo := readStays(t, path)
	if len(solo) != 3 {
		t.Fatalf("%d solo stays with the model's terms, want 3", len(solo))
	}
	buckets := newRatioBuckets(solo) // die/kill 10: (2+5+9) deaths in 2 h
	sums := sumBands(all, buckets, map[string]int{"deep": 40, "near": 55})
	if len(sums) != 3 {
		t.Errorf("%d rows, want new solo and party at 15+ and present solo at 4-7", len(sums))
	}
	want := bandSum{stays: 2, hours: 2, deaths: 6, exp: 400, adena: 40, modelled: 1, predicted: 8, seenBy: 2}
	if got := sums[bandKey{"new", false, bandDeep}]; got == nil || *got != want {
		t.Errorf("new solo 15+: %+v, want %+v", got, want)
	}
	if got := sums[bandKey{"new", true, bandDeep}]; got == nil || got.stays != 1 || got.hours != 0.5 {
		t.Errorf("new party 15+: %+v, want one stay of half an hour", got)
	}
	if got := sums[bandKey{"present", false, bandNear}]; got == nil || got.deaths != 5 {
		t.Errorf("present solo 4-7: %+v, want its 5 deaths", got)
	}
}

func TestReplayLogDeaths(t *testing.T) {
	log := strings.Join([]string{
		`time=T level=INFO msg="bot starts" account=a preset=pvp brain=new`,
		`time=T level=INFO msg="bot starts" account=b preset=pvp brain=present`,
		`time=T level=INFO msg="bot: died" account=a entered_dead=false character=A char_level=60 class=1 spot=deep earning=false npc_of_spot=false`,
		`time=T level=INFO msg="bot: died" account=b entered_dead=false character=B char_level=60 class=1 spot=near earning=false`,
		`time=T level=INFO msg="bot: died" account=a entered_dead=true character=A char_level=60 class=1 spot=deep`,
		`time=T level=INFO msg="bot: died" account=a entered_dead=false character=A char_level=60 class=1 spot="" earning=false`,
		`time=T level=INFO msg="other" account=a entered_dead=false char_level=60 spot=deep`,
	}, "\n")
	got, err := logDeaths(strings.NewReader(log), map[string]int{"deep": 40, "near": 55})
	if err != nil {
		t.Fatal(err)
	}
	var want [2][bands]int
	want[0][bandNear], want[1][bandDeep] = 1, 1
	if got != want {
		t.Errorf("deaths %v, want %v", got, want)
	}
}

func TestReplayKillExpAndRoom(t *testing.T) {
	sp := datapack.Spot{Monsters: []datapack.Mob{{Count: 3, Exp: 100}, {Count: 1, Exp: 500}}, MaximumNPCs: 12}
	if got := killExp(&sp); got != 200 {
		t.Errorf("exp a kill %v, want 200", got)
	}
	if got := killExp(&datapack.Spot{}); got != 0 {
		t.Errorf("exp a kill of no monster %v, want 0", got)
	}
	if got, one := spotRoom(sp), spotRoom(datapack.Spot{MaximumNPCs: 2}); got != 4 || one != 1 {
		t.Errorf("room %d and %d, want 4 and 1", got, one)
	}
}

// TestReplayNearFunnel holds the steps from a level 14 squire's lower spots to those the demand near
// its level takes: a source under half its drops (level 5), one that gives them (level 8), and one
// whose neighbors the reading refuses.
func TestReplayNearFunnel(t *testing.T) {
	const want, npc = valueOre, valueSpoilMob
	spot := func(name string, x int32, level int, base datapack.Spot, mob int32) datapack.Spot {
		base.Maker, base.Center = name, datapack.Point{X: x}
		base.Monsters = []datapack.Mob{{NPCID: mob, Level: level, Count: 5, Combat: giantToad}}
		return base
	}
	spots := []datapack.Spot{
		spot("far-level", 100, 5, tiToads27, npc),
		spot("near-level", 200, 8, tiToads27, npc),
		spot("crowded", 300, 8, crowded(8), npc),
		spot("no-source", 400, 8, tiToads27, npc+1),
		spot("out-of-reach", 1000000, 8, tiToads27, npc),
	}
	dp := &datapack.Datapack{NPCs: map[int32]datapack.NPC{npc: dropsOf(datapack.DropKindDrop, 100, want, 100, 1, 1)}}
	r := newRig(t, squire14, 3, dp, spots...)
	r.hooks.ProjectHunt = func() map[int32]bool { return map[int32]bool{want: true} }
	for _, near := range []bool{false, true} {
		r.p.DemandNearLevel = near
		got := nearFunnel(r.spots(), r.cfg, spots, stay{Level: 14}, at(0))
		if want := [funnelSteps]float64{3, 2, 1}; got != want {
			t.Errorf("near %v: funnel %v, want %v", near, got, want)
		}
		if r.p.DemandNearLevel != near {
			t.Errorf("near %v: the funnel left the switch %v", near, r.p.DemandNearLevel)
		}
	}
}

// TestReplayTallyPool holds the demand spots a setting's picks had: those ranked, those taken, and
// the bots they hold.
func TestReplayTallyPool(t *testing.T) {
	spots := []datapack.Spot{{Maker: "a", MaximumNPCs: 6}, {Maker: "b", MaximumNPCs: 12}, {Maker: "c", MaximumNPCs: 30}}
	r := newRig(t, squire14, 0, nil, spots...)
	var tl tally
	tl.addPool(1, "demand", []Cand{{I: 0}, {I: 1}})
	tl.addPool(2, "lower", []Cand{{I: 0}, {I: 1}})
	tl.addPool(2, "lower", nil)
	tl.byPath = map[string][]float64{"lower": {1, 3}, "demand": {8}}
	got := tl.more(r.cfg.Spots)
	for _, want := range []string{
		"predicted deaths an hour by path: demand 8.00 (1), lower 2.00 (2)",
		"demand spots ranked a pick p50 2 (none for 1), 2 distinct with room for 6 bots, 1 taken with room for 4",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
}

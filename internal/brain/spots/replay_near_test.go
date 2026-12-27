package spots

// The replay's parts for the demand near the bot's level (#1501): what the run's stays and deaths
// measured by how far the spot's monsters are below the bot, the exp a kill is worth, and the demand
// spots the replay's picks had.

import (
	"bufio"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// replayRateXP is the home server's RateXp; its kill exp has no falloff for the level gap
// (KillLevelPenaltyFactor 1). The "exp a kill" line of logBands checks both against the run.
const replayRateXP = 10

// The bands of the level gap, the bot's level less the spot's highest monster. A spot of the first is
// of the bot's level (SpotPolicy.Above 3); the demand near the level (nearLevel) takes its lower spots
// from the second.
const (
	bandOwn  = iota // 3 or less
	bandNear        // 4 to 7
	bandFar         // 8 to 14
	bandDeep        // 15 or more
	bands
)

var bandNames = [bands]string{"own (<=3)", "4-7", "8-14", "15+"}

func gapBand(level, spotMax int) int {
	switch gap := level - spotMax; {
	case gap <= 3:
		return bandOwn
	case gap <= 7:
		return bandNear
	case gap <= 14:
		return bandFar
	}
	return bandDeep
}

// bandKey is a row of the measured rates: the brain, solo or in a party, and the gap band.
type bandKey struct {
	brain string
	party bool
	band  int
}

// bandSum is what the stays of a row add up to. predicted and deathsSeen are the deaths the buckets
// put on the stays with the model's terms, modelled hours of them, and the deaths those measured.
type bandSum struct {
	stays                       int
	hours, deaths, exp, adena   float64
	modelled, predicted, seenBy float64
}

// sumBands adds stays up by row; a stay at a spot the datapack lacks is left out.
func sumBands(stays []stay, buckets *ratioBuckets, maxLevel map[string]int) map[bandKey]*bandSum {
	out := make(map[bandKey]*bandSum)
	for _, s := range stays {
		top, ok := maxLevel[s.Spot]
		if !ok {
			continue
		}
		k := bandKey{s.Brain, s.Party > 1, gapBand(int(s.Level), top)}
		if out[k] == nil {
			out[k] = &bandSum{}
		}
		r, h := out[k], s.Minutes/60
		r.stays++
		r.hours += h
		r.deaths += float64(s.Deaths)
		r.exp += float64(s.Exp)
		r.adena += s.Adena
		if s.modelled() {
			r.modelled += h
			r.predicted += buckets.perHour(s.ratio()) * h
			r.seenBy += float64(s.Deaths)
		}
	}
	return out
}

func (r *bandSum) String() string {
	h, m := max(r.hours, 1e-9), max(r.modelled, 1e-9)
	return fmt.Sprintf("%5d stays %7.1f h %5.0f deaths, %5.2f deaths/h, %6.2fM exp/h, %5.2fM adena/h; on the %7.1f h with the model's terms %5.2f deaths/h measured, %5.2f predicted",
		r.stays, r.hours, r.deaths, r.deaths/h, r.exp/h/1e6, r.adena/h/1e6, r.modelled, r.seenBy/m, r.predicted/m)
}

func logBandSums(t *testing.T, sums map[bandKey]*bandSum) {
	t.Helper()
	keys := slices.SortedFunc(maps.Keys(sums), func(a, b bandKey) int {
		return strings.Compare(a.String(), b.String())
	})
	for _, k := range keys {
		t.Logf("  %s: %s", k, sums[k])
	}
}

func (k bandKey) String() string {
	who := "solo "
	if k.party {
		who = "party"
	}
	return fmt.Sprintf("%-7s %s %d %-9s", k.brain, who, k.band, bandNames[k.band])
}

func maxLevels(spots []datapack.Spot) map[string]int {
	out := make(map[string]int, len(spots))
	for i := range spots {
		out[spots[i].Maker] = spots[i].MaxLevel
	}
	return out
}

// killExp is the exp a kill at sp is worth before the server's rate: its monsters' by their spawn
// totals.
func killExp(sp *datapack.Spot) float64 {
	var n, exp float64
	for _, mob := range sp.Monsters {
		n += float64(mob.Count)
		exp += float64(mob.Count) * mob.Exp
	}
	if n == 0 {
		return 0
	}
	return exp / n
}

// logBands logs what the run of dir measured by row (every stay), the exp a kill gave over the
// datapack's by band (solo stays of 5 kills or more), and the deaths its log holds by band against
// those inside stays, when dir has the log (ui.log.final).
func logBands(t *testing.T, dir string, buckets *ratioBuckets, spots []datapack.Spot) {
	t.Helper()
	top := maxLevels(spots)
	stays := readAllStays(t, filepath.Join(dir, "outcomes.jsonl"))
	t.Logf("measured, every stay of the run by brain, solo or party and the gap of the spot's highest monster under the bot:")
	logBandSums(t, sumBands(stays, buckets, top))

	perKill := make(map[string]float64, len(spots))
	for i := range spots {
		perKill[spots[i].Maker] = killExp(&spots[i])
	}
	var rates [bands][]float64
	var inStays [2][bands]int
	for _, s := range stays {
		highest, ok := top[s.Spot]
		if !ok {
			continue
		}
		b := gapBand(int(s.Level), highest)
		inStays[brainIndex(s.Brain)][b] += s.Deaths
		if e := perKill[s.Spot]; s.Party <= 1 && s.Kills >= 5 && e > 0 {
			rates[b] = append(rates[b], float64(s.Exp)/float64(s.Kills)/e)
		}
	}
	for b := range bands {
		t.Logf("  exp a kill recorded over the datapack's, %-9s: p50 %.1f over %d solo stays", bandNames[b], quantile(rates[b], .5), len(rates[b]))
	}

	f, err := os.Open(filepath.Join(dir, "ui.log.final"))
	if err != nil {
		t.Logf("no log to count the deaths outside stays: %v", err)
		return
	}
	defer f.Close()
	inLog, err := logDeaths(f, top)
	if err != nil {
		t.Fatal(err)
	}
	for i, brain := range []string{"present", "new"} {
		for b := range bands {
			t.Logf("  deaths in the log at a spot (not dead on entry), %-7s %-9s: %5d, inside stays %5d", brain, bandNames[b], inLog[i][b], inStays[i][b])
		}
	}
}

// brainIndex is 0 for the present brain, "" among them, and 1 for the new one.
func brainIndex(brain string) int {
	if brain == "new" {
		return 1
	}
	return 0
}

// logDeaths counts the `bot: died` lines of a run's log that name a spot and are no entry death, by
// brain (brainIndex, from the account's `bot starts`) and gap band of the spot under the bot.
func logDeaths(r io.Reader, maxLevel map[string]int) (out [2][bands]int, err error) {
	brain := make(map[string]string)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.Contains(line, `msg="bot starts"`):
			brain[logValue(line, "account")] = logValue(line, "brain")
		case strings.Contains(line, `msg="bot: died"`) && logValue(line, "entered_dead") == "false":
			top, ok := maxLevel[logValue(line, "spot")]
			level, lerr := strconv.Atoi(logValue(line, "char_level"))
			if ok && lerr == nil {
				out[brainIndex(brain[logValue(line, "account")])][gapBand(level, top)]++
			}
		}
	}
	return out, sc.Err()
}

// logValue is the unquoted value of key in a slog text line, "" without it. The keys read here
// come before any quoted value of their lines that could hold one.
func logValue(line, key string) string {
	_, v, ok := strings.Cut(line, " "+key+"=")
	if !ok {
		return ""
	}
	v, _, _ = strings.Cut(v, " ")
	return v
}

// The steps from the lower spots that fit a bot to those the demand near its level takes.
const (
	funnelSource = iota // hold a source of a want, whatever its level (near-level off)
	funnelShare         // of them, with a source that gives at least half its drops
	funnelRead          // of them, passing the near-level reading of the pack: near-level on
	funnelSteps
)

var funnelNames = [funnelSteps]string{
	"with a source of a want (near-level off)", "of them giving half the drops", "of them passing the pack reading (near-level on)",
}

// nearFunnel counts the lower demand spots of a bot standing where stay b was, step by step. The
// replay's wants must be set; it leaves the persona's near-level as it was.
func nearFunnel(s *Spots, cfg *botclient.BrainConfig, spots []datapack.Spot, b stay, now time.Time) (out [funnelSteps]float64) {
	was := cfg.Persona.DemandNearLevel
	defer func() { cfg.Persona.DemandNearLevel = was }()
	level := int(b.Level)
	far := float64(max(s.p.Spots.MaxTravel, s.p.Spots.Wander))
	for i := range spots {
		sp := &spots[i]
		if math.Hypot(float64(sp.Center.X-b.X), float64(sp.Center.Y-b.Y)) > far || sp.MaxLevel > level+s.p.Spots.Above || !s.lowerFits(sp, now) {
			continue
		}
		cfg.Persona.DemandNearLevel = false
		if !s.demandSource(sp) {
			continue
		}
		out[funnelSource]++
		cfg.Persona.DemandNearLevel = true
		if !s.demandSource(sp) {
			continue
		}
		out[funnelShare]++
		if s.readFits(sp, now) {
			out[funnelRead]++
		}
	}
	return out
}

func logFunnel(t *testing.T, funnels [][funnelSteps]float64) {
	t.Helper()
	for step, name := range funnelNames {
		var x []float64
		none := 0
		for _, f := range funnels {
			x = append(x, f[step])
			if f[step] == 0 {
				none++
			}
		}
		t.Logf("lower demand spots %-48s: a bot has p50 %.0f, p90 %.0f; %d of %d bots have none", name, quantile(x, .5), quantile(x, .9), none, len(x))
	}
}

// logCheck logs how far the deaths the buckets (of BOT_THIN_RUN) put on the stays of the run of dir
// are from the deaths that run measured: the model on stays it was not fitted to.
func logCheck(t *testing.T, dir string, buckets *ratioBuckets, spots []datapack.Spot) {
	t.Helper()
	stays := readAllStays(t, filepath.Join(dir, "outcomes.jsonl"))
	t.Logf("check on another run, %s: the deaths predicted by this run's die/kill buckets:", filepath.Base(dir))
	logBandSums(t, sumBands(stays, buckets, maxLevels(spots)))
	solo := readStays(t, filepath.Join(dir, "outcomes.jsonl"))
	for _, b := range []string{"present", "new"} {
		t.Logf("  solo with the model's terms, %-7s %s", b, summary(recorded(solo, b), buckets, spots))
	}
}

// addPool notes the demand spots a pick ranked and the one it took.
func (r *tally) addPool(i int, path string, low []Cand) {
	if r.cands == nil {
		r.cands, r.picked = make(map[int]bool), make(map[int]bool)
	}
	r.pool = append(r.pool, float64(len(low)))
	for _, c := range low {
		r.cands[c.I] = true
	}
	if path == "demand" {
		r.picked[i] = true
	}
}

// more is the tally's second line: exp, predicted deaths by path, and the demand spots and their
// room (spotRoom).
func (r *tally) more(reg *botclient.SpotRegistry) string {
	none := 0
	for _, n := range r.pool {
		if n == 0 {
			none++
		}
	}
	room := func(set map[int]bool) (n int) {
		for i := range set {
			n += spotRoom(reg.Spots()[i])
		}
		return n
	}
	var by []string
	for _, path := range slices.Sorted(maps.Keys(r.byPath)) {
		by = append(by, fmt.Sprintf("%s %.2f (%d)", path, mean(r.byPath[path]), len(r.byPath[path])))
	}
	return fmt.Sprintf("exp an hour %.1fM, net of deaths %.1fM; predicted deaths an hour by path: %s; demand spots ranked a pick p50 %.0f (none for %d), %d distinct with room for %d bots, %d taken with room for %d",
		mean(r.expModel)/1e6, mean(r.expNet)/1e6, strings.Join(by, ", "), quantile(r.pool, .5), none,
		len(r.cands), room(r.cands), len(r.picked), room(r.picked))
}

// spotRoom is the bots a spot takes at the server's SpawnMultiplier 1 (the registry's cap).
func spotRoom(sp datapack.Spot) int { return max(1, int(math.Round(float64(sp.MaximumNPCs)))/3) }

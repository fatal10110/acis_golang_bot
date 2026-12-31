package spots

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestReplayThinSpots is the replay of #1572: the new brain's spot pick over bots of a run, one
// setting changed at a time (item rate 1 or 100, currency rate 1 or 1000, near-level on or off; the
// home runs play item 100, currency 1) and
// the rules of the pick (payPrice: the price of a death, 0, 5, 10 and 15 minutes, and of the time
// between kills, 0 and 40 s). For each
// it logs the shares of the paths of the pick (own level, demand lower, claimLower), the model's
// die/kill of the chosen spot (median and quartiles), the level gap to its highest monster, the
// deaths an hour the recipe night's stays put at that ratio (predicted) and the adena an hour its
// kills are worth, before the deaths and after, and the same for exp (at the server's rate, with no
// falloff for the level gap, as the server is set). It logs the predicted deaths by path, the demand
// spots and the bots they can hold, and the run's measured deaths, exp and adena by how far the
// spot's monsters are below the bot (logBands). It logs aggregates only, no name and no account.
//
// What it stands in for, and what it leaves out:
//   - The bots are the run's solo stays (outcomes.jsonl, party 1, not beside, not earning, with the
//     model's terms): the stay's class, level, role and place (its spot's centre). bots-final.json
//     says no gear, potions, P. Atk, P. Def, accuracy or attack speed, so the stats are the class
//     template's at the level in the grade-typical gear (TravelMap.RefFighter), and the spots'
//     monsters are the datapack's. The model's terms at the stay's spot are compared with the
//     recorded ones (the log's "calibration" line).
//   - The walk is the straight line: no navigation, so no unreachable spot; the spot registry's caps are
//     not replayed (every spot has room); the fleet bar, the death breaker and the pack a death taught
//     are empty.
//   - The demand is the run's items with a source (demand-final.json) as the open project's drop-only
//     ingredients (Hooks.ProjectHunt: the reference price by 2), not the ledger's hunt worth, and the
//     lower spots holding a source of one and passing the pack reading, as market's DemandCands takes
//     them (the near-level share when the setting is on; the drops of a spoiling bot are left out).
//   - The pick is claimSpot's order: the spots of the level and the demand spots ranked together
//     (claimOrderWants), else claimLower's order; no trip, starter or earning mode.
//
// Predicted deaths an hour are the measured deaths an hour of the run's solo stays by die/kill
// bucket (ratioBuckets), both halves; so they agree with the run's own stays taken together by
// construction, and only another run's stays (BOT_THIN_CHECK, comma-separated run directories) test
// them. It skips without BOT_DATAPACK_XML (the server's
// aCis_datapack/data/xml) and BOT_THIN_RUN (the run's directory).
//
//	BOT_DATAPACK_XML=... BOT_THIN_RUN=/mnt/e/acis-bots/logs/run-59b103b-recipe-night go test ./internal/brain/spots -run TestReplayThinSpots -v
func TestReplayThinSpots(t *testing.T) {
	xml, run := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_THIN_RUN")
	if xml == "" || run == "" {
		t.Skip("BOT_DATAPACK_XML or BOT_THIN_RUN not set")
	}
	dp, err := datapack.Load(xml)
	if err != nil {
		t.Fatal(err)
	}
	tm := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	stays := readStays(t, filepath.Join(run, "outcomes.jsonl"))
	buckets := newRatioBuckets(stays)
	real := newRealized(stays)
	t.Logf("run: %d solo stays with the model's terms (present %d, new %d); predicted deaths an hour by die/kill: %s",
		len(stays), countBrain(stays, "present"), countBrain(stays, "new"), buckets)
	spotList := dp.Spots()
	for _, b := range []string{"present", "new"} {
		t.Logf("recorded %-7s %s", b, summary(recorded(stays, b), buckets, spotList))
	}
	logBands(t, run, buckets, spotList)
	for _, other := range strings.Split(os.Getenv("BOT_THIN_CHECK"), ",") {
		if other != "" {
			logCheck(t, other, buckets, spotList)
		}
	}
	wants := readWants(t, filepath.Join(run, "demand-final.json"))

	const perHalf = 150
	bots := append(sample(stays, "present", perHalf), sample(stays, "new", perHalf)...)
	spots := dp.Spots()
	reg := botclient.NewSpotRegistry(spots, 1)
	type setting struct {
		name   string
		rate   botclient.DropRates
		near   bool
		demand bool
	}
	run1 := botclient.DropRates{Item: 100, Spoil: 1, Currency: 1000}
	// A plain pick (no want: near-level has nothing to rank), then one with the run's wants.
	settings := []setting{
		{"plain: item 100, currency 1000", run1, true, false},
		{"plain: item 1", botclient.DropRates{Item: 1, Spoil: 1, Currency: 1000}, true, false},
		{"plain: currency 1", botclient.DropRates{Item: 100, Spoil: 1, Currency: 1}, true, false},
		{"plain: item 1, currency 1", botclient.DropRates{Item: 1, Spoil: 1, Currency: 1}, true, false},
		{"demand: item 100, currency 1000, near-level on", run1, true, true},
		{"demand: near-level off", run1, false, true},
		{"demand: item 1, near-level on", botclient.DropRates{Item: 1, Spoil: 1, Currency: 1000}, true, true},
		{"demand: currency 1, near-level on", botclient.DropRates{Item: 100, Spoil: 1, Currency: 1}, true, true},
		{"demand: currency 1, near-level off", botclient.DropRates{Item: 100, Spoil: 1, Currency: 1}, false, true},
	}
	// The rule the pick runs by: the price of a death and of the time between kills (payPrice) and
	// whether claimLower ranks by worth. "as was" is the pick before #1572; "by worth, no price" is the
	// order of the worth alone, apart from the two prices.
	type rule struct {
		name      string
		price     payPrice
		byWorth   bool
		everySett bool
	}
	rules := []rule{
		{"as was", payPrice{}, false, true},
		{"by worth, no price", payPrice{}, true, false},
		{"by worth, 40 s between kills", payPrice{gap: 40}, true, false},
		{"death 300 s, no gap", payPrice{death: 300}, true, false},
		{"death 600 s, no gap", payPrice{death: 600}, true, false},
		{"death 300 s, 40 s between kills", payPrice{death: 300, gap: 40}, true, false},
		{"death 600 s, 40 s between kills", payPrice{death: 600, gap: 40}, true, false},
		{"death 900 s, 40 s between kills", payPrice{death: 900, gap: 40}, true, true},
		{"with the escorts' price too (chosen)", payPrice{death: 900, gap: 40, escorted: deathsAtRatioOneEscorted}, true, true},
	}
	type key struct {
		set  int
		rule int
		half string
	}
	res := make(map[key]*tally)
	var calib []calibration
	var funnels [][funnelSteps]float64
	for _, b := range bots {
		s, cfg, w, held := replayBot(b, tm, reg)
		now := t0
		opened := s.openFights(now)
		if c, ok := calibrate(s, b, spots, now); ok {
			calib = append(calib, c)
		}
		held.wants = wants
		funnels = append(funnels, nearFunnel(s, spots, b, now))
		for si, st := range settings {
			reg.SetDropRates(st.rate)
			cfg.Persona.DemandNearLevel = st.near
			held.wants = nil
			if st.demand {
				held.wants = wants
			}
			for ri, rl := range rules {
				if si > 0 && !rl.everySett {
					continue
				}
				s.price = rl.price
				pickAt, path, low := replayPick(s, spots, b, now, !rl.byWorth, 0)
				k := key{si, ri, b.Brain}
				if res[k] == nil {
					res[k] = &tally{}
				}
				res[k].add(s, spots, pickAt, path, b, st.rate, buckets, real, now)
				res[k].addPool(pickAt, path, low)
			}
		}
		s.price = defaultPrice
		s.closeFights(opened)
		_ = w
	}
	reg.SetDropRates(botclient.DefaultDropRates())
	logCalibration(t, calib)
	logFunnel(t, funnels)
	for si, st := range settings {
		for ri, rl := range rules {
			if si > 0 && !rl.everySett {
				continue
			}
			for _, half := range []string{"present", "new"} {
				if r := res[key{si, ri, half}]; r != nil {
					t.Logf("%-44s %-42s %-7s: %s", st.name, rl.name, half, r.String())
					if rl.everySett {
						t.Logf("%-44s %-42s %-7s: %s", st.name, rl.name, half, r.more(reg))
					}
				}
			}
		}
	}
	if len(res) == 0 {
		t.Fatal("the replay picked nothing")
	}
}

// stay is one line of outcomes.jsonl.
type stay struct {
	Start     time.Time `json:"start"`
	Spot      string    `json:"spot"`
	X         int32     `json:"x"`
	Y         int32     `json:"y"`
	Class     int32     `json:"class"`
	Level     int32     `json:"level"`
	Role      string    `json:"role"`
	Margin    float64   `json:"margin"`
	Party     int       `json:"party"`
	Minutes   float64   `json:"minutes"`
	Deaths    int       `json:"deaths"`
	Kills     int       `json:"kills"`
	Adena     float64   `json:"adena"`
	Exp       float64   `json:"exp"`
	Beside    bool      `json:"beside"`
	Earning   bool      `json:"earning"`
	Lower     bool      `json:"lower"`
	Brain     string    `json:"brain"`
	ModelKill float64   `json:"model_kill_seconds"`
	ModelDie  float64   `json:"model_die_seconds"`
}

func (s stay) ratio() float64 { return s.ModelDie / s.ModelKill }

func readStays(t *testing.T, path string) []stay {
	t.Helper()
	out := slices.DeleteFunc(readAllStays(t, path), func(r stay) bool {
		return !(r.Party <= 1 && !r.Beside && !r.Earning && r.modelled() && r.Margin > 0)
	})
	if len(out) == 0 {
		t.Fatalf("no solo stay with the model's terms in %s", path)
	}
	return out
}

// modelled reports whether the stay has time at its spot and the model's terms.
func (s stay) modelled() bool { return s.ModelKill > 0 && s.ModelDie > 0 && s.Minutes > 0 }

// readAllStays are the lines of outcomes.jsonl; a line that does not parse (the last of a copy taken
// while the run writes it) is left out.
func readAllStays(t *testing.T, path string) []stay {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []stay
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var r stay
		if json.Unmarshal(sc.Bytes(), &r) != nil {
			continue
		}
		out = append(out, r)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func countBrain(stays []stay, b string) int {
	n := 0
	for _, s := range stays {
		if s.Brain == b {
			n++
		}
	}
	return n
}

func recorded(stays []stay, b string) []stay {
	return slices.DeleteFunc(slices.Clone(stays), func(s stay) bool { return s.Brain != b })
}

// sample is n stays of brain b, evenly spaced through the run's.
func sample(stays []stay, b string, n int) []stay {
	all := recorded(stays, b)
	if len(all) <= n {
		return all
	}
	out := make([]stay, 0, n)
	for i := range n {
		out = append(out, all[i*len(all)/n])
	}
	return out
}

// readWants are the items the run's demand holds with a monster source.
func readWants(t *testing.T, path string) map[int32]bool {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Top []struct {
			ID       int32   `json:"id"`
			Source   string  `json:"source"`
			Monsters []int32 `json:"monsters"`
		} `json:"top"`
	}
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	out := make(map[int32]bool)
	for _, it := range d.Top {
		if it.Source != "none" && len(it.Monsters) > 0 {
			out[it.ID] = true
		}
	}
	return out
}

// ratioBuckets are the run's measured deaths an hour by die/kill: edges ascending, hours and deaths
// by bucket, from every solo stay of both halves.
type ratioBuckets struct {
	edges         []float64
	hours, deaths []float64
}

func newRatioBuckets(stays []stay) *ratioBuckets {
	b := &ratioBuckets{edges: []float64{0, 2, 2.5, 3, 4, 5, 6, 8, 12, 20, 50, math.Inf(1)}}
	b.hours, b.deaths = make([]float64, len(b.edges)), make([]float64, len(b.edges))
	for _, s := range stays {
		i := b.index(s.ratio())
		b.hours[i] += s.Minutes / 60
		b.deaths[i] += float64(s.Deaths)
	}
	return b
}

func (b *ratioBuckets) index(ratio float64) int {
	i, _ := slices.BinarySearchFunc(b.edges[1:], ratio, func(e, r float64) int {
		switch {
		case e <= r:
			return -1
		default:
			return 1
		}
	})
	return i
}

// perHour is the deaths an hour of the stays at ratio.
func (b *ratioBuckets) perHour(ratio float64) float64 {
	i := b.index(ratio)
	if b.hours[i] == 0 {
		return 0
	}
	return b.deaths[i] / b.hours[i]
}

func (b *ratioBuckets) String() string {
	var sb strings.Builder
	for i := range b.hours {
		hi := "inf"
		if i+1 < len(b.edges) {
			hi = fmt.Sprint(b.edges[i+1])
		}
		fmt.Fprintf(&sb, "[%v,%s) %.2f/h (%.0f h); ", b.edges[i], hi, b.perHour(b.edges[i]), b.hours[i])
	}
	return sb.String()
}

// summary is the recorded stays' aggregate on the replay's terms.
func summary(stays []stay, b *ratioBuckets, spots []datapack.Spot) string {
	var ratios, gaps []float64
	level := make(map[string]int, len(spots))
	for i := range spots {
		level[spots[i].Maker] = spots[i].MaxLevel
	}
	var hours, deaths, predicted float64
	for _, s := range stays {
		ratios = append(ratios, s.ratio())
		if l, ok := level[s.Spot]; ok {
			gaps = append(gaps, float64(s.Level)-float64(l))
		}
		hours += s.Minutes / 60
		deaths += float64(s.Deaths)
		predicted += b.perHour(s.ratio()) * s.Minutes / 60
	}
	return fmt.Sprintf("%d stays, %.0f h, die/kill p25 %.1f p50 %.1f p75 %.1f, level gap p50 %.0f, deaths an hour: measured %.2f, predicted %.2f",
		len(stays), hours, quantile(ratios, .25), quantile(ratios, .5), quantile(ratios, .75), quantile(gaps, .5), deaths/hours, predicted/hours)
}

func quantile(x []float64, q float64) float64 {
	if len(x) == 0 {
		return math.NaN()
	}
	y := slices.Sorted(slices.Values(x))
	return y[min(int(q*float64(len(y))), len(y)-1)]
}

// replayBot is the Spots of a bot of stay b: its class and level on the class template's stats.
func replayBot(b stay, tm *botclient.TravelMap, reg *botclient.SpotRegistry) (*Spots, *botclient.BrainConfig, *botclient.World, *replayWants) {
	p := botclient.DefaultPersona()
	p.IdleChance = 0
	p.Role = botclient.RoleDamage
	if b.Role == "support" {
		p.Role = botclient.RoleSupport
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, t0)
	self := &w.Self
	self.ClassID, self.Level = b.Class, b.Level
	row, _ := charmodel.ClassRow(b.Class, false)
	fighter, _ := tm.RefFighter(b.Class, row.Shoots(), int(b.Level))
	prof := fighter.Profile
	self.MaxHP, self.HP = int32(prof.MaxHP), int32(prof.MaxHP)
	self.PAtk, self.PDef, self.Evasion, self.Accuracy, self.PAtkSpd = int32(prof.PAtk), int32(prof.PDef), int32(prof.Evasion), int32(prof.Accuracy), int32(prof.PAtkSpd)
	cfg := &botclient.BrainConfig{Persona: p, Spots: reg, Travel: tm}
	var build kit.BuildCache
	held := &replayWants{}
	s := New(Deps{
		World: w, Persona: &cfg.Persona, Cfg: cfg, Clock: fakeClock{},
		Hooks: Hooks{Profile: func() charmodel.Profile { return prof }, ProjectHunt: func() map[int32]bool { return held.wants }},
		Build: func() facts.Build { return build.Get(self.ClassID, self.Level, &cfg.Persona, cfg) },
	})
	return s, cfg, w, held
}

// replayWants are the wants the bot hunts in the setting being replayed.
type replayWants struct{ wants map[int32]bool }

// calibration is the replay's model terms at a stay's own spot against the stay's.
type calibration struct{ margin, kill, die, rkill, rdie float64 }

func calibrate(s *Spots, b stay, spots []datapack.Spot, now time.Time) (calibration, bool) {
	for i := range spots {
		if spots[i].Maker != b.Spot {
			continue
		}
		margin, kill, die, ok := s.packOdds(&spots[i], now)
		if !ok {
			return calibration{}, false
		}
		return calibration{margin, kill, die, b.ModelKill, b.ModelDie}, true
	}
	return calibration{}, false
}

func logCalibration(t *testing.T, cs []calibration) {
	var kill, die, ratio []float64
	same := 0
	for _, c := range cs {
		if c.margin == 0 {
			continue
		}
		kill = append(kill, c.kill/c.rkill)
		die = append(die, c.die/c.rdie)
		ratio = append(ratio, (c.die/c.kill)/(c.rdie/c.rkill))
		if math.Abs(c.kill/c.rkill-1) < .2 && math.Abs(c.die/c.rdie-1) < .2 {
			same++
		}
	}
	t.Logf("calibration, the replay's stand-in stats over the stay's own spot (%d of the bots): kill seconds replay/recorded p25 %.2f p50 %.2f p75 %.2f; die seconds p25 %.2f p50 %.2f p75 %.2f; die/kill p25 %.2f p50 %.2f p75 %.2f; both within 20 %%: %d",
		len(kill), quantile(kill, .25), quantile(kill, .5), quantile(kill, .75), quantile(die, .25), quantile(die, .5), quantile(die, .75),
		quantile(ratio, .25), quantile(ratio, .5), quantile(ratio, .75), same)
}

// replayPick is claimSpot's choice of a solo bot standing where the stay was: the spots of its level
// and the demand spots ranked together, else claimLower's order. With kills above 0, not the bot's
// rule, a demand spot also leaves the bot kills kills (lastsKills). It returns the spot and the path,
// "own", "demand", "lower" or "none", and the demand spots it ranked (none for a bot with no want).
func replayPick(s *Spots, spots []datapack.Spot, b stay, now time.Time, asWas bool, kills float64) (int, string, []Cand) {
	level := int(b.Level)
	far := float64(max(s.p.Spots.MaxTravel, s.p.Spots.Wander))
	var own, low, lower []Cand
	for i := range spots {
		sp := &spots[i]
		line := math.Hypot(float64(sp.Center.X-b.X), float64(sp.Center.Y-b.Y))
		if line > far || sp.MaxLevel > level+s.p.Spots.Above {
			continue
		}
		c := Cand{I: i, D: line, Line: line}
		switch {
		case s.spotFitsBand(sp, level, level, now):
			own = append(own, c)
		case s.lowerFits(sp, now):
			lower = append(lower, c)
			if s.demandSource(sp) && s.readFits(sp, now) && s.lastsKills(sp, kills, now) {
				low = append(low, c)
			}
		}
	}
	all := slices.Concat(own, low)
	if !asWas && s.allThin(all, now) && len(lower) > 0 {
		// claimSpot's thin branch: a lower spot that pays, else the thin spot as it was.
		if hunt := s.lowerWorth(lower, now); slices.ContainsFunc(lower, func(c Cand) bool { return hunt[c.I] > 0 }) {
			lower = slices.DeleteFunc(lower, func(c Cand) bool { return hunt[c.I] <= 0 })
			s.sortLower(lower, func(int) int { return 0 }, hunt)
			return lower[0].I, "lower", low
		}
	}
	if len(all) > 0 {
		order, _ := s.claimOrderWants(all, s.wantSpots(low), now)
		i := claimFirst(s, order)
		if slices.ContainsFunc(low, func(c Cand) bool { return c.I == i }) {
			return i, "demand", low
		}
		return i, "own", low
	}
	if len(lower) == 0 {
		return 0, "none", low
	}
	// As it was (no price on a death): the highest monsters first, which a pick that ranks by worth
	// (lowerWorth) does at no price only when nothing has any.
	var hunt map[int]float64
	if !asWas {
		hunt = s.lowerWorth(lower, now)
	}
	s.sortLower(lower, func(int) int { return 0 }, hunt)
	order := make([]int, len(lower))
	for k, c := range lower {
		order[k] = c.I
	}
	return claimFirst(s, order), "lower", low
}

// claimFirst is the spot of order a claim of one takes (ClaimN: a spot no bot holds first, else one
// with room under its cap), given back at once; the first of order when every one is full. A replay
// that sets no holder gets the first of order.
func claimFirst(s *Spots, order []int) int {
	r := s.registry()
	i, ok := r.ClaimN(order, 1)
	if !ok {
		return order[0]
	}
	r.ReleaseN(i, 1)
	return i
}

// lastsKills reports whether the pack's mean reading at sp leaves the bot kills kills; true with no
// margin or nothing to judge by. It is the replay's floor (TestReplayDemandKills), not the bot's rule.
func (s *Spots) lastsKills(sp *datapack.Spot, kills float64, now time.Time) bool {
	_, kill, die, ok := s.packOdds(sp, now)
	return !ok || die >= kills*kill
}

// demandSource is market's wantSources for the replay's wants (ProjectHunt): sp has a monster that drops
// one.
func (s *Spots) demandSource(sp *datapack.Spot) bool {
	wants := s.hooks.ProjectHunt()
	for _, mob := range sp.Monsters {
		for _, d := range s.travel().Drops()[mob.NPCID] {
			if wants[d.Item()] && !d.Spoil() {
				return true
			}
		}
	}
	return false
}

// tally is the aggregate of the picks of one setting and rule; before is the adena an hour at the default
// time between kills and net that less the deaths at the default price, whatever the rule the pick ran
// by: the one yardstick.
type tally struct {
	n                                  int
	paths                              map[string]int
	ratio, gap, predicted, before, net []float64
	// seen are the picks the run's stays tell the yield of (realized), their hours, adena, exp and deaths.
	seen                      int
	hours, adena, exp, deaths float64
	// expModel and expNet are before and net for exp.
	expModel, expNet []float64
	// byPath are predicted by path.
	byPath map[string][]float64
	// pool are the demand spots each pick ranked, cands every one of them, picked those a pick took.
	pool          []float64
	cands, picked map[int]bool
}

func (r *tally) add(s *Spots, spots []datapack.Spot, i int, path string, b stay, rates botclient.DropRates, buckets *ratioBuckets, real realized, now time.Time) {
	r.n++
	if r.paths == nil {
		r.paths = make(map[string]int)
	}
	r.paths[path]++
	if path == "none" {
		return
	}
	sp := &spots[i]
	if h, a, e, d := real.at(sp.Maker, b.Level); h > 0 {
		r.seen++
		r.hours += h
		r.adena += a
		r.exp += e
		r.deaths += d
	}
	_, kill, die, ok := s.packOdds(sp, now)
	if !ok {
		return
	}
	r.ratio = append(r.ratio, die/kill)
	r.gap = append(r.gap, float64(b.Level)-float64(sp.MaxLevel))
	r.predicted = append(r.predicted, buckets.perHour(die/kill))
	if r.byPath == nil {
		r.byPath = make(map[string][]float64)
	}
	r.byPath[path] = append(r.byPath[path], buckets.perHour(die/kill))
	perHour := killExp(sp) * replayRateXP * killsAnHour(kill, defaultKillGap)
	r.expModel = append(r.expModel, perHour)
	r.expNet = append(r.expNet, perHour*defaultPrice.shareOn(sp, true, kill, die))
	// The yardstick is the one rule whatever the pick ran by: the worth at the default time between
	// kills, and net of the deaths at the default price.
	if _, worth, ok := s.earnRate(sp, rates, defaultKillGap); ok {
		r.before = append(r.before, worth)
		r.net = append(r.net, worth*defaultPrice.shareOn(sp, true, kill, die))
	}
}

func mean(x []float64) float64 {
	if len(x) == 0 {
		return math.NaN()
	}
	var t float64
	for _, v := range x {
		t += v
	}
	return t / float64(len(x))
}

func (r *tally) String() string {
	return fmt.Sprintf("%d picks (own/demand/lower/none %d/%d/%d/%d); die/kill %.1f/%.1f/%.1f, gap %.0f, deaths an hour %.2f, adena an hour %.1fM, net of deaths %.1fM; the run's stays at the picks' spots (%d of them) earned %.2fM adena, %.2fM exp an hour, %.2f deaths an hour",
		r.n, r.paths["own"], r.paths["demand"], r.paths["lower"], r.paths["none"],
		quantile(r.ratio, .25), quantile(r.ratio, .5), quantile(r.ratio, .75), quantile(r.gap, .5), mean(r.predicted), mean(r.before)/1e6, mean(r.net)/1e6, r.seen, r.adena/max(r.hours, 1e-9)/1e6, r.exp/max(r.hours, 1e-9)/1e6, r.deaths/max(r.hours, 1e-9))
}

// realized is what the run's stays earned by spot: the yardstick the model's worth is not (the model counts
// every kill of an hour as one, with no respawn to wait for, no walk between monsters). A bot's yield at a spot
// is that of the stays there by bots of its level or within realizedBand levels of it.
type realized map[string][]stay

const realizedBand = 8

func newRealized(stays []stay) realized {
	out := make(realized)
	for _, s := range stays {
		out[s.Spot] = append(out[s.Spot], s)
	}
	return out
}

// at is the hours, adena, exp and deaths of the stays at spot by bots within the band of level.
func (r realized) at(spot string, level int32) (hours, adena, exp, deaths float64) {
	for _, s := range r[spot] {
		if d := s.Level - level; d >= -realizedBand && d <= realizedBand {
			hours += s.Minutes / 60
			adena += s.Adena
			exp += s.Exp
			deaths += float64(s.Deaths)
		}
	}
	return
}

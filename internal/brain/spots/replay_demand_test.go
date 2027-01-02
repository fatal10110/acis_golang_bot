package spots

import (
	"bufio"
	"encoding/json"
	"fmt"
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

// TestReplayDemandKills is the replay of a floor on the demand claim's pack reading (#1572) over the
// demand stays of a run: a demand spot would be claimed only where the mean reading leaves the bot so
// many kills before it dies (lastsKills). The floor is not the bot's rule: the replay did not show that
// it saves (docs/unfamiliar-spot-deaths.md, "The thin demand claim").
//
// For each floor it replays the stays it refuses (recorded die/kill under it): the pick from the stay's
// place (replayPick) without the floor, the control, and with it, scaled to the replay's stand-in stats
// by what they read at the stay's own spot against what the stay recorded. The pick takes the spots the
// run's other stays hold at the stay's start as a claim would ("free first": a spot no bot holds, else
// one under its cap), or leaves every one of them out ("held left out"); the stay's own spot is left
// open. A pick of no spot keeps the stay's. It judges the two picks twice: by the deaths the run's
// die/kill buckets put at the reading of the picked spot, which is the number the floor selects on, and,
// over the stays where both picks have one, by the deaths an hour the run's other solo stays near the
// bot's level had at the picked spot, which is not. The exp and adena are those stays' too (the stay's
// own where there are none). godard04_2416 is left out (#1688). It logs aggregates only. It skips
// without BOT_DATAPACK_XML and BOT_THIN_RUN (a run directory with outcomes.jsonl, ui.log.final,
// bots-final.json and demand-final.json).
func TestReplayDemandKills(t *testing.T) {
	xml, run := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_THIN_RUN")
	if xml == "" || run == "" {
		t.Skip("BOT_DATAPACK_XML or BOT_THIN_RUN not set")
	}
	dp, err := datapack.Load(xml)
	if err != nil {
		t.Fatal(err)
	}
	tm := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	spots := dp.Spots()
	reg := botclient.NewSpotRegistry(spots, 1)
	reg.SetDropRates(botclient.DropRates{Item: 100, Spoil: 1, Currency: 1})
	index := make(map[string]int, len(spots))
	for i := range spots {
		index[spots[i].Maker] = i
	}
	wants := readWants(t, filepath.Join(run, "demand-final.json"))
	all := readAllStays(t, filepath.Join(run, "outcomes.jsonl"))
	solo := recorded(readStays(t, filepath.Join(run, "outcomes.jsonl")), "new")
	buckets := newRatioBuckets(solo)
	rates := newSpotRates(solo)
	stays := readDemandStays(t, run)
	if len(stays) == 0 {
		t.Fatal("no demand stay joined")
	}
	var demandDeaths int
	for _, b := range stays {
		demandDeaths += b.Deaths
	}
	t.Logf("%d demand stays, %d deaths; deaths an hour by die/kill: %s", len(stays), demandDeaths, buckets)
	type outcome struct {
		paths              map[string]int
		same               int
		deaths, exp, adena float64
	}
	// picked is one pick's deaths over the stay's hours, by the buckets and by the spot's record.
	type picked struct {
		path            string
		buckets, record float64
		recorded        bool
	}
	for _, full := range []bool{false, true} {
		for _, floor := range []float64{3.5, 4, 5, 6, 8} {
			var n, given int
			var hours, deaths float64
			control, floored := outcome{paths: map[string]int{}}, outcome{paths: map[string]int{}}
			var both struct {
				n                                             int
				h, farmed, record0, record1, bucket0, bucket1 float64
			}
			for _, b := range stays {
				if b.ratio() >= floor {
					continue
				}
				s, _, _, held := replayBot(b, tm, reg)
				held.wants = wants
				opened := s.openFights(t0)
				c, ok := calibrate(s, b, spots, t0)
				if !ok || c.margin == 0 {
					s.closeFights(opened)
					continue
				}
				scale := (c.die / c.kill) / b.ratio()
				taken := hold(reg, index, all, b, full)
				h := b.Minutes / 60
				n++
				hours += h
				deaths += float64(b.Deaths)
				pick := func(to *outcome, kills float64) picked {
					i, path, _ := replayPick(s, spots, b, t0, false, kills)
					to.paths[path]++
					p := picked{path: path}
					ratio, rate := b.ratio(), spotRate{float64(b.Deaths) / h, b.Exp / h, b.Adena / h}
					if path != "none" {
						r, ok := rates.at(spots[i].Maker, b.Level, b.Start)
						if ok {
							p.record, p.recorded = r.deaths*h, true
						}
						if spots[i].Maker == b.Spot {
							to.same++
						} else {
							if _, kill, die, fought := s.packOdds(&spots[i], t0); fought {
								ratio = die / kill / scale
							}
							if ok {
								rate = r
							}
						}
					}
					p.buckets = buckets.perHour(ratio) * h
					to.deaths += p.buckets
					to.exp += rate.exp * h
					to.adena += rate.adena * h
					return p
				}
				before, after := pick(&control, 0), pick(&floored, floor*scale)
				if before.path == "demand" && after.path != "demand" {
					given++
				}
				if before.recorded && after.recorded {
					both.n++
					both.h += h
					both.farmed += float64(b.Deaths)
					both.record0 += before.record
					both.record1 += after.record
					both.bucket0 += before.buckets
					both.bucket1 += after.buckets
				}
				for i, k := range taken {
					reg.ReleaseN(i, k)
				}
				s.closeFights(opened)
			}
			paths := func(o outcome) string {
				var by []string
				for _, p := range []string{"demand", "lower", "own", "none"} {
					by = append(by, fmt.Sprintf("%s %d", p, o.paths[p]))
				}
				return fmt.Sprintf("%s, the stay's spot %d, %.1f deaths, exp %.0fM, adena %.0fM",
					strings.Join(by, ", "), o.same, o.deaths, o.exp/1e6, o.adena/1e6)
			}
			held := "free first"
			if full {
				held = "held left out"
			}
			t.Logf("%s, floor %g: refuses %d stays, %.0f h, %.0f deaths; control: %s; floor: %s; "+
				"saves %.1f deaths, %d demand claims given up, exp %+.0fM, adena %+.0fM",
				held, floor, n, hours, deaths, paths(control), paths(floored), control.deaths-floored.deaths,
				given, (floored.exp-control.exp)/1e6, (floored.adena-control.adena)/1e6)
			t.Logf("%s, floor %g, both picks have a record: %d stays, %.0f h (%.0f deaths at the spot farmed); "+
				"by the picked spots' record: control %.1f, floor %.1f; by the buckets: control %.1f, floor %.1f",
				held, floor, both.n, both.h, both.farmed, both.record0, both.record1, both.bucket0, both.bucket1)
		}
	}
}

// hold claims in reg the spots the run's stays hold at b's start, b's own spot left open: one claim a
// stay up to the spot's cap, or, with full, the whole cap of a spot any stay holds. It returns the
// claims taken by spot.
func hold(reg *botclient.SpotRegistry, index map[string]int, all []stay, b stay, full bool) map[int]int {
	taken := make(map[int]int)
	for _, v := range all {
		i, ok := index[v.Spot]
		if !ok || v.Spot == b.Spot || v.Start.After(b.Start) ||
			!v.Start.Add(time.Duration(v.Minutes*float64(time.Minute))).After(b.Start) {
			continue
		}
		for {
			if _, ok := reg.ClaimN([]int{i}, 1); !ok {
				break
			}
			taken[i]++
			if !full {
				break
			}
		}
	}
	return taken
}

// spotRates are the run's stays by spot.
type spotRates map[string][]stay

func newSpotRates(stays []stay) spotRates {
	r := make(spotRates)
	for _, s := range stays {
		r[s.Spot] = append(r[s.Spot], s)
	}
	return r
}

// spotRate is what stays did an hour.
type spotRate struct{ deaths, exp, adena float64 }

// at is the rate of the stays at spot within 2 levels of level, the one that started at but left out;
// false under half an hour of them.
func (r spotRates) at(spot string, level int32, but time.Time) (spotRate, bool) {
	var h float64
	var sum spotRate
	for _, s := range r[spot] {
		if s.Level >= level-2 && s.Level <= level+2 && !s.Start.Equal(but) {
			h += s.Minutes / 60
			sum.deaths += float64(s.Deaths)
			sum.exp += s.Exp
			sum.adena += s.Adena
		}
	}
	if h < .5 {
		return spotRate{}, false
	}
	return spotRate{sum.deaths / h, sum.exp / h, sum.adena / h}, true
}

// readDemandStays are the run's solo stays of the new brain that a demand claim holds: the last route
// line kept for the stay's spot by a bot of its class and level in the 20 minutes before it is one of a
// demand claim. A refused line is no claim. A claim kept at the spot held writes no new line.
func readDemandStays(t *testing.T, run string) []stay {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(run, "bots-final.json"))
	if err != nil {
		t.Fatal(err)
	}
	var bots []struct {
		Account string `json:"account"`
		Class   int32  `json:"class"`
	}
	if err := json.Unmarshal(b, &bots); err != nil {
		t.Fatal(err)
	}
	class := make(map[string]int32, len(bots))
	for _, bot := range bots {
		class[bot.Account] = bot.Class
	}
	type key struct {
		spot         string
		class, level int32
	}
	type claim struct {
		at   time.Time
		kind string
	}
	claims := make(map[key][]claim)
	f, err := os.Open(filepath.Join(run, "ui.log.final"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		line := sc.Text()
		if !strings.Contains(line, `msg="spots: route"`) || strings.HasPrefix(golemField(line, "answer"), "refused") {
			continue
		}
		stamp, _, _ := strings.Cut(strings.TrimPrefix(line, "time="), " ")
		at, err := time.Parse(time.RFC3339Nano, stamp)
		level, lerr := strconv.Atoi(logValue(line, "char_level"))
		if err != nil || lerr != nil {
			continue
		}
		account := logValue(line, "account")
		k := key{logValue(line, "maker"), class[account], int32(level)}
		claims[k] = append(claims[k], claim{at, logValue(line, "kind")})
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	var out []stay
	for _, s := range readStays(t, filepath.Join(run, "outcomes.jsonl")) {
		if s.Brain != "new" || strings.HasPrefix(s.Spot, "godard04_2416") {
			continue
		}
		list := claims[key{s.Spot, s.Class, s.Level}]
		// The lines are in the log's order, which is that of their times.
		i, _ := slices.BinarySearchFunc(list, s.Start.Add(2*time.Second), func(c claim, at time.Time) int { return c.at.Compare(at) })
		if i > 0 && s.Start.Sub(list[i-1].at) < 20*time.Minute && list[i-1].kind == "demand" {
			out = append(out, s)
		}
	}
	return out
}

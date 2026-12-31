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

// demandStay is a solo stay of the new brain held by a demand claim, with the account that claimed it.
type demandStay struct {
	stay
	account string
}

// TestReplayDemandKills is the replay of the demand claim's floor (demandKills, #1572) over the demand
// stays of a run. For each floor it logs the stays it refuses (recorded die/kill under it) with their
// deaths; the path the pick takes instead from the stay's place (replayPick, the floor scaled to the
// replay's stand-in stats by what they read at the stay's own spot against what the stay recorded);
// the deaths the run's die/kill buckets put there over the same hours; and what the same accounts had
// over those hours at their demand stays the floor keeps. A path other than "demand" is a demand claim
// given up. godard04_2416 is left out (#1688). It logs aggregates only. It skips without
// BOT_DATAPACK_XML and BOT_THIN_RUN (a run directory with outcomes.jsonl, ui.log.final,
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
	wants := readWants(t, filepath.Join(run, "demand-final.json"))
	buckets := newRatioBuckets(recorded(readStays(t, filepath.Join(run, "outcomes.jsonl")), "new"))
	stays := readDemandStays(t, run)
	if len(stays) == 0 {
		t.Fatal("no demand stay joined")
	}
	t.Logf("%d demand stays; deaths an hour by die/kill: %s", len(stays), buckets)
	for _, floor := range []float64{3.5, 4, demandKills, 6} {
		type sum struct{ hours, deaths, exp, adena float64 }
		add := func(to *sum, b stay) {
			to.hours += b.Minutes / 60
			to.deaths += float64(b.Deaths)
			to.exp += b.Exp
			to.adena += b.Adena
		}
		kept := make(map[string]*sum)
		for _, b := range stays {
			if b.ratio() >= floor {
				if kept[b.account] == nil {
					kept[b.account] = &sum{}
				}
				add(kept[b.account], b.stay)
			}
		}
		var refused, same, control sum
		var n int
		var after float64
		paths := make(map[string]int)
		for _, b := range stays {
			if b.ratio() >= floor {
				continue
			}
			n++
			add(&refused, b.stay)
			// The account's kept demand stays, over the same hours: of the accounts with half an hour of them.
			if k := kept[b.account]; k != nil && k.hours >= .5 {
				add(&same, b.stay)
				share := b.Minutes / 60 / k.hours
				control.deaths += share * k.deaths
				control.exp += share * k.exp
				control.adena += share * k.adena
			}
			s, _, _, held := replayBot(b.stay, tm, reg)
			held.wants = wants
			opened := s.openFights(t0)
			if c, ok := calibrate(s, b.stay, spots, t0); ok && c.margin > 0 {
				scale := (c.die / c.kill) / b.ratio()
				i, path, _ := replayPick(s, spots, b.stay, t0, false, floor*scale)
				paths[path]++
				if path != "none" {
					if _, kill, die, ok := s.packOdds(&spots[i], t0); ok {
						after += buckets.perHour(die/kill/scale) * b.Minutes / 60
					}
				}
			}
			s.closeFights(opened)
		}
		var by []string
		for _, p := range []string{"demand", "lower", "own", "none"} {
			by = append(by, fmt.Sprintf("%s %d", p, paths[p]))
		}
		t.Logf("floor %g: refuses %d stays, %.0f h, %.0f deaths; the pick takes instead %s, with %.0f deaths over those hours; "+
			"the same accounts' kept demand stays over %.0f h: deaths %.0f against %.0f, exp %.0fM against %.0fM, adena %.0fM against %.0fM",
			floor, n, refused.hours, refused.deaths, strings.Join(by, ", "), after,
			same.hours, same.deaths, control.deaths, same.exp/1e6, control.exp/1e6, same.adena/1e6, control.adena/1e6)
	}
}

// readDemandStays are the run's solo stays of the new brain that a demand claim holds: the last route
// line kept for the stay's spot by a bot of its class and level in the 20 minutes before it is one of a
// demand claim. A claim kept at the spot held writes no new line, and outcomes.jsonl has no account, so
// the account is that line's.
func readDemandStays(t *testing.T, run string) []demandStay {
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
		at            time.Time
		kind, account string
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
		if !strings.Contains(line, `msg="spots: route"`) || strings.Contains(line, `answer="refused`) {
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
		claims[k] = append(claims[k], claim{at, logValue(line, "kind"), account})
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	var out []demandStay
	for _, s := range readStays(t, filepath.Join(run, "outcomes.jsonl")) {
		if s.Brain != "new" || strings.HasPrefix(s.Spot, "godard04_2416") {
			continue
		}
		list := claims[key{s.Spot, s.Class, s.Level}]
		// The lines are in the log's order, which is that of their times.
		i, _ := slices.BinarySearchFunc(list, s.Start.Add(2*time.Second), func(c claim, at time.Time) int { return c.at.Compare(at) })
		if i > 0 && s.Start.Sub(list[i-1].at) < 20*time.Minute && list[i-1].kind == "demand" {
			out = append(out, demandStay{stay: s, account: list[i-1].account})
		}
	}
	return out
}

package spots

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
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

// The golem mines after #1659 (#1660, docs/unfamiliar-spot-deaths.md "The golem mines, two runs
// later"): what one night's solo stays and deaths at schuttgart14_2214 did beside the other
// spots, the time a death took there and elsewhere, why no rule refused them, and what each candidate rule would have refused. One night a
// run; it skips without BOT_DATAPACK_XML and BOT_GOLEM_RUN (the run's directory).
//
//	BOT_DATAPACK_XML=... BOT_GOLEM_RUN=/mnt/e/acis-bots/logs/run-db26cd5-night7 go test ./internal/brain/spots -run 'TestReplayGolem$' -v

const (
	golemFamily = "schuttgart14_2214"
	// golemExcluded is the zero-pay spot the bots stay at (#1688): out of the comparison.
	golemExcluded = "godard04_2416"
	// golemBand is the levels of a cell of the matched comparison.
	golemBand = 5
	// golemCellHours is the least hours a cell of the comparison spots holds to count.
	golemCellHours = 1.0
	// golemJoin is how long before a stay's start the route line that claimed it may be.
	golemJoin = 20 * time.Minute
	// golemGapCap is the most a time lost counts in the capped mean: past it the bot did more
	// than come back from a death (an errand, a stop).
	golemGapCap = time.Hour
)

// familyOf is a spot's maker without its last part: the makers of one place.
func familyOf(spot string) string {
	if i := strings.LastIndexByte(spot, '_'); i > 0 {
		return spot[:i]
	}
	return spot
}

func golemSpot(spot string) bool { return familyOf(spot) == golemFamily }

// golemSum is what a set of stays did.
type golemSum struct {
	n                               int
	h, deaths, kills, adena, earned float64
}

func (g *golemSum) add(s stay) {
	g.n++
	g.h += s.Minutes / 60
	g.deaths += float64(s.Deaths)
	g.kills += float64(s.Kills)
	g.adena += s.Adena
	g.earned += s.Exp
}

func sumStays(stays []stay) (g golemSum) {
	for _, s := range stays {
		g.add(s)
	}
	return g
}

func (g golemSum) String() string {
	if g.h <= 0 {
		return fmt.Sprintf("%d stays, no hours, %.0f deaths", g.n, g.deaths)
	}
	lo, hi := poisson95(g.deaths)
	return fmt.Sprintf("%d stays, %.1f h, %.0f deaths (%.2f/h, 95%% %.2f to %.2f), exp %.2fM/h, adena %.2fM/h, %.1f kills a death",
		g.n, g.h, g.deaths, g.deaths/g.h, lo/g.h, hi/g.h, g.earned/g.h/1e6, g.adena/g.h/1e6, g.kills/max(g.deaths, 1))
}

// poisson95 is the 95 % interval of a count of n events (Byar's approximation).
func poisson95(n float64) (lo, hi float64) {
	const z = 1.96
	if n > 0 {
		lo = n * math.Pow(1-1/(9*n)-z/(3*math.Sqrt(n)), 3)
	}
	m := n + 1
	return lo, m * math.Pow(1-1/(9*m)+z/(3*math.Sqrt(m)), 3)
}

// matched are the hourly rates of ref standardised to the hours of of in each class and band of
// levels: what ref's stays did for the bots of of. covered is the part of of's hours whose cell
// holds golemCellHours of ref; the others count for nothing.
func matched(of, ref []stay) (deaths, earned, adena, covered float64) {
	type cell struct{ class, band int32 }
	at := func(s stay) cell { return cell{s.Class, s.Level / golemBand} }
	sums := make(map[cell]*golemSum)
	for _, s := range ref {
		if sums[at(s)] == nil {
			sums[at(s)] = &golemSum{}
		}
		sums[at(s)].add(s)
	}
	var in, all float64
	for _, s := range of {
		h := s.Minutes / 60
		all += h
		g := sums[at(s)]
		if g == nil || g.h < golemCellHours {
			continue
		}
		in += h
		deaths += h * g.deaths / g.h
		earned += h * g.earned / g.h
		adena += h * g.adena / g.h
	}
	if in <= 0 {
		return 0, 0, 0, 0
	}
	return deaths / in, earned / in, adena / in, in / all
}

// breakEven is the seconds a death may cost before stays of a, paying a and dying da an hour of
// their stays, pay less an hour of play than stays paying b and dying db: a/(1+da*t) = b/(1+db*t).
// +Inf where a pays more at any price, 0 where it pays no more even at no price.
func breakEven(a, da, b, db float64) float64 {
	switch {
	case a <= b:
		return 0
	case b*da <= a*db:
		return math.Inf(1)
	}
	return 3600 * (a - b) / (b*da - a*db)
}

func matchedLine(of, ref []stay) string {
	d, e, a, c := matched(of, ref)
	return fmt.Sprintf("%.2f deaths/h, exp %.2fM/h, adena %.2fM/h (%.0f%% of the hours matched)", d, e/1e6, a/1e6, 100*c)
}

type golemDeath struct {
	at            time.Time
	account, spot string
	class, level  int32
	npc           int32
}

type golemClaimKey struct {
	spot         string
	class, level int32
}

type golemClaim struct {
	at            time.Time
	account, kind string
}

// golemLog is what one pass over a run's log reads.
type golemLog struct {
	// deaths are the new brain's `bot: died` lines that name a spot, entry deaths left out.
	deaths []golemDeath
	// claims are the route lines that kept or yielded a claim, by spot, class and level.
	claims map[golemClaimKey][]golemClaim
	// wants are the `hunt: demand spot` lines at the golem mines by item, with the price last asked.
	wants map[string]golemWant
	// bars are the spots the fleet bar's lines name.
	bars []string
}

type golemWant struct {
	n     int
	price string
}

// readGolemLog streams r; class is the class of each account (bots-final.json).
func readGolemLog(r io.Reader, class map[string]int32) (golemLog, error) {
	out := golemLog{claims: make(map[golemClaimKey][]golemClaim), wants: make(map[string]golemWant)}
	present := make(map[string]bool)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		line := sc.Text()
		switch golemField(line, "msg") {
		case "bot starts":
			present[golemField(line, "account")] = golemField(line, "brain") == "present"
		case "spots: fleet bar":
			out.bars = append(out.bars, golemField(line, "maker")+golemField(line, "spot"))
		case "hunt: demand spot":
			if golemSpot(golemField(line, "spot")) {
				w := out.wants[golemField(line, "item")]
				out.wants[golemField(line, "item")] = golemWant{w.n + 1, golemField(line, "price")}
			}
		case "spots: route":
			at, level, ok := golemStamp(line)
			if !ok || strings.HasPrefix(golemField(line, "answer"), "refused") {
				continue
			}
			k := golemClaimKey{golemField(line, "maker"), class[golemField(line, "account")], level}
			out.claims[k] = append(out.claims[k], golemClaim{at, golemField(line, "account"), golemField(line, "kind")})
		case "bot: died":
			at, level, ok := golemStamp(line)
			account, spot := golemField(line, "account"), golemField(line, "spot")
			if !ok || spot == "" || present[account] || golemField(line, "entered_dead") != "false" {
				continue
			}
			c, _ := strconv.Atoi(golemField(line, "class"))
			npc, _ := strconv.Atoi(golemField(line, "npc"))
			out.deaths = append(out.deaths, golemDeath{at, account, spot, int32(c), level, int32(npc)})
		}
	}
	return out, sc.Err()
}

// golemField is the value of key in a log line, unquoted; "" without it (logValue leaves a quoted
// value's first word with its quote; logField is the external test package's).
func golemField(line, key string) string {
	_, v, ok := strings.Cut(line, " "+key+"=")
	if !ok {
		return ""
	}
	if q, quoted := strings.CutPrefix(v, `"`); quoted {
		v, _, _ = strings.Cut(q, `"`)
		return v
	}
	v, _, _ = strings.Cut(v, " ")
	return v
}

func golemStamp(line string) (time.Time, int32, bool) {
	stamp, _, _ := strings.Cut(strings.TrimPrefix(line, "time="), " ")
	at, err := time.Parse(time.RFC3339Nano, stamp)
	level, lerr := strconv.Atoi(golemField(line, "char_level"))
	return at, int32(level), err == nil && lerr == nil
}

// claim is the route line stay s was farmed by: the last one kept for its spot by a bot of its
// class and level in golemJoin before it (a claim kept at the spot held writes no new line).
// second reports a line of another bot in that reach, which the stay may as well be.
func (l golemLog) claim(s stay) (c golemClaim, ok, second bool) {
	list := l.claims[golemClaimKey{s.Spot, s.Class, s.Level}]
	i, _ := slices.BinarySearchFunc(list, s.Start.Add(2*time.Second), func(c golemClaim, at time.Time) int { return c.at.Compare(at) })
	if i == 0 || s.Start.Sub(list[i-1].at) >= golemJoin {
		return golemClaim{}, false, false
	}
	c = list[i-1]
	for j := i - 2; j >= 0 && s.Start.Sub(list[j].at) < golemJoin; j-- {
		second = second || list[j].account != c.account
	}
	return c, true, second
}

// path is the kind of claim stay s was farmed by, "unjoined" without one.
func (l golemLog) path(s stay) string {
	if c, ok, _ := l.claim(s); ok {
		return c.kind
	}
	return "unjoined"
}

// starts are the starts of the stays by the bot whose route line claimed them, in time order,
// with the stays joined to a bot and those of them with a second bot's line in reach.
func (l golemLog) starts(stays []stay) (out map[string][]time.Time, joined, second int) {
	out = make(map[string][]time.Time)
	for _, s := range stays {
		c, ok, other := l.claim(s)
		if !ok {
			continue
		}
		joined++
		if other {
			second++
		}
		out[c.account] = append(out[c.account], s.Start)
	}
	for _, times := range out {
		slices.SortFunc(times, time.Time.Compare)
	}
	return out, joined, second
}

// own are the deaths of a bot at the spot its last kept route line named: a bot that claims its
// spots itself, so its next stay joins it. A party's member, which claims none, is left out.
func (l golemLog) own() []golemDeath {
	type line struct {
		at   time.Time
		spot string
	}
	lines := make(map[string][]line)
	for k, list := range l.claims {
		for _, c := range list {
			lines[c.account] = append(lines[c.account], line{c.at, k.spot})
		}
	}
	for _, list := range lines {
		slices.SortStableFunc(list, func(a, b line) int { return a.at.Compare(b.at) })
	}
	var out []golemDeath
	for _, d := range l.deaths {
		list := lines[d.account]
		i, _ := slices.BinarySearchFunc(list, d.at.Add(time.Second), func(x line, at time.Time) int { return x.at.Compare(at) })
		if i > 0 && list[i-1].spot == d.spot {
			out = append(out, d)
		}
	}
	return out
}

// golemFrom is a bot and the time it lost its spot, by a death or a stay's end.
type golemFrom struct {
	account string
	at      time.Time
}

// golemLost are the seconds from each of from to its bot's next stay or next death, whichever
// comes first; one with neither is left out. Both lists are in time order.
func golemLost(from []golemFrom, starts, deaths map[string][]time.Time) []float64 {
	var out []float64
	for _, x := range from {
		var next time.Time
		for _, list := range [][]time.Time{starts[x.account], deaths[x.account]} {
			i, _ := slices.BinarySearchFunc(list, x.at.Add(time.Nanosecond), time.Time.Compare)
			if i < len(list) && (next.IsZero() || list[i].Before(next)) {
				next = list[i]
			}
		}
		if !next.IsZero() {
			out = append(out, next.Sub(x.at).Seconds())
		}
	}
	return out
}

// golemGap is the spread of times lost, in seconds: the quartiles, the mean and the mean with
// each time capped at golemGapCap.
type golemGap struct {
	n                         int
	q1, med, q3, mean, capped float64
}

func gapOf(secs []float64) golemGap {
	g := golemGap{n: len(secs)}
	if g.n == 0 {
		return g
	}
	secs = slices.Clone(secs)
	slices.Sort(secs)
	g.q1, g.med, g.q3 = secs[g.n/4], secs[g.n/2], secs[3*g.n/4]
	for _, v := range secs {
		g.mean += v / float64(g.n)
		g.capped += min(v, golemGapCap.Seconds()) / float64(g.n)
	}
	return g
}

func (g golemGap) String() string {
	return fmt.Sprintf("%d, quartiles %.0f/%.0f/%.0f, mean %.0f, capped %.0f", g.n, g.q1, g.med, g.q3, g.mean, g.capped)
}

// perPlay is an hourly rate of stay time as a rate of an hour of play, each of the deaths an
// hour of stay costing seconds more.
func perPlay(rate, deaths, seconds float64) float64 { return rate / (1 + deaths*seconds/3600) }

// barEvent is one event of a spot's record: a death, or a stay's end with its kills and hours.
type barEvent struct {
	at         time.Time
	level, bot int32
	death      bool
	kills      int
	hours      float64
}

// barRule is a candidate fleet bar on the present bar's window, band and least deaths, bots and
// stays: on deaths an hour of the stays (perHour), or on the kills a death (kills), by maker or
// by family.
type barRule struct {
	name           string
	perHour, kills float64
	family         bool
}

// bars reports whether r bars a claim at time at by a bot of level, by events (in time order)
// before it.
func (r barRule) bars(events []barEvent, level int32, at time.Time) bool {
	first, _ := slices.BinarySearchFunc(events, at.Add(-botclient.FleetWindow), func(e barEvent, t time.Time) int { return e.at.Compare(t) })
	var deaths, kills, stays int
	var hours float64
	bots := make(map[int32]bool)
	for _, e := range events[first:] {
		if !e.at.Before(at) {
			break
		}
		if e.level < level-botclient.FleetBand || e.level > level+botclient.FleetBand {
			continue
		}
		if e.death {
			deaths++
			bots[e.bot] = true
			continue
		}
		stays++
		kills += e.kills
		hours += e.hours
	}
	if deaths < botclient.FleetMinDeaths || len(bots) < botclient.FleetMinBots || stays < botclient.FleetMinStays {
		return false
	}
	return r.perHour > 0 && float64(deaths) >= r.perHour*hours || r.kills > 0 && float64(kills) <= r.kills*float64(deaths)
}

// key is the record r reads for spot.
func (r barRule) key(spot string) string {
	if r.family {
		return familyOf(spot)
	}
	return spot
}

// barEvents are the records of rule r: the log's monster deaths and the stays' ends (start and
// minutes: the pauses of a stay are in no record), each list in time order.
func barEvents(r barRule, deaths []golemDeath, stays []stay) map[string][]barEvent {
	out := make(map[string][]barEvent)
	bot := make(map[string]int32)
	for _, d := range deaths {
		if d.npc == 0 {
			continue
		}
		if bot[d.account] == 0 {
			bot[d.account] = int32(len(bot) + 1)
		}
		k := r.key(d.spot)
		out[k] = append(out[k], barEvent{at: d.at, level: d.level, bot: bot[d.account], death: true})
	}
	for _, s := range stays {
		k := r.key(s.Spot)
		end := s.Start.Add(time.Duration(s.Minutes * float64(time.Minute)))
		out[k] = append(out[k], barEvent{at: end, level: s.Level, kills: s.Kills, hours: s.Minutes / 60})
	}
	for k := range out {
		slices.SortStableFunc(out[k], func(a, b barEvent) int { return a.at.Compare(b.at) })
	}
	return out
}

// mostAtOnce is the most times of one bot within a window of w.
func mostAtOnce(times []time.Time, w time.Duration) (most int) {
	slices.SortFunc(times, time.Time.Compare)
	first := 0
	for i, t := range times {
		for t.Sub(times[first]) >= w {
			first++
		}
		most = max(most, i-first+1)
	}
	return most
}

// golemFit is a lower stay's pack read as demandReading over its bar, die/(margin*kill): under 1
// the reading refuses it. ref is by the replay's reference gear, own by the stay's recorded terms
// times the replay's reading over mean (a stay with no recorded terms has none). +Inf where the
// model cannot judge.
type golemFit struct{ ref, own float64 }

func golemFits(s stay, margin, kill, die, readKill, readDie float64, ok bool) golemFit {
	out := golemFit{math.Inf(1), math.Inf(1)}
	if !ok || margin <= 0 || kill <= 0 || die <= 0 || readKill <= 0 {
		return out
	}
	read := readDie / readKill
	out.ref = read / margin
	if s.modelled() && s.Margin > 0 {
		out.own = s.ratio() * read / (die / kill) / s.Margin
	}
	return out
}

func TestReplayGolem(t *testing.T) {
	xml, run := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_GOLEM_RUN")
	if xml == "" || run == "" {
		t.Skip("BOT_DATAPACK_XML or BOT_GOLEM_RUN not set")
	}
	dp, err := datapack.Load(xml)
	if err != nil {
		t.Fatal(err)
	}
	spots := dp.Spots()
	reg := botclient.NewSpotRegistry(spots, 1)
	tm := botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())

	raw, err := os.ReadFile(filepath.Join(run, "bots-final.json"))
	if err != nil {
		t.Fatal(err)
	}
	var bots []struct {
		Account string `json:"account"`
		Class   int32  `json:"class"`
	}
	if err := json.Unmarshal(raw, &bots); err != nil {
		t.Fatal(err)
	}
	class := make(map[string]int32, len(bots))
	for _, b := range bots {
		class[b.Account] = b.Class
	}
	f, err := os.Open(filepath.Join(run, "ui.log.final"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	log, err := readGolemLog(f, class)
	if err != nil {
		t.Fatal(err)
	}

	all := recorded(readAllStays(t, filepath.Join(run, "outcomes.jsonl")), "new")
	var solo, party, golem, golemParty, other, otherLower []stay
	for _, s := range all {
		alone := s.Party <= 1 && !s.Beside
		switch {
		case golemSpot(s.Spot) && alone:
			golem = append(golem, s)
		case golemSpot(s.Spot) && s.Party > 1:
			golemParty = append(golemParty, s)
		case !alone:
			party = append(party, s)
			continue
		case familyOf(s.Spot) != golemExcluded:
			other = append(other, s)
			if s.Lower {
				otherLower = append(otherLower, s)
			}
		}
		if alone {
			solo = append(solo, s)
		}
	}

	// 1. The table.
	t.Logf("golem solo:  %s", sumStays(golem))
	t.Logf("golem party: %s", sumStays(golemParty))
	t.Logf("other solo, the golem stays' class and level: %s", matchedLine(golem, other))
	t.Logf("other solo lower, the golem stays' class and level: %s", matchedLine(golem, otherLower))
	var died, playerDied, golemDied int
	for _, d := range log.deaths {
		if golemSpot(d.spot) {
			golemDied++
			if d.npc == 0 {
				playerDied++
			}
		} else {
			died++
		}
	}
	var golemStayDeaths, otherStayDeaths int
	for _, s := range all {
		if golemSpot(s.Spot) {
			golemStayDeaths += s.Deaths
		} else {
			otherStayDeaths += s.Deaths
		}
	}
	t.Logf("died lines at golem spots %d (%d with no monster), in stay records %d, outside one %d (%.0f%%); other spots %d, %d, %d (%.0f%%); other solo beside or party stays %d",
		golemDied, playerDied, golemStayDeaths, golemDied-golemStayDeaths, 100*float64(golemDied-golemStayDeaths)/float64(max(golemDied, 1)),
		died, otherStayDeaths, died-otherStayDeaths, 100*float64(died-otherStayDeaths)/float64(max(died, 1)), len(party))
	// The time a death may cost before the golem stays pay less than the matched ones: by the
	// stays' own deaths, and with the deaths outside stays (all golem died lines over the golem
	// stays' deaths, and all others over the others').
	all0 := sumStays(golem)
	dm, em, am, _ := matched(golem, other)
	for _, w := range []struct {
		name          string
		golem, others float64
	}{
		{"stay deaths", 1, 1},
		{"all deaths", float64(golemDied) / float64(max(golemStayDeaths, 1)), float64(died) / float64(max(otherStayDeaths, 1))},
	} {
		dg := all0.deaths / all0.h * w.golem
		t.Logf("break-even seconds a death, %s (golem %.2f, matched %.2f deaths a stay hour): exp %.0f, adena %.0f",
			w.name, dg, dm*w.others, breakEven(all0.earned/all0.h, dg, em, dm*w.others), breakEven(all0.adena/all0.h, dg, am, dm*w.others))
	}

	// The time a death takes, measured: from a died line to the bot's next stay at any spot, or
	// its next death if sooner. Beside it, the same from the end (start and minutes) of a stay
	// with no death: what a bot is away from a spot without dying.
	starts, joined, second := log.starts(all)
	diedAt := make(map[string][]time.Time)
	for _, d := range log.deaths {
		diedAt[d.account] = append(diedAt[d.account], d.at)
	}
	for _, times := range diedAt {
		slices.SortFunc(times, time.Time.Compare)
	}
	type cell struct{ class, band int32 }
	cells := make(map[cell]bool)
	for _, s := range golem {
		cells[cell{s.Class, s.Level / golemBand}] = true
	}
	var golemDead, otherFrom, golemClean, otherClean []golemFrom
	own := log.own()
	for _, d := range own {
		x := golemFrom{d.account, d.at}
		switch {
		case golemSpot(d.spot):
			golemDead = append(golemDead, x)
		case familyOf(d.spot) != golemExcluded && cells[cell{d.class, d.level / golemBand}]:
			otherFrom = append(otherFrom, x)
		}
	}
	for _, s := range solo {
		c, ok, _ := log.claim(s)
		if !ok || s.Deaths > 0 || !cells[cell{s.Class, s.Level / golemBand}] {
			continue
		}
		x := golemFrom{c.account, s.Start.Add(time.Duration(s.Minutes * float64(time.Minute)))}
		switch {
		case golemSpot(s.Spot):
			golemClean = append(golemClean, x)
		case familyOf(s.Spot) != golemExcluded:
			otherClean = append(otherClean, x)
		}
	}
	lostGolem := gapOf(golemLost(golemDead, starts, diedAt))
	lostOther := gapOf(golemLost(otherFrom, starts, diedAt))
	t.Logf("stays joined to a bot %d of %d (%d with a second bot in reach); died lines of a bot at its own claim %d of %d",
		joined, len(all), second, len(own), len(log.deaths))
	t.Logf("seconds after a death, golem: %s; other spots, same class and level: %s", lostGolem, lostOther)
	t.Logf("seconds after a stay with no death, golem: %s; other spots: %s", gapOf(golemLost(golemClean, starts, diedAt)), gapOf(golemLost(otherClean, starts, diedAt)))
	for _, w := range []struct {
		name          string
		golem, others float64
	}{
		{"stay deaths", 1, 1},
		{"all deaths", float64(golemDied) / float64(max(golemStayDeaths, 1)), float64(died) / float64(max(otherStayDeaths, 1))},
	} {
		dg, do := all0.deaths/all0.h*w.golem, dm*w.others
		for _, at := range []struct {
			name          string
			golem, others float64
		}{
			{"median", lostGolem.med, lostOther.med},
			{"capped mean", lostGolem.capped, lostOther.capped},
		} {
			t.Logf("an hour of play, %s, %s: exp golem %.2fM matched %.2fM; adena golem %.2fM matched %.2fM", w.name, at.name,
				perPlay(all0.earned/all0.h, dg, at.golem)/1e6, perPlay(em, do, at.others)/1e6,
				perPlay(all0.adena/all0.h, dg, at.golem)/1e6, perPlay(am, do, at.others)/1e6)
		}
	}

	// The reading of each lower stay, by a bot of its class, level and role in reference gear.
	type botKey struct {
		class, level int32
		role         string
	}
	type spotKey struct {
		bot  botKey
		spot int
	}
	reps := make(map[botKey]*Spots)
	type odds struct {
		margin, kill, die, readKill, readDie float64
		ok                                   bool
	}
	seen := make(map[spotKey]odds)
	fit := func(s stay) golemFit {
		i, ok := reg.Index(s.Spot)
		if !ok {
			return golemFit{math.Inf(1), math.Inf(1)}
		}
		k := botKey{s.Class, s.Level, s.Role}
		o, hit := seen[spotKey{k, i}]
		if !hit {
			r := reps[k]
			if r == nil {
				r, _, _, _ = replayBot(s, tm, reg)
				reps[k] = r
			}
			margin, kill, die, ok := r.packOdds(&spots[i], t0)
			_, readKill, readDie, readOK := r.readOdds(&spots[i], t0)
			o = odds{margin, kill, die, readKill, readDie, ok && readOK}
			seen[spotKey{k, i}] = o
		}
		return golemFits(s, o.margin, o.kill, o.die, o.readKill, o.readDie, o.ok)
	}
	lower := slices.DeleteFunc(slices.Clone(solo), func(s stay) bool { return !s.Lower })
	fits := make(map[int]golemFit, len(lower))
	for i, s := range lower {
		fits[i] = fit(s)
	}
	gears := []struct {
		name string
		of   func(golemFit) float64
	}{{"reference gear", func(f golemFit) float64 { return f.ref }}, {"own terms", func(f golemFit) float64 { return f.own }}}

	// 2. Why no rule refused: the claim path and the reading of the golem stays.
	byPath := make(map[string][]stay)
	for _, s := range golem {
		path := log.path(s)
		if !s.Lower {
			path = "not lower"
		}
		byPath[path] = append(byPath[path], s)
	}
	for _, path := range sortedKeys(byPath) {
		t.Logf("golem solo by claim %-9s %s", path, sumStays(byPath[path]))
	}
	for _, place := range []string{golemFamily + "_03m1", "giran17_2322"} {
		paths := make(map[string]int)
		var g golemSum
		for _, s := range solo {
			if s.Spot == place || familyOf(s.Spot) == place {
				g.add(s)
				paths[log.path(s)]++
			}
		}
		t.Logf("all solo stays at %s: %s; claims %v", place, g, paths)
	}
	for _, g := range gears {
		for _, refused := range []bool{true, false} {
			var at, rest []stay
			demand := 0
			for i, s := range lower {
				if (g.of(fits[i]) < 1) != refused {
					continue
				}
				if golemSpot(s.Spot) {
					at = append(at, s)
					if log.path(s) == "demand" {
						demand++
					}
				} else if familyOf(s.Spot) != golemExcluded {
					rest = append(rest, s)
				}
			}
			t.Logf("%s, refused %t: golem %s (%d on a demand claim); other lower %s", g.name, refused, sumStays(at), demand, sumStays(rest))
		}
	}

	// The fleet bar as it is, over the run's events in time order.
	events := barEvents(barRule{}, log.deaths, all)
	most := make(map[string]botclient.FleetVerdict)
	barred := make(map[string]bool)
	type step struct {
		maker string
		e     barEvent
	}
	var steps []step
	for maker, list := range events {
		for _, e := range list {
			steps = append(steps, step{maker, e})
		}
	}
	slices.SortStableFunc(steps, func(a, b step) int { return cmp.Or(a.e.at.Compare(b.e.at), cmp.Compare(a.maker, b.maker)) })
	for _, x := range steps {
		i, ok := reg.Index(x.maker)
		if !ok {
			continue
		}
		if !x.e.death {
			reg.NoteStay(i, x.e.level, 0, x.e.kills, x.e.at)
			continue
		}
		reg.NoteDeath(i, x.e.level, x.e.bot, 1, false, x.e.at)
		v := reg.FleetBar(&spots[i], x.e.level, false, x.e.at)
		if v.Barred {
			barred[x.maker] = true
		}
		m := most[x.maker]
		enough := v.Deaths >= botclient.FleetMinDeaths && v.Bots >= botclient.FleetMinBots && v.Stays >= botclient.FleetMinStays
		if enough && (m.Deaths == 0 || float64(v.Kills)/float64(v.Deaths) < float64(m.Kills)/float64(m.Deaths)) {
			most[x.maker] = v
		}
	}
	makers, dying, judged, least := 0, 0, 0, math.Inf(1)
	for maker := range events {
		if !golemSpot(maker) {
			continue
		}
		makers++
		if slices.ContainsFunc(events[maker], func(e barEvent) bool { return e.death }) {
			dying++
		}
		if v, ok := most[maker]; ok {
			judged++
			least = min(least, float64(v.Kills)/float64(v.Deaths))
		}
	}
	t.Logf("fleet bar replayed: golem makers with events %d, with a death %d, with its least deaths, bots and stays in one window %d, their least kills a death %.1f (bar: %.2f); spots barred %v; the log's bar lines name %v",
		makers, dying, judged, least, botclient.FleetKillsPerDeath, sortedKeys(barred), log.bars)

	// The breaker: a bot's own deaths.
	byBot := make(map[string][]time.Time)
	golemBot := make(map[string][]time.Time)
	for _, d := range log.deaths {
		byBot[d.account] = append(byBot[d.account], d.at)
		if golemSpot(d.spot) {
			golemBot[d.account] = append(golemBot[d.account], d.at)
		}
	}
	var run3, held int
	for account, times := range golemBot {
		if mostAtOnce(times, 2*time.Hour) >= 3 {
			run3++
		}
		for _, at := range times {
			n := 0
			for _, o := range byBot[account] {
				if o.Before(at) && at.Sub(o) < 2*time.Hour {
					n++
				}
			}
			if n >= 3 {
				held++
			}
		}
	}
	t.Logf("breaker: %d bots died at a golem spot, %d of them 3 times there in 2 h; %d golem deaths after 3 deaths of that bot in the 2 h before", len(golemBot), run3, held)

	// The worth: the deaths an hour the price implies by the recorded die/kill, against the recorded.
	price := defaultPrice
	for _, set := range []struct {
		name  string
		stays []stay
	}{{"golem", golem}, {"other lower", otherLower}} {
		for _, b := range [][2]float64{{0, 3.5}, {3.5, 8}, {8, 16}, {16, math.Inf(1)}} {
			var g golemSum
			var implied, share float64
			for _, s := range set.stays {
				if !s.modelled() || s.ratio() < b[0] || s.ratio() >= b[1] {
					continue
				}
				i, ok := reg.Index(s.Spot)
				if !ok {
					continue
				}
				atOne := deathsAtRatioOne
				if len(spots[i].Minions) > 0 {
					atOne = price.escorted
				}
				h := s.Minutes / 60
				g.add(s)
				implied += h * atOne / s.ratio()
				share += h * price.shareOn(&spots[i], true, s.ModelKill, s.ModelDie)
			}
			if g.h > 0 {
				t.Logf("worth, %-11s die/kill %4.1f to %4.1f: %6.1f h, implied %.2f deaths/h, recorded %.2f, share kept %.2f",
					set.name, b[0], b[1], g.h, implied/g.h, g.deaths/g.h, share/g.h)
			}
		}
	}
	for _, item := range sortedKeys(log.wants) {
		if w := log.wants[item]; w.n >= 50 {
			t.Logf("demand lines at golem spots: item %s, %d lines, price last %s", item, w.n, w.price)
		}
	}

	// 3. The candidate rules, each on the stays it would judge. The control is the stays it keeps,
	// standardised to the class and level of those it refuses.
	report := func(name string, judged []stay, refuses func(int, stay) bool) {
		var gone, kept []stay
		var golemGone, golemKept []stay
		for i, s := range judged {
			switch {
			case familyOf(s.Spot) == golemExcluded:
			case !refuses(i, s):
				kept = append(kept, s)
				if golemSpot(s.Spot) {
					golemKept = append(golemKept, s)
				}
			case golemSpot(s.Spot):
				golemGone = append(golemGone, s)
			default:
				gone = append(gone, s)
			}
		}
		t.Logf("%s, golem refused: %s; control: %s", name, sumStays(golemGone), matchedLine(golemGone, kept))
		t.Logf("%s, elsewhere refused: %s; control: %s", name, sumStays(gone), matchedLine(gone, kept))
		t.Logf("%s, golem kept: %s", name, sumStays(golemKept))
		others := slices.DeleteFunc(slices.Clone(kept), func(s stay) bool { return golemSpot(s.Spot) })
		for _, set := range []struct {
			name  string
			stays []stay
			lost  float64
		}{
			{"golem refused", golemGone, lostGolem.capped},
			{"golem kept", golemKept, lostGolem.capped},
			{"elsewhere refused", gone, lostOther.capped},
		} {
			g := sumStays(set.stays)
			if g.h <= 0 {
				continue
			}
			d, e, a, _ := matched(set.stays, others)
			t.Logf("%s, %s an hour of play: exp %.2fM, adena %.2fM; kept at other spots: exp %.2fM, adena %.2fM", name, set.name,
				perPlay(g.earned/g.h, g.deaths/g.h, set.lost)/1e6, perPlay(g.adena/g.h, g.deaths/g.h, set.lost)/1e6,
				perPlay(e, d, lostOther.capped)/1e6, perPlay(a, d, lostOther.capped)/1e6)
		}
		for _, place := range []string{golemFamily + "_03m1", "giran17_2322"} {
			at := func(s stay) bool { return s.Spot == place || familyOf(s.Spot) == place }
			var g golemSum
			for _, s := range slices.Concat(golemGone, gone) {
				if at(s) {
					g.add(s)
				}
			}
			t.Logf("%s, refused at %s: %s", name, place, g)
		}
	}
	paths := make(map[int]string, len(lower))
	for i, s := range lower {
		paths[i] = log.path(s)
	}
	for _, g := range gears {
		report(fmt.Sprintf("a. reading on every lower claim, %s", g.name), lower, func(i int, _ stay) bool { return g.of(fits[i]) < 1 })
		for _, k := range []float64{1, 1.25, 1.5, 2} {
			report(fmt.Sprintf("b. demand claim at %.2f of the reading's bar, %s", k, g.name), lower,
				func(i int, _ stay) bool { return paths[i] == "demand" && g.of(fits[i]) < k })
		}
	}
	for _, r := range []barRule{
		{name: "c. maker bar, 2 deaths an hour", perHour: 2},
		{name: "c. maker bar, 3 deaths an hour", perHour: 3},
		{name: "c. family bar, 2 deaths an hour", perHour: 2, family: true},
		{name: "c. family bar, 3 deaths an hour", perHour: 3, family: true},
		{name: "c. maker bar, 15 kills a death", kills: 15},
		{name: "c. family bar, 15 kills a death", kills: 15, family: true},
	} {
		records := barEvents(r, log.deaths, all)
		report(r.name, solo, func(_ int, s stay) bool { return r.bars(records[r.key(s.Spot)], s.Level, s.Start) })
	}

	// 4. Where the reading refuses too much: families whose refused lower stays died no more than the
	// stays it passes, for the same class and level.
	var passed []stay
	refused := make(map[string][]stay)
	for i, s := range lower {
		switch {
		case familyOf(s.Spot) == golemExcluded:
		case fits[i].ref >= 1:
			passed = append(passed, s)
		default:
			refused[familyOf(s.Spot)] = append(refused[familyOf(s.Spot)], s)
		}
	}
	type over struct {
		name    string
		g       golemSum
		control float64
	}
	var overs []over
	var hours, overHours float64
	for name, list := range refused {
		g := sumStays(list)
		hours += g.h
		d, _, _, covered := matched(list, passed)
		if g.h >= 1 && covered > 0 && g.deaths/g.h <= d {
			overs, overHours = append(overs, over{name, g, d}), overHours+g.h
		}
	}
	slices.SortFunc(overs, func(a, b over) int { return cmp.Or(cmp.Compare(b.g.h, a.g.h), cmp.Compare(a.name, b.name)) })
	t.Logf("reading refuses lower stays of %d families (%.0f h); %d of them (%.0f h) died no more than the passed stays of their class and level", len(refused), hours, len(overs), overHours)
	for _, o := range overs[:min(len(overs), 8)] {
		t.Logf("  %s: %.1f h, %.2f deaths/h, control %.2f", o.name, o.g.h, o.g.deaths/o.g.h, o.control)
	}
	t.Logf("  giran17_2322 refused: %s", sumStays(refused["giran17_2322"]))
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

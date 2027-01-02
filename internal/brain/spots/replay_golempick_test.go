package spots

import (
	"bufio"
	"cmp"
	"encoding/json"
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

// The pick replay of #1660 (docs/unfamiliar-spot-deaths.md, "The golem mines: the pick replay"):
// the two candidates #1751 left, the spot table's price (FE3b) and the neighbor reading's margin
// at 1.5 and 2 times its bar, over the picks of one night's solo stays.
//
// For each stay of the new brain it replays the pick from the stay's place (golemPick) by the rule
// that ran, the control, and by each candidate, with the spots other stays hold at the stay's start
// taken as a claim would ("free first") or left out ("held left out"). The demand is the run's
// `hunt: demand spot` lines: every solo bot hunts the items claimed in the golemPickWant before the
// stay's start, each at the median price its lines asked, on a ledger built from those prices.
// Where a candidate takes another spot, both spots are judged by what other bots within 2 levels
// made there, of the class or restated as the class's (pickRecords): exp, adena, deaths, and the
// same an hour of play at two costs of a death (pickSide). It measures; no rule of the bot's reads
// it.
//
// Settings ending "own gear" read the demand claim's bar by the stay's own recorded die/kill (the
// replay's mean reading at the stay's spot over the recorded one scales the bar, the control's
// too), "reference gear" by the replay's stand-in gear. The spot table is fed causally, in 5-minute
// parts of the night's solo stays, as stayFeed feeds it, each stay's deaths at its end.
//
// It skips without BOT_DATAPACK_XML and BOT_GOLEMPICK_RUN (a run directory with outcomes.jsonl,
// ui.log.final and bots-final.json). It logs aggregates and spot names only.
//
//	BOT_DATAPACK_XML=... BOT_GOLEMPICK_RUN=/mnt/e/acis-bots/logs/run-db26cd5-night7 go test ./internal/brain/spots -run 'TestReplayGolemPick$' -v

// golemPickDeath is the seconds a death costs at the low end of the range: the price of a death
// in use (defaultDeathSeconds).
const golemPickDeath = defaultDeathSeconds

// golemPickHours is the least hours of other bots' stays a spot's record holds to count.
const golemPickHours = .5

// golemPickWant is how long before a stay's start an item claimed by a demand claim counts as
// wanted at it.
const golemPickWant = time.Hour

// demandLine is one `hunt: demand spot` line.
type demandLine struct {
	at    time.Time
	item  int32
	price int64
}

// readDemandLines streams r for the demand lines, in the log's order, which is that of their times.
func readDemandLines(r io.Reader) ([]demandLine, error) {
	var out []demandLine
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		line := sc.Text()
		if golemField(line, "msg") != "hunt: demand spot" {
			continue
		}
		stamp, _, _ := strings.Cut(strings.TrimPrefix(line, "time="), " ")
		at, err := time.Parse(time.RFC3339Nano, stamp)
		item, ierr := strconv.Atoi(golemField(line, "item"))
		price, perr := strconv.ParseInt(golemField(line, "price"), 10, 64)
		if err != nil || ierr != nil || perr != nil {
			continue
		}
		out = append(out, demandLine{at, int32(item), price})
	}
	return out, sc.Err()
}

// medianPrices are the median price each item's lines asked.
func medianPrices(lines []demandLine) map[int32]int64 {
	by := make(map[int32][]int64)
	for _, l := range lines {
		by[l.item] = append(by[l.item], l.price)
	}
	out := make(map[int32]int64, len(by))
	for item, prices := range by {
		slices.Sort(prices)
		out[item] = prices[len(prices)/2]
	}
	return out
}

// openWants are the items of the lines within golemPickWant before at (the lines in time order),
// the 2 seconds after it included: a stay's own claim line is written beside its start.
func openWants(lines []demandLine, at time.Time) map[int32]int64 {
	first, _ := slices.BinarySearchFunc(lines, at.Add(-golemPickWant), func(l demandLine, t time.Time) int { return l.at.Compare(t) })
	out := make(map[int32]int64)
	for _, l := range lines[first:] {
		if l.at.After(at.Add(2 * time.Second)) {
			break
		}
		out[l.item] = l.price
	}
	return out
}

// wantSource is market's wantSources: sp has a monster that drops one of wants (a spoiling bot's
// spoil drops are left out).
func (s *Spots) wantSource(sp *datapack.Spot, wants map[int32]int64) bool {
	for _, mob := range sp.Monsters {
		for _, d := range s.travel().Drops()[mob.NPCID] {
			if _, ok := wants[d.Item()]; ok && !d.Spoil() {
				return true
			}
		}
	}
	return false
}

// golemPickLevels is how far from the bot's level a stay or a death of the record may be.
const golemPickLevels = 2

// barFits is readFits at bar times the bot's margin.
func (s *Spots) barFits(sp *datapack.Spot, bar float64, now time.Time) bool {
	margin, kill, die, ok := s.readOdds(sp, now)
	return !ok || die >= bar*margin*kill
}

// golemPick is claimSpot's pick of a solo bot hunting wants and standing where stay b was, as
// replayPick has it, with claimLower's tiers (lowerTierOf), the claims of the registry and the bars
// the candidates move: a demand spot is taken only where the reading leaves bar times the bot's margin, and
// claimLower ranks the spots the reading fails at tier times the margin last. The claim of a pick
// with no spot under its cap goes past the caps when over is set. It gives the claim back. The
// path is "own", "demand", "lower" or "none" (no spot to claim). No route is asked: the live
// claim may refuse the spot for its walk (routeKeeps) and asks known risky walks last (riskyLast).
func golemPick(s *Spots, spots []datapack.Spot, b stay, now time.Time, wants map[int32]int64, bar, tier float64, over bool) (int, string) {
	level := int(b.Level)
	far := float64(max(s.p.Spots.MaxTravel, s.p.Spots.Wander))
	over = over && s.p.Spots.Overflow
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
			if s.wantSource(sp, wants) && s.barFits(sp, bar, now) {
				low = append(low, c)
			}
		}
	}
	r := s.registry()
	// claimLow is claimLowerBy over cands, sorted: it keeps cands' own order for the caller.
	claimLow := func(cands []Cand, hunt map[int]float64) (int, bool) {
		tierOf := func(i int) int {
			if s.barFits(s.spotAt(i), tier, now) {
				return 0
			}
			return 1
		}
		cands = slices.Clone(cands)
		s.sortLower(cands, tierOf, hunt)
		order := make([]int, len(cands))
		for k, c := range cands {
			order[k] = c.I
		}
		i, ok := claimParts(order, tierOf, func(part []int) (int, bool) { return r.ClaimTiers(part, 1) })
		if !ok && over {
			i, ok = claimParts(order, tierOf, func(part []int) (int, bool) { return r.ClaimOverN(part, 1) })
		}
		return i, ok
	}
	taken := func(i int, path string) (int, string) {
		r.ReleaseN(i, 1)
		return i, path
	}
	all := slices.Concat(own, low)
	if s.allThin(all, now) && len(lower) > 0 {
		hunt := s.lowerWorth(lower, now)
		paying := slices.DeleteFunc(slices.Clone(lower), func(c Cand) bool { return hunt[c.I] <= 0 })
		if len(paying) > 0 {
			if i, ok := claimLow(paying, hunt); ok {
				return taken(i, "lower")
			}
		}
	}
	if len(all) > 0 {
		order, _ := s.claimOrderWants(all, s.wantSpots(low), now)
		isLow := func(i int) bool { return slices.ContainsFunc(low, func(c Cand) bool { return c.I == i }) }
		if i, ok := r.ClaimN(order, 1); ok {
			if isLow(i) {
				return taken(i, "demand")
			}
			return taken(i, "own")
		}
		// claimSpot with every spot full: past the cap at one of its level, never a demand spot.
		if len(own) > 0 {
			if over {
				if i, ok := r.ClaimOverN(slices.DeleteFunc(order, isLow), 1); ok {
					return taken(i, "own")
				}
			}
			return 0, "none"
		}
	}
	if len(lower) > 0 {
		if i, ok := claimLow(lower, s.lowerWorth(lower, now)); ok {
			return taken(i, "lower")
		}
	}
	return 0, "none"
}

// tableFeed is one feed of the spot table (stayFeed).
type tableFeed struct {
	at            time.Time
	spot          string
	level         int32
	role          botclient.Role
	hours, deaths float64
}

// tableFeedPart is how often a stay feeds the table (tableFeedEvery).
const tableFeedPart = 5 * time.Minute

// tableFeeds are the feeds of stays, in time order: those solo and not earning, every
// tableFeedPart of them and at their end, their deaths at the end (the record does not time them).
func tableFeeds(stays []stay) []tableFeed {
	var out []tableFeed
	for _, s := range stays {
		if s.Party > 1 || s.Earning {
			continue
		}
		role := botclient.RoleDamage
		if s.Role == "support" {
			role = botclient.RoleSupport
		}
		left := time.Duration(s.Minutes * float64(time.Minute))
		for at := s.Start; ; {
			part := min(left, tableFeedPart)
			left -= part
			at = at.Add(part)
			f := tableFeed{at: at, spot: s.Spot, level: s.Level, role: role, hours: part.Hours()}
			if left <= 0 {
				f.deaths = float64(s.Deaths)
				out = append(out, f)
				break
			}
			out = append(out, f)
		}
	}
	slices.SortStableFunc(out, func(a, b tableFeed) int { return a.at.Compare(b.at) })
	return out
}

// pickFarm is a stay of the record with the bot that farmed it.
type pickFarm struct {
	stay
	account string
}

// pickRecords are what the night's bots made by spot: its solo stays, not beside and not earning,
// and the deaths of bots whose last claim it was (golemLog.own), on the way there too; and by
// class and golemBand levels over every spot (cells).
type pickRecords struct {
	stays map[string][]pickFarm
	died  map[string][]golemDeath
	cells map[pickCell]pickRate
}

// pickCell is a class and golemBand levels.
type pickCell struct{ class, band int32 }

func cellOf(class, level int32) pickCell { return pickCell{class, level / golemBand} }

// newPickRecords are the records of stays, those with no route line to name their bot left out,
// and deaths.
func newPickRecords(stays []stay, log golemLog, deaths []golemDeath) pickRecords {
	r := pickRecords{stays: make(map[string][]pickFarm), died: make(map[string][]golemDeath), cells: make(map[pickCell]pickRate)}
	hours := make(map[pickCell]float64)
	for _, s := range stays {
		if s.Party > 1 || s.Beside || s.Earning {
			continue
		}
		c, ok, _ := log.claim(s)
		if !ok {
			continue
		}
		r.stays[s.Spot] = append(r.stays[s.Spot], pickFarm{s, c.account})
		k := cellOf(s.Class, s.Level)
		sum := r.cells[k]
		sum.exp += s.Exp
		sum.adena += s.Adena
		sum.deaths += float64(s.Deaths)
		r.cells[k] = sum
		hours[k] += s.Minutes / 60
	}
	died := make(map[pickCell]float64)
	for _, d := range deaths {
		r.died[d.spot] = append(r.died[d.spot], d)
		died[cellOf(d.class, d.level)]++
	}
	for k, sum := range r.cells {
		h := hours[k]
		if h <= 0 {
			delete(r.cells, k)
			continue
		}
		r.cells[k] = pickRate{sum.exp / h, sum.adena / h, sum.deaths / h, max(sum.deaths, died[k]) / h}
	}
	return r
}

// pickView is which of the record's stays and deaths count: adjusted takes every class's and
// restates them as the replayed bot's (at), after only those that came after the replayed stay's
// start, which the spot table was not fed.
type pickView struct{ adjusted, after bool }

// pickRate is what a record did an hour of its stays: deaths are those in the stay records,
// allDeaths the died lines (no fewer than deaths).
type pickRate struct{ exp, adena, deaths, allDeaths float64 }

// at is the record of spot for the bot of stay b, its own account's stays and deaths left out;
// false under golemPickHours of stays. Adjusted, every class's stays are taken, and each figure
// is the spot's over what the same stays' classes did in that time everywhere (cells), times what
// b's class did everywhere: the spot against the others, on b's class's scale. Adjusted with no
// cell for b's class is no record.
func (r pickRecords) at(spot string, b stay, account string, v pickView) (pickRate, bool) {
	counts := func(who string, class, level int32, at time.Time) bool {
		return who != account && (v.adjusted || class == b.Class) &&
			level >= b.Level-golemPickLevels && level <= b.Level+golemPickLevels && (!v.after || at.After(b.Start))
	}
	var h, died float64
	var sum, expected pickRate
	for _, s := range r.stays[spot] {
		if counts(s.account, s.Class, s.Level, s.Start) {
			part := s.Minutes / 60
			h += part
			sum.exp += s.Exp
			sum.adena += s.Adena
			sum.deaths += float64(s.Deaths)
			c := r.cells[cellOf(s.Class, s.Level)]
			expected.exp += part * c.exp
			expected.adena += part * c.adena
			expected.deaths += part * c.deaths
			expected.allDeaths += part * c.allDeaths
		}
	}
	if h < golemPickHours {
		return pickRate{}, false
	}
	for _, d := range r.died[spot] {
		if counts(d.account, d.class, d.level, d.at) {
			died++
		}
	}
	all := max(sum.deaths, died)
	if !v.adjusted {
		return pickRate{sum.exp / h, sum.adena / h, sum.deaths / h, all / h}, true
	}
	c, ok := r.cells[cellOf(b.Class, b.Level)]
	if !ok {
		return pickRate{}, false
	}
	scaled := func(got, want, mine float64) float64 {
		if want <= 0 {
			return 0
		}
		return got / want * mine
	}
	out := pickRate{
		scaled(sum.exp, expected.exp, c.exp), scaled(sum.adena, expected.adena, c.adena),
		scaled(sum.deaths, expected.deaths, c.deaths), scaled(all, expected.allDeaths, c.allDeaths),
	}
	out.allDeaths = max(out.allDeaths, out.deaths)
	return out, true
}

// low is a rate x of stay time as a rate of an hour of play at the low cost of a death: the
// stays' deaths at golemPickDeath seconds each.
func (r pickRate) low(x float64) float64 { return perPlay(x, r.deaths, golemPickDeath) }

// high is x an hour of play at the high cost: every died line at gap seconds, the time a death
// was measured to take.
func (r pickRate) high(x, gap float64) float64 { return perPlay(x, r.allDeaths, gap) }

// pickSide adds the records of the spots of one side of the picks, each weighted by the replayed
// stay's hours.
type pickSide struct{ h, exp, adena, deaths, allDeaths, highSecs float64 }

func (a *pickSide) add(h float64, r pickRate, gap float64) {
	a.h += h
	a.exp += h * r.exp
	a.adena += h * r.adena
	a.deaths += h * r.deaths
	a.allDeaths += h * r.allDeaths
	a.highSecs += h * r.allDeaths * gap
}

// play are x's rates an hour of play at the low and the high cost of a death.
func (a pickSide) play(x float64) (low, high float64) {
	if a.h <= 0 {
		return 0, 0
	}
	return x / (a.h + a.deaths*golemPickDeath/3600), x / (a.h + a.highSecs/3600)
}

func (a pickSide) String() string {
	if a.h <= 0 {
		return "none"
	}
	el, eh := a.play(a.exp)
	al, ah := a.play(a.adena)
	return fmt.Sprintf("exp %.2fM, adena %.2fM, deaths %.2f (all %.2f) a stay hour; an hour of play exp %.2f to %.2fM, adena %.2f to %.2fM",
		a.exp/a.h/1e6, a.adena/a.h/1e6, a.deaths/a.h, a.allDeaths/a.h, el/1e6, eh/1e6, al/1e6, ah/1e6)
}

// better says which of a pick's two spots paid more of x an hour of play at both costs of a
// death: 0 the control's, 1 the candidate's, 2 neither at both.
func better(control, cand pickRate, x func(pickRate) float64, gap, candGap float64) int {
	lo, lc := control.low(x(control)), cand.low(x(cand))
	ho, hc := control.high(x(control), gap), cand.high(x(cand), candGap)
	switch {
	case lo > lc && ho > hc:
		return 0
	case lc > lo && hc > ho:
		return 1
	}
	return 2
}

// pickCompare is the moved picks of a candidate judged by one view of the record.
type pickCompare struct {
	noControl, noCand, both int
	control, cand           pickSide
	// exp and adena count better's three answers, expHours their hours.
	exp, adena [3]int
	expHours   [3]float64
}

// add judges a moved pick of h stay hours; okControl and okCand say which spot has a record.
func (c *pickCompare) add(h float64, control, cand pickRate, okControl, okCand bool, gap, candGap float64) {
	if !okControl {
		c.noControl++
	}
	if !okCand {
		c.noCand++
	}
	if !okControl || !okCand {
		return
	}
	c.both++
	c.control.add(h, control, gap)
	c.cand.add(h, cand, candGap)
	e := better(control, cand, func(r pickRate) float64 { return r.exp }, gap, candGap)
	c.exp[e]++
	c.expHours[e] += h
	c.adena[better(control, cand, func(r pickRate) float64 { return r.adena }, gap, candGap)]++
}

// pickViews are the views every moved pick is judged by: the same class is what #1660 asks for and
// is thin, so the figures are by the class-adjusted one.
var pickViews = []struct {
	name string
	view pickView
}{
	{"same class", pickView{}},
	{"class-adjusted", pickView{adjusted: true}},
	{"class-adjusted, after the pick", pickView{adjusted: true, after: true}},
}

// pickKept is the view the picks left alone are read by.
const pickKept = 1

// pickReport is one candidate's picks of a group: the control's spot golem or not.
type pickReport struct {
	n, moved     int
	hours, moveH float64
	// lost are the control's picks the candidate has no spot for, gained the other way.
	lost, gained int
	paths        map[string]int
	dest         map[string]int
	views        []pickCompare
	// kept are the records of the spots of the picks the candidate leaves, unrecorded the
	// picks of them with none.
	kept       pickSide
	unrecorded int
}

func newPickReport() *pickReport {
	return &pickReport{paths: map[string]int{}, dest: map[string]int{}, views: make([]pickCompare, len(pickViews))}
}

// toGolems are the moves of dest that end at a golem spot.
func toGolems(dest map[string]int) (n int) {
	for spot, c := range dest {
		if golemSpot(spot) {
			n += c
		}
	}
	return n
}

// topCounts are the n largest of m.
func topCounts(m map[string]int, n int) string {
	keys := slices.SortedFunc(maps.Keys(m), func(a, b string) int { return cmp.Or(cmp.Compare(m[b], m[a]), cmp.Compare(a, b)) })
	var out []string
	for _, k := range keys[:min(n, len(keys))] {
		out = append(out, fmt.Sprintf("%s %d", k, m[k]))
	}
	return strings.Join(out, ", ")
}

func (r *pickReport) log(t *testing.T, name string) {
	t.Helper()
	t.Logf("%s: %d picks, %.0f h; moved %d, %.0f h; no spot for %d (gained %d); paths %s",
		name, r.n, r.hours, r.moved, r.moveH, r.lost, r.gained, topCounts(r.paths, 8))
	t.Logf("%s, moved to: %d spots, %d picks to golem spots: %s", name, len(r.dest), toGolems(r.dest), topCounts(r.dest, 6))
	for i, c := range r.views {
		t.Logf("%s, %s: both recorded %d (no record: control %d, candidate %d); control %s; candidate %s",
			name, pickViews[i].name, c.both, c.noControl, c.noCand, c.control, c.cand)
		t.Logf("%s, %s: paid more an hour of play at both costs, control/candidate/neither: exp %d/%d/%d (%.0f/%.0f/%.0f h), adena %d/%d/%d",
			name, pickViews[i].name, c.exp[0], c.exp[1], c.exp[2], c.expHours[0], c.expHours[1], c.expHours[2], c.adena[0], c.adena[1], c.adena[2])
	}
	t.Logf("%s, left where they are (%s): %s (%d with no record)", name, pickViews[pickKept].name, r.kept, r.unrecorded)
}

// golemPickSetting is a rule the picks are replayed by.
type golemPickSetting struct {
	name string
	// own reads the demand bar by the stay's own die/kill, else by the reference gear.
	own bool
	// bar is the demand claim's multiple of the reading's bar.
	bar float64
	// table is the spot table's price of a death in hours; 0 for no table.
	table float64
}

func TestReplayGolemPick(t *testing.T) {
	xml, run := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_GOLEMPICK_RUN")
	if xml == "" || run == "" {
		t.Skip("BOT_DATAPACK_XML or BOT_GOLEMPICK_RUN not set")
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

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	lines, err := readDemandLines(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) == 0 {
		t.Fatal("no demand line")
	}
	// The ledger of the board's wants, each at its median price: what huntWants prices a want by.
	market := botclient.NewStoreRegistry(nil, tm, 1, 0)
	var pieces []botclient.WantPiece
	for item, price := range medianPrices(lines) {
		var piece botclient.WantPiece
		piece.SetItem(item)
		piece.SetUnits(1)
		piece.SetPrice(price)
		pieces = append(pieces, piece)
	}
	slices.SortFunc(pieces, func(a, b botclient.WantPiece) int { return cmp.Compare(a.Item(), b.Item()) })
	market.SetWants(1, pieces)
	runLedgerOnce(t, market)
	var hunted int
	for _, p := range pieces {
		if market.Ledger().HuntWorth(p.Item()) > 0 {
			hunted++
		}
	}
	reg.SetDemand(botclient.DefaultDemand())
	t.Logf("%d demand lines, %d items, %d with a hunt worth on the ledger", len(lines), len(pieces), hunted)

	all := recorded(readAllStays(t, filepath.Join(run, "outcomes.jsonl")), "new")
	own := log.own()
	records := newPickRecords(all, log, own)

	// The time a death takes, measured as TestReplayGolem does: from a died line to the bot's next
	// stay or death, at the golem mines and at every other spot.
	starts, _, _ := log.starts(all)
	diedAt := make(map[string][]time.Time)
	for _, d := range log.deaths {
		diedAt[d.account] = append(diedAt[d.account], d.at)
	}
	for _, times := range diedAt {
		slices.SortFunc(times, time.Time.Compare)
	}
	var golemDead, otherFrom []golemFrom
	for _, d := range own {
		switch x := (golemFrom{d.account, d.at}); {
		case golemSpot(d.spot):
			golemDead = append(golemDead, x)
		case familyOf(d.spot) != golemExcluded:
			otherFrom = append(otherFrom, x)
		}
	}
	golemLostGap, otherLostGap := gapOf(golemLost(golemDead, starts, diedAt)), gapOf(golemLost(otherFrom, starts, diedAt))
	gapAt := func(spot string) float64 {
		if golemSpot(spot) {
			return golemLostGap.capped
		}
		return otherLostGap.capped
	}
	// The measured price the second table setting charges: the capped means, weighted by deaths.
	measured := (golemLostGap.capped*float64(golemLostGap.n) + otherLostGap.capped*float64(otherLostGap.n)) /
		float64(max(golemLostGap.n+otherLostGap.n, 1))
	t.Logf("seconds after a death: golem %s; other spots %s; low end %.0f, table at the measured price %.0f",
		golemLostGap, otherLostGap, float64(golemPickDeath), measured)

	var replayed []stay
	for _, s := range all {
		if s.Party <= 1 && !s.Beside && !s.Earning && s.modelled() && s.Margin > 0 && familyOf(s.Spot) != golemExcluded {
			replayed = append(replayed, s)
		}
	}
	slices.SortStableFunc(replayed, func(a, b stay) int { return a.Start.Compare(b.Start) })

	defHours := float64(botclient.DefaultDeathHours)
	settings := []golemPickSetting{
		{"control, own gear", true, 1, 0},
		{"control, reference gear", false, 1, 0},
		{"bar 1.5, own gear", true, 1.5, 0},
		{"bar 2, own gear", true, 2, 0},
		{"bar 1.5, reference gear", false, 1.5, 0},
		{"bar 2, reference gear", false, 2, 0},
		{fmt.Sprintf("table at %.2f h, own gear", defHours), true, 1, defHours},
		{fmt.Sprintf("table at %.2f h, own gear", measured/3600), true, 1, measured / 3600},
	}
	const controls = 2
	// control is the setting the candidate of setting k is held against.
	control := func(k int) int {
		if settings[k].own {
			return 0
		}
		return 1
	}
	tables := make([]*botclient.SpotTable, len(settings))
	for k, set := range settings {
		if set.table > 0 {
			tables[k] = botclient.NewSpotTable(set.table)
		}
	}
	feeds, fed := tableFeeds(all), 0

	modes := []string{"free first", "held left out"}
	groups := []string{"golem", "elsewhere", "all"}
	reports := make(map[[3]int]*pickReport)
	for m := range modes {
		for k := controls; k < len(settings); k++ {
			for g := range groups {
				reports[[3]int{m, k, g}] = newPickReport()
			}
		}
	}
	// where counts the control's picks against the stay's spot: the fidelity of the replay.
	where := make(map[string]map[string]int)
	var noScale, landedExcluded int
	var golemFactor, otherFactor []float64
	for _, b := range replayed {
		for ; fed < len(feeds) && !feeds[fed].at.After(b.Start); fed++ {
			f := feeds[fed]
			i, ok := index[f.spot]
			if !ok {
				continue
			}
			for _, table := range tables {
				if table != nil {
					table.Feed(i, f.level, f.role, f.hours, f.deaths, f.at)
				}
			}
		}
		s, cfg, _, _ := replayBot(b, tm, reg)
		var account string
		claim, joined, _ := log.claim(b)
		if joined {
			account = claim.account
		}
		wants := openWants(lines, b.Start)
		cfg.Market = market
		s.Hooks().DemandWants = func(time.Time) map[int32]int64 { return wants }
		now := b.Start
		opened := s.openFights(now)
		scale := 1.0
		if c, ok := calibrate(s, b, spots, now); ok && c.margin > 0 {
			scale = (c.die / c.kill) / b.ratio()
		} else {
			noScale++
		}
		h := b.Minutes / 60
		for m := range modes {
			full := m == 1
			taken := hold(reg, index, all, b, full)
			picks := make([]int, len(settings))
			paths := make([]string, len(settings))
			for k, set := range settings {
				gear := 1.0
				if set.own {
					gear = scale
				}
				cfg.SpotTable = tables[k]
				picks[k], paths[k] = golemPick(s, spots, b, now, wants, set.bar*gear, gear, !full)
				cfg.SpotTable = nil
			}
			name := fmt.Sprintf("%s, own gear, %s claim", modes[m], cmp.Or(claim.kind, "unjoined"))
			if golemSpot(b.Spot) {
				name += " of a golem spot"
			}
			if where[name] == nil {
				where[name] = map[string]int{}
			}
			switch {
			case paths[0] == "none":
				where[name]["no spot"]++
			case spots[picks[0]].Maker == b.Spot:
				where[name]["the stay's spot"]++
			case familyOf(spots[picks[0]].Maker) == familyOf(b.Spot):
				where[name]["another maker of its family"]++
			default:
				where[name]["elsewhere"]++
			}
			for k := controls; k < len(settings); k++ {
				c := control(k)
				var from, to string
				if paths[c] != "none" {
					from = spots[picks[c]].Maker
				}
				if paths[k] != "none" {
					to = spots[picks[k]].Maker
				}
				group := 1
				if golemSpot(from) {
					group = 0
					if m == 0 && settings[k].table == defHours {
						golemFactor = append(golemFactor, tables[k].Factors([]int{picks[c]}, b.Level, s.p.Role, now)[0])
					}
				} else if m == 0 && settings[k].table == defHours && from != "" {
					otherFactor = append(otherFactor, tables[k].Factors([]int{picks[c]}, b.Level, s.p.Role, now)[0])
				}
				if m == 0 && familyOf(to) == golemExcluded && from != to {
					landedExcluded++
				}
				for _, g := range []int{group, 2} {
					r := reports[[3]int{m, k, g}]
					r.n++
					r.hours += h
					if from == to {
						if rate, ok := records.at(from, b, account, pickViews[pickKept].view); ok {
							r.kept.add(h, rate, gapAt(from))
						} else if from != "" {
							r.unrecorded++
						}
						continue
					}
					r.moved++
					r.moveH += h
					r.paths[paths[c]+">"+paths[k]]++
					switch {
					case to == "":
						r.lost++
						continue
					case from == "":
						r.gained++
						continue
					}
					r.dest[to]++
					for v := range pickViews {
						was, okWas := records.at(from, b, account, pickViews[v].view)
						moved, okMoved := records.at(to, b, account, pickViews[v].view)
						r.views[v].add(h, was, moved, okWas, okMoved, gapAt(from), gapAt(to))
					}
				}
			}
			for i, n := range taken {
				reg.ReleaseN(i, n)
			}
		}
		s.closeFights(opened)
	}

	t.Logf("%d picks replayed; no gear scale for %d; moved to %s (free first): %d",
		len(replayed), noScale, golemExcluded, landedExcluded)
	for _, name := range slices.Sorted(maps.Keys(where)) {
		t.Logf("control's pick, %s: %s", name, topCounts(where[name], 5))
	}
	t.Logf("table at %.2f h, factor of the control's spot, p10/p50/p90: golem %.2f/%.2f/%.2f (%d picks), other %.2f/%.2f/%.2f",
		defHours, quantile(golemFactor, .1), quantile(golemFactor, .5), quantile(golemFactor, .9), len(golemFactor),
		quantile(otherFactor, .1), quantile(otherFactor, .5), quantile(otherFactor, .9))
	for m, mode := range modes {
		for k := controls; k < len(settings); k++ {
			for g, group := range groups {
				reports[[3]int{m, k, g}].log(t, fmt.Sprintf("%s, %s, %s", mode, settings[k].name, group))
			}
		}
	}
}

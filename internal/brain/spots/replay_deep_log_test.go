package spots_test

// What TestReplayPartyDeep reads of a run beyond the near replay's (replay_partylog_test.go): every
// claim line with its kind and straight-line length, the deaths, the no-spot lines of a leader, the
// join of a long-held stay to its claim, and the split of the hours a party stayed far under its
// leader (#1745).

import (
	"bufio"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// deepBins are the gaps of a party stay, its leader's level less the spot's highest monster (#1745).
var deepBins = []string{"<18", "18-23", "24-29", "30-35", "36-45", "46+"}

// farUnder is the gap of the stays #1745 wants fewer of.
const farUnder = 36

func deepBin(gap int) string {
	for i, top := range []int{18, 24, 30, farUnder, 46} {
		if gap < top {
			return deepBins[i]
		}
	}
	return deepBins[len(deepBins)-1]
}

// The line bins of a claim's walk, in world units of straight line: the persona's MaxTravel parts the
// second from the third.
var lineBins = []string{"<=10k", "10-20k", "20-40k", ">40k"}

func lineBin(line float64) int {
	for i, top := range []float64{10000, 20000, 40000} {
		if line <= top {
			return i
		}
	}
	return len(lineBins) - 1
}

type deepRoute struct {
	at          time.Time
	maker, kind string
	level       int32
	line        float64
}

type deepDeath struct {
	at     time.Time
	spot   string
	ofSpot bool
}

// noSpotLine is a leader's "no spot of its band in reach, no trip".
type noSpotLine struct {
	at     time.Time
	lo, hi int32
}

type deepAccount struct {
	// routes are the claims kept, and asked every claim line, the refused ones too: each says how
	// far its spot lay from the bot.
	routes []deepRoute
	asked  []deepRoute
	deaths []deepDeath
	noSpot []noSpotLine
}

// readDeep is each account's claim lines, deaths and no-spot lines, in the log's order.
func readDeep(r io.Reader) (map[string]*deepAccount, error) {
	out := make(map[string]*deepAccount)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		line := sc.Text()
		name := logField(line, "account")
		if name == "" {
			continue
		}
		stamp, _, _ := strings.Cut(strings.TrimPrefix(line, "time="), " ")
		at, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			continue
		}
		a := out[name]
		if a == nil {
			a = &deepAccount{}
			out[name] = a
		}
		switch logField(line, "msg") {
		case "spots: route":
			level, _ := strconv.Atoi(logField(line, "char_level"))
			length, _ := strconv.Atoi(logField(line, "line"))
			r := deepRoute{at, logField(line, "maker"), logField(line, "kind"), int32(level), float64(length)}
			a.asked = append(a.asked, r)
			if !strings.HasPrefix(logField(line, "answer"), "refused") && !strings.HasPrefix(logField(line, "answer"), "held") {
				a.routes = append(a.routes, r)
			}
		case "bot: died":
			if logField(line, "entered_dead") != "true" {
				a.deaths = append(a.deaths, deepDeath{at, logField(line, "spot"), logField(line, "npc_of_spot") == "true"})
			}
		case "party leader: no spot of its band in reach, no trip":
			lo, _ := strconv.Atoi(logField(line, "lo"))
			hi, _ := strconv.Atoi(logField(line, "hi"))
			a.noSpot = append(a.noSpot, noSpotLine{at, int32(lo), int32(hi)})
		}
	}
	return out, sc.Err()
}

// routeBefore is the account's last claim at or before at.
func (a *deepAccount) routeBefore(at time.Time) (deepRoute, int, bool) {
	i, _ := slices.BinarySearchFunc(a.routes, at.Add(time.Nanosecond), func(r deepRoute, t time.Time) int { return r.at.Compare(t) })
	if i == 0 {
		return deepRoute{}, 0, false
	}
	return a.routes[i-1], i - 1, true
}

// linesNear are the account's claim lines within span of at.
func (a *deepAccount) linesNear(at time.Time, span time.Duration) []deepRoute {
	i, _ := slices.BinarySearchFunc(a.asked, at.Add(-span), func(r deepRoute, t time.Time) int { return r.at.Compare(t) })
	j, _ := slices.BinarySearchFunc(a.asked, at.Add(span+time.Nanosecond), func(r deepRoute, t time.Time) int { return r.at.Compare(t) })
	return a.asked[i:j]
}

// The widest a held spot's claim is from a stay it holds: a leader of a wide band keeps its spot for
// hours and writes no new line, and gains levels meanwhile.
const (
	deepKept   = 12 * time.Hour
	deepLevels = 4
)

type deepJoin struct {
	account string
	route   deepRoute
	index   int
	// preParty is a claim made before the leader led anyone.
	preParty bool
}

// joinDeep is the leader whose claim the party stay is: it leads at the stay's start, its class is
// the stay's and its last claim line then is the stay's spot. A line under claimFresh is preferred;
// with more than one leader left the stay is ambiguous.
func joinDeep(s pstay, accounts map[string]*account, deep map[string]*deepAccount, class map[string]int32) (j deepJoin, ok, ambiguous bool) {
	var all, fresh []deepJoin
	start := s.Start.Add(2 * time.Second)
	for name, a := range accounts {
		d := deep[name]
		if class[name] != s.Class || d == nil || len(a.membersAt(start)) == 0 {
			continue
		}
		r, i, found := d.routeBefore(start)
		if !found || r.maker != s.Spot || s.Level < r.level || s.Level-r.level > deepLevels || start.Sub(r.at) > deepKept {
			continue
		}
		x := deepJoin{name, r, i, len(a.membersAt(r.at)) == 0}
		all = append(all, x)
		if start.Sub(r.at) <= claimFresh {
			fresh = append(fresh, x)
		}
	}
	switch {
	case len(fresh) == 1:
		return fresh[0], true, false
	case len(all) == 1:
		return all[0], true, false
	}
	return deepJoin{}, false, len(all) > 1
}

// walkDeaths are the deaths on the way of claim i of d: within the line's length at 100 units a
// second and a minute, and before the next claim, of that claim's spot and not by a monster of it
// (docs/unfamiliar-spot-deaths.md, "deaths by walk").
func walkDeaths(d *deepAccount, i int) (n int) {
	r := d.routes[i]
	end := r.at.Add(time.Duration(r.line/100*float64(time.Second)) + time.Minute)
	if i+1 < len(d.routes) && d.routes[i+1].at.Before(end) {
		end = d.routes[i+1].at
	}
	for _, x := range d.deaths {
		if !x.at.Before(r.at) && x.at.Before(end) && x.spot == r.maker && !x.ofSpot {
			n++
		}
	}
	return n
}

// walks is what the leaders' claims of a run took to walk, by line bin.
type walks struct {
	claims, deaths [4]int
	// speeds are line over the seconds from a claim to its stay's start, arrived claims only.
	speeds  [4][]float64
	seconds [4][]float64
}

func (w *walks) death(bin int) float64 {
	if w.claims[bin] == 0 {
		return 0
	}
	return float64(w.deaths[bin]) / float64(w.claims[bin])
}

// speed is the middle speed of every arrived claim.
func (w *walks) speed() float64 {
	var all []float64
	for _, s := range w.speeds {
		all = append(all, s...)
	}
	slices.Sort(all)
	return at(all, .5)
}

func (w *walks) add(o walks) {
	for k := range lineBins {
		w.claims[k] += o.claims[k]
		w.deaths[k] += o.deaths[k]
		w.speeds[k] = append(w.speeds[k], o.speeds[k]...)
		w.seconds[k] = append(w.seconds[k], o.seconds[k]...)
	}
}

// hoursBy sums hours, deaths, exp and adena of stays by a label.
type hoursBy map[string]*rate

func (h hoursBy) add(label string, s pstay) {
	r := h[label]
	if r == nil {
		r = &rate{}
		h[label] = r
	}
	r.hours += s.Minutes / 60
	r.deaths += float64(s.Deaths)
	r.exp += s.Exp
	r.adena += s.Adena
}

// log writes each of labels with its share of the hours and what it did an hour.
func (h hoursBy) log(t *testing.T, title string, labels []string) {
	t.Helper()
	var total float64
	for _, r := range h {
		total += r.hours
	}
	for _, l := range labels {
		if r := h[l]; r != nil && r.hours > 0 {
			t.Logf("%s, %s: %.0f h (%.0f %%), exp %.1fM, adena %.1fM, %.2f deaths an hour",
				title, l, r.hours, 100*r.hours/total, r.exp/r.hours/1e6, r.adena/r.hours/1e6, r.deaths/r.hours)
		}
	}
}

// ageLabel is how old a claim was at its stay's start.
func ageLabel(age time.Duration) string {
	switch {
	case age <= claimFresh:
		return "claim <=20m"
	case age <= time.Hour:
		return "claim <=1h"
	case age <= 3*time.Hour:
		return "claim <=3h"
	}
	return "claim >3h"
}

var ageLabels = []string{"claim <=20m", "claim <=1h", "claim <=3h", "claim >3h"}

// wideBand is whether the leader's band with the members it led at at is wider than the level
// window.
func wideBand(accounts map[string]*account, leader string, names []string, byName map[string]who, level int32, at time.Time) bool {
	lo, hi := level, level
	for _, name := range names {
		m, ok := byName[name]
		if !ok {
			continue
		}
		l := m.level
		if ma := accounts[m.account]; ma != nil {
			if near, ok := ma.levelNear(at); ok {
				l = near
			}
		}
		lo, hi = min(lo, l), max(hi, l)
	}
	p := botclient.DefaultPersona().Spots
	return p.WideBand(int(lo), int(hi))
}

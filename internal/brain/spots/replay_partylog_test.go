package spots_test

// What TestReplayPartyNear reads of a run and counts over it: the party stays, the leaders' claims
// joined from ui.log, the spots held at a time, the record of the party stays at a spot and the
// spots an arm refuses.

import (
	"bufio"
	"cmp"
	"encoding/json"
	"io"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The gaps of the stays: the leader's level less the spot's highest monster.
const (
	nearGap = 8  // a near spot (#1738)
	lowGap  = 18 // the lowest gap option A of #1373 is replayed with
)

// nearExcluded is the spot the owner keeps out of the measurement (#1688).
const nearExcluded = "godard04_2416"

// pstay is one line of outcomes.jsonl.
type pstay struct {
	Start     time.Time `json:"start"`
	Spot      string    `json:"spot"`
	Class     int32     `json:"class"`
	Level     int32     `json:"level"`
	Role      string    `json:"role"`
	Party     int       `json:"party"`
	Minutes   float64   `json:"minutes"`
	Deaths    int       `json:"deaths"`
	Exp       float64   `json:"exp"`
	Adena     float64   `json:"adena"`
	Beside    bool      `json:"beside"`
	Brain     string    `json:"brain"`
	Margin    float64   `json:"margin"`
	ModelKill float64   `json:"model_kill_seconds"`
	ModelDie  float64   `json:"model_die_seconds"`
	// account is the leader the stay is joined to, "" for none; share its part of the party's kill
	// exp by level, size its party and wide whether its band is wider than the level window.
	account string
	share   float64
	size    int
	wide    bool
}

func (s pstay) heldAt(at time.Time) bool {
	return !s.Beside && !s.Start.After(at) && s.Start.Add(time.Duration(s.Minutes*float64(time.Minute))).After(at)
}

// party reports whether the stay counts in the record: a party's, of the new brain, not at the
// spot left out.
func (s pstay) party() bool {
	return s.Party >= 2 && s.Brain == "new" && !strings.HasPrefix(s.Spot, nearExcluded)
}

// readPartyStays are the lines of outcomes.jsonl; a line that does not parse is left out.
func readPartyStays(r io.Reader) ([]pstay, error) {
	var out []pstay
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var s pstay
		if json.Unmarshal(sc.Bytes(), &s) == nil && s.Spot != "" {
			out = append(out, s)
		}
	}
	return out, sc.Err()
}

// logField is the value of key in a log line, unquoted; "" without it.
func logField(line, key string) string {
	_, v, ok := strings.Cut(line, " "+key+"=")
	if !ok {
		return ""
	}
	if q, found := strings.CutPrefix(v, `"`); found {
		v, _, _ = strings.Cut(q, `"`)
		return v
	}
	v, _, _ = strings.Cut(v, " ")
	return v
}

// routeLine is a spot the route question let a bot claim.
type routeLine struct {
	at    time.Time
	maker string
	level int32
}

// place is where a bot was at a time: at a spot (maker), or at x, y, z; town says it then returned
// to the nearest town.
type place struct {
	at      time.Time
	maker   string
	x, y, z int32
	town    bool
}

type leading struct {
	at      time.Time
	members []string // nil: not leading
}

type levelAt struct {
	at    time.Time
	level int32
}

// account is what the log says of one bot, each list in the log's order, which is that of time.
type account struct {
	routes []routeLine
	places []place
	orders []leading
	levels []levelAt
}

func readAccounts(r io.Reader) (map[string]*account, error) {
	out := make(map[string]*account)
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
			a = &account{}
			out[name] = a
		}
		if l, err := strconv.Atoi(logField(line, "char_level")); err == nil {
			a.levels = append(a.levels, levelAt{at, int32(l)})
		}
		switch msg := logField(line, "msg"); msg {
		case "spots: route":
			if strings.HasPrefix(logField(line, "answer"), "refused") || strings.HasPrefix(logField(line, "answer"), "held") {
				continue
			}
			maker := logField(line, "maker")
			level, _ := strconv.Atoi(logField(line, "char_level"))
			a.routes = append(a.routes, routeLine{at, maker, int32(level)})
			a.places = append(a.places, place{at: at, maker: maker})
		case "party order":
			o := leading{at: at}
			if m, ok := strings.CutPrefix(logField(line, "order"), "lead "); ok {
				o.members = strings.Fields(m)
			}
			a.orders = append(a.orders, o)
		case "bot: died", "bot: resurrected", "bot: restart", "bot: standing in combat":
			x, errX := strconv.Atoi(logField(line, "x"))
			y, errY := strconv.Atoi(logField(line, "y"))
			z, errZ := strconv.Atoi(logField(line, "z"))
			if errX == nil && errY == nil && errZ == nil {
				a.places = append(a.places, place{at: at, x: int32(x), y: int32(y), z: int32(z), town: msg == "bot: restart"})
			}
		}
	}
	return out, sc.Err()
}

// membersAt are the members the account led at at, nil when it led none.
func (a *account) membersAt(at time.Time) []string {
	var out []string
	for _, o := range a.orders {
		if o.at.After(at) {
			break
		}
		out = o.members
	}
	return out
}

// routeAt is the account's last claim line at or before at.
func (a *account) routeAt(at time.Time) (routeLine, bool) {
	i, _ := slices.BinarySearchFunc(a.routes, at.Add(time.Nanosecond), func(r routeLine, t time.Time) int { return r.at.Compare(t) })
	if i == 0 {
		return routeLine{}, false
	}
	return a.routes[i-1], true
}

// placeBefore is where the account last was strictly before at: never the pick's own line, which
// would put the bot at the pick's answer.
func (a *account) placeBefore(at time.Time) (place, bool) {
	i, _ := slices.BinarySearchFunc(a.places, at, func(p place, t time.Time) int { return p.at.Compare(t) })
	if i == 0 {
		return place{}, false
	}
	return a.places[i-1], true
}

// levelNear is the level of the account's line nearest at in time.
func (a *account) levelNear(at time.Time) (int32, bool) {
	var best int32
	gap := time.Duration(math.MaxInt64)
	for _, l := range a.levels {
		if d := l.at.Sub(at).Abs(); d < gap {
			best, gap = l.level, d
		}
	}
	return best, gap < time.Duration(math.MaxInt64)
}

// claimKey is one claim: a leader and the line that made it.
type claimKey struct {
	account string
	at      time.Time
}

// The widest times from a claim's line to a stay it holds: fresh is preferred when more than one
// leader could hold it, and a claim kept writes no new line.
const (
	claimFresh = 20 * time.Minute
	claimKept  = time.Hour
)

// joinStay is the leader whose claim the party stay is: its last claim line at the stay's start is
// the stay's spot at its level (or one under), it led then, and its class is the stay's. ambiguous
// when more than one leader fits, none of them alone with a fresh line.
func joinStay(s pstay, accounts map[string]*account, class map[string]int32) (k claimKey, ok, ambiguous bool) {
	var all, fresh []claimKey
	start := s.Start.Add(2 * time.Second)
	for name, a := range accounts {
		if class[name] != s.Class {
			continue
		}
		r, found := a.routeAt(start)
		if !found || r.maker != s.Spot || s.Level-r.level < 0 || s.Level-r.level > 1 || start.Sub(r.at) > claimKept || len(a.membersAt(r.at)) == 0 {
			continue
		}
		all = append(all, claimKey{name, r.at})
		if start.Sub(r.at) <= claimFresh {
			fresh = append(fresh, claimKey{name, r.at})
		}
	}
	switch {
	case len(fresh) == 1:
		return fresh[0], true, false
	case len(all) == 1:
		return all[0], true, false
	}
	return claimKey{}, false, len(all) > 1
}

// heldSpots are the places held at at by spot: each party stay or solo stay going on then, of its
// party's size, but those of the leader whose pick it is.
func heldSpots(stays []pstay, at time.Time, leader string) map[string]int {
	out := make(map[string]int)
	for _, s := range stays {
		if s.heldAt(at) && (s.account == "" || s.account != leader) {
			out[s.Spot] += max(s.Party, 1)
		}
	}
	return out
}

// leaderShare is the part of a kill's party exp the server pays a leader of level beside members
// of levels: level squared over the party's sum of them (player.PartyXPRules.Shares).
func leaderShare(level int32, members []int32) float64 {
	sum := float64(level) * float64(level)
	for _, l := range members {
		sum += float64(l) * float64(l)
	}
	return float64(level) * float64(level) / sum
}

// rate is what stays did: deaths, exp and adena an hour over hours.
type rate struct{ deaths, exp, adena, hours float64 }

func rateOf(stays []pstay, keep func(pstay) bool) (rate, bool) {
	var r rate
	for _, s := range stays {
		if keep(s) {
			r.hours += s.Minutes / 60
			r.deaths += float64(s.Deaths)
			r.exp += s.Exp
			r.adena += s.Adena
		}
	}
	if r.hours < minRecordHours {
		return rate{}, false
	}
	r.deaths, r.exp, r.adena = r.deaths/r.hours, r.exp/r.hours, r.adena/r.hours
	return r, true
}

// A record counts the party stays of leaders within recordLevels of the pick's, at least
// minRecordHours of them.
const (
	recordLevels   = 3
	minRecordHours = .5
)

// spotRecord is the record of the other leaders' party stays at spot near level.
func spotRecord(stays []pstay, spot string, level int32, leader string) (rate, bool) {
	return rateOf(stays, func(s pstay) bool {
		return s.party() && s.Spot == spot && s.account != leader && max(s.Level-level, level-s.Level) <= recordLevels
	})
}

// gapClass is near, mid or low for a leader of level at a spot whose highest monster is top.
func gapClass(level int32, top int) string {
	switch gap := int(level) - top; {
	case gap <= nearGap:
		return "near"
	case gap < lowGap:
		return "mid"
	}
	return "low"
}

// classRecord is the record of the other leaders' party stays of a gap class near level, over every
// spot of tops (the spots' highest monsters).
func classRecord(stays []pstay, tops map[string]int, class string, level int32, leader string) (rate, bool) {
	return rateOf(stays, func(s pstay) bool {
		top, ok := tops[s.Spot]
		return ok && s.party() && s.account != leader && gapClass(s.Level, top) == class && max(s.Level-level, level-s.Level) <= recordLevels
	})
}

// adenaSplit is what stays paid in adena and how far a few of them make it: the rate an hour, the
// middle stay's rate, the rate without the twentieth of stays with the most adena and the share of
// all adena those hold.
type adenaSplit struct {
	n                                     int
	hours, rate, median, trimmed, topPart float64
}

func splitAdena(stays []pstay) adenaSplit {
	x := adenaSplit{n: len(stays)}
	byAdena := slices.Clone(stays)
	slices.SortFunc(byAdena, func(a, b pstay) int { return cmp.Compare(b.Adena, a.Adena) })
	var rates []float64
	var total, top, rest, restHours float64
	for i, s := range byAdena {
		h := s.Minutes / 60
		x.hours += h
		total += s.Adena
		if h > 0 {
			rates = append(rates, s.Adena/h)
		}
		if i < len(byAdena)/20 {
			top += s.Adena
		} else {
			rest += s.Adena
			restHours += h
		}
	}
	slices.Sort(rates)
	if len(rates) > 0 {
		x.median = rates[len(rates)/2]
	}
	if x.hours > 0 {
		x.rate = total / x.hours
	}
	if restHours > 0 {
		x.trimmed = rest / restHours
	}
	if total > 0 {
		x.topPart = top / total
	}
	return x
}

// arm is one way the replay picks.
type arm struct {
	name string
	// floor refuses a near spot whose die/kill is under it (math.Inf(1): every near spot); 0 none.
	floor float64
	// low picks again, when the pick finds nothing, with a narrow band's floor under its top
	// monster dropped: the spots lowGap or more under the leader (option A of #1373).
	low bool
	// raw leaves the model uncalibrated.
	raw bool
	// learnable has the party's crew read the class trees without the heals a bot cannot learn
	// (#1766); the leader's own model and the calibration read the shipped ones.
	learnable bool
}

// refuses reports whether the arm bars a spot whose highest monster is top to a leader of level:
// read says die and kill are known, scale is the replay's die/kill over the run's, and lowered says
// this is the pick with the band's floor dropped, which keeps the spots between out.
func (a arm) refuses(level int32, top int, die, kill float64, read bool, scale float64, lowered bool) bool {
	switch gapClass(level, top) {
	case "near":
		return math.IsInf(a.floor, 1) || read && die < a.floor*scale*kill
	case "mid":
		return lowered
	}
	return false
}

// paired is one claim's two picks: its leader, its stays' hours and the two records.
type paired struct {
	leader          string
	hours           float64
	control, option rate
}

// sums are the two arms' deaths, exp and adena an hour over the pairs.
func sums(pairs []paired) (control, option rate) {
	for _, p := range pairs {
		for _, x := range []struct {
			to   *rate
			from rate
		}{{&control, p.control}, {&option, p.option}} {
			x.to.hours += p.hours
			x.to.deaths += x.from.deaths * p.hours
			x.to.exp += x.from.exp * p.hours
			x.to.adena += x.from.adena * p.hours
		}
	}
	for _, r := range []*rate{&control, &option} {
		if r.hours > 0 {
			r.deaths, r.exp, r.adena = r.deaths/r.hours, r.exp/r.hours, r.adena/r.hours
		}
	}
	return control, option
}

// spread is the 5th and 95th percentile of option less control over resamples of the leaders, the
// unit the claims repeat by.
func spread(pairs []paired, rounds int) (lo, hi rate) {
	byLeader := make(map[string][]paired)
	for _, p := range pairs {
		byLeader[p.leader] = append(byLeader[p.leader], p)
	}
	names := make([]string, 0, len(byLeader))
	for n := range byLeader {
		names = append(names, n)
	}
	slices.Sort(names)
	if len(names) == 0 {
		return lo, hi
	}
	rng := rand.New(rand.NewPCG(1, 2))
	var deaths, exp, adena []float64
	for range rounds {
		var sample []paired
		for range names {
			sample = append(sample, byLeader[names[rng.IntN(len(names))]]...)
		}
		c, o := sums(sample)
		deaths, exp, adena = append(deaths, o.deaths-c.deaths), append(exp, o.exp-c.exp), append(adena, o.adena-c.adena)
	}
	for _, x := range [][]float64{deaths, exp, adena} {
		slices.Sort(x)
	}
	at := func(x []float64, q float64) float64 { return x[int(q*float64(len(x)-1))] }
	return rate{deaths: at(deaths, .05), exp: at(exp, .05), adena: at(adena, .05)},
		rate{deaths: at(deaths, .95), exp: at(exp, .95), adena: at(adena, .95)}
}

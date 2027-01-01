package spots_test

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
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
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// deepRun is a run's party stays joined to their claims, and what its log says of each bot.
type deepRun struct {
	name     string
	stays    []pstay
	joins    []deepJoined
	accounts map[string]*account
	deep     map[string]*deepAccount
	bots     map[string]who // by character
	towns    []botclient.Point
	walks    walks
}

// deepJoined is a stay's claim, ok when one leader's.
type deepJoined struct {
	deepJoin
	ok, ambiguous bool
}

func openRun(t *testing.T, dir, name string) *os.File {
	t.Helper()
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func readDeepRun(t *testing.T, dir string) *deepRun {
	t.Helper()
	x := &deepRun{name: filepath.Base(dir), bots: map[string]who{}}
	var err error
	if x.stays, err = readPartyStays(openRun(t, dir, "outcomes.jsonl")); err != nil {
		t.Fatal(err)
	}
	if x.accounts, err = readAccounts(openRun(t, dir, "ui.log.final")); err != nil {
		t.Fatal(err)
	}
	if x.deep, err = readDeep(openRun(t, dir, "ui.log.final")); err != nil {
		t.Fatal(err)
	}
	var bots []struct {
		Account string `json:"account"`
		Class   int32  `json:"class"`
		Live    struct {
			Character string          `json:"character"`
			Level     int32           `json:"level"`
			Town      botclient.Point `json:"town"`
			TownName  string          `json:"town_name"`
		} `json:"live"`
	}
	if err := json.NewDecoder(openRun(t, dir, "bots-final.json")).Decode(&bots); err != nil {
		t.Fatal(err)
	}
	class := map[string]int32{}
	for _, b := range bots {
		class[b.Account] = b.Class
		x.bots[b.Live.Character] = who{b.Account, b.Class, b.Live.Level}
		if b.Live.TownName != "" && !slices.Contains(x.towns, b.Live.Town) {
			x.towns = append(x.towns, b.Live.Town)
		}
	}
	x.joins = make([]deepJoined, len(x.stays))
	for i := range x.stays {
		s := &x.stays[i]
		if s.Party < 2 || s.Brain != "new" {
			continue
		}
		j, ok, many := joinDeep(*s, x.accounts, x.deep, class)
		x.joins[i] = deepJoined{j, ok, many}
		if !ok {
			continue
		}
		at := j.route.at
		if j.preParty {
			at = s.Start.Add(2 * time.Second)
		}
		var levels []int32
		for _, m := range x.members(j.account, at) {
			levels = append(levels, m.level)
		}
		lo, hi := min(s.Level, slices.Min(append(levels, s.Level))), max(s.Level, slices.Max(append(levels, s.Level)))
		policy := botclient.DefaultPersona().Spots
		s.account, s.share = j.account, leaderShare(s.Level, levels)
		s.size, s.wide = 1+len(levels), policy.WideBand(int(lo), int(hi))
	}
	// The walks are every claim's of a bot that led then.
	first := map[claimKey]time.Time{}
	for i, j := range x.joins {
		k := claimKey{j.account, j.route.at}
		if at, seen := first[k]; j.ok && (!seen || x.stays[i].Start.Before(at)) {
			first[k] = x.stays[i].Start
		}
	}
	for name, d := range x.deep {
		a := x.accounts[name]
		for i, r := range d.routes {
			if a == nil || len(a.membersAt(r.at)) == 0 || r.line <= 0 {
				continue
			}
			bin := lineBin(r.line)
			x.walks.claims[bin]++
			x.walks.deaths[bin] += walkDeaths(d, i)
			if at, ok := first[claimKey{name, r.at}]; ok {
				if took := at.Sub(r.at).Seconds(); took > 0 && took < 1800 {
					x.walks.speeds[bin] = append(x.walks.speeds[bin], r.line/took)
					x.walks.seconds[bin] = append(x.walks.seconds[bin], took)
				}
			}
		}
	}
	return x
}

// members are the members the account led at at, as the run's bots say, each at the level of its
// line nearest then.
func (x *deepRun) members(account string, at time.Time) []nearMember {
	a := x.accounts[account]
	if a == nil {
		return nil
	}
	var out []nearMember
	for _, name := range a.membersAt(at) {
		m, ok := x.bots[name]
		if !ok {
			continue
		}
		level := m.level
		if ma := x.accounts[m.account]; ma != nil {
			if l, ok := ma.levelNear(at); ok {
				level = l
			}
		}
		out = append(out, nearMember{name, m.class, level})
	}
	return out
}

// TestReplayPartyDeepLog splits the hours the leaders of a run stayed far under their own level
// (#1745) by what the log says of the claim that held them, and reads what the claims' walks took:
// deaths on the way and time, by the line's length. It skips without BOT_DATAPACK_XML and
// BOT_THIN_RUN (as TestReplayPartyNear, without the navigation).
func TestReplayPartyDeepLog(t *testing.T) {
	xmlDir, runs := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_THIN_RUN")
	if xmlDir == "" || runs == "" {
		t.Skip("BOT_DATAPACK_XML or BOT_THIN_RUN not set")
	}
	dp, err := datapack.Load(xmlDir)
	if err != nil {
		t.Fatal(err)
	}
	tops := map[string]int{}
	for _, sp := range dp.Spots() {
		tops[sp.Maker] = sp.MaxLevel
	}
	for _, dir := range strings.Split(runs, ",") {
		x := readDeepRun(t, dir)
		bins, joined, kind, line, age, band := hoursBy{}, hoursBy{}, hoursBy{}, hoursBy{}, hoursBy{}, hoursBy{}
		for i, s := range x.stays {
			top, known := tops[s.Spot]
			if s.Party < 2 || s.Brain != "new" || s.Level < 61 || !known {
				continue
			}
			bins.add(deepBin(int(s.Level)-top), s)
			if int(s.Level)-top < farUnder {
				continue
			}
			j := x.joins[i]
			switch {
			case j.ambiguous:
				joined.add("ambiguous", s)
				continue
			case !j.ok:
				joined.add("unjoined", s)
				continue
			case j.preParty:
				joined.add("claimed before the party", s)
			default:
				joined.add("joined", s)
			}
			kind.add(j.route.kind, s)
			line.add(lineBins[lineBin(j.route.line)], s)
			age.add(ageLabel(s.Start.Sub(j.route.at)), s)
			if s.wide {
				band.add("wide band", s)
			} else {
				band.add("narrow band", s)
			}
		}
		bins.log(t, x.name+" party stays, leader 61+, by gap", deepBins)
		joined.log(t, x.name+" 36+ under, join", []string{"joined", "claimed before the party", "ambiguous", "unjoined"})
		kind.log(t, x.name+" 36+ under, claim kind", slices.Sorted(maps.Keys(kind)))
		line.log(t, x.name+" 36+ under, claim line", lineBins)
		age.log(t, x.name+" 36+ under, claim age at the stay's start", ageLabels)
		band.log(t, x.name+" 36+ under, band", []string{"wide band", "narrow band"})
		logWalks(t, x.name, &x.walks)
	}
}

func logWalks(t *testing.T, name string, w *walks) {
	t.Helper()
	for k, bin := range lineBins {
		slices.Sort(w.seconds[k])
		slices.Sort(w.speeds[k])
		t.Logf("%s claims of leaders, line %s: %d, %.3f deaths on the way a claim; %d with a stay: middle %.0f s to it, %.0f units of line a second",
			name, bin, w.claims[k], w.death(k), len(w.seconds[k]), at(w.seconds[k], .5), at(w.speeds[k], .5))
	}
}

// deepClaim is one claim of a party leader's band pick and the stays it held.
type deepClaim struct {
	*nearClaim
	run      *deepRun
	line     float64
	kind     string
	preParty bool
	lo, hi   int32
	// agrees is a position the claim lines around it and the log's places agree on (place).
	agrees bool
}

func (c *deepClaim) farHours(tops map[string]int) (h float64) {
	for _, s := range c.stays {
		if int(s.Level)-tops[s.Spot] >= farUnder {
			h += s.Minutes / 60
		}
	}
	return h
}

// trackSpeed is the straight-line units a second a claim's walk covers, as the runs' claims did.
const trackSpeed = 91

// A position is read from the claim lines within lineSpan of the claim; lineSlack is how far off a
// line's distance it may be, trackSlack how far from the log's places, which alone fix it with one
// line.
const (
	lineSpan   = time.Minute
	lineSlack  = 2500
	trackSlack = 6000
)

func (e *nearEnv) center(i int) botclient.Point {
	sp := &e.list[i]
	return botclient.Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z}
}

func dist(x, y botclient.Point) float64 { return math.Hypot(float64(x.X-y.X), float64(x.Y-y.Y)) }

// toward is the point d units from from on the straight line to to, to at the farthest.
func toward(from, to botclient.Point, d float64) botclient.Point {
	all := dist(from, to)
	if d >= all {
		return to
	}
	part := func(x, y int32) int32 { return x + int32(float64(y-x)*d/all) }
	return botclient.Point{X: part(from.X, to.X), Y: part(from.Y, to.Y), Z: part(from.Z, to.Z)}
}

// track is where the log's places put the bot at at: at each claim it sets out for the claim's spot
// at trackSpeed, and a death or a restart says where it is. own where the log says nothing of it.
func (e *nearEnv) track(a *account, at time.Time, own botclient.Point) botclient.Point {
	var pos, goal botclient.Point
	var since time.Time
	known, walking := false, false
	advance := func(to time.Time) {
		if walking {
			pos = toward(pos, goal, trackSpeed*to.Sub(since).Seconds())
		}
		since = to
	}
	for _, p := range a.places {
		if !p.at.Before(at) {
			break
		}
		advance(p.at)
		switch {
		case p.maker != "":
			i, ok := e.index[p.maker]
			if !ok {
				continue
			}
			if !known {
				pos, known = e.center(i), true
			}
			goal, walking = e.center(i), true
		case p.town && len(e.towns) > 0:
			died := botclient.Point{X: p.x, Y: p.y, Z: p.z}
			pos, known, walking = slices.MinFunc(e.towns, func(x, y botclient.Point) int { return cmp.Compare(dist(x, died), dist(y, died)) }), true, false
		default:
			pos, known, walking = botclient.Point{X: p.x, Y: p.y, Z: p.z}, true, false
		}
	}
	if !known {
		return own
	}
	advance(at)
	return pos
}

// place is the ground a claim at at is picked from again: the spot centre that the claim lines
// around it fit best, the one nearest est among the equal, so the pick starts on walkable ground as
// far from its spot as the run's did. It agrees when every line fits within lineSlack and either two
// spots' lines fix it or it is within trackSlack of est.
func (e *nearEnv) place(est botclient.Point, at time.Time, lines []deepRoute) (botclient.Point, bool) {
	type known struct {
		at           botclient.Point
		line, walked float64
	}
	var ks []known
	makers := map[string]bool{}
	for _, l := range lines {
		if i, ok := e.index[l.maker]; ok && l.line > 0 {
			ks = append(ks, known{e.center(i), l.line, trackSpeed * l.at.Sub(at).Abs().Seconds()})
			makers[l.maker] = true
		}
	}
	best, bestOff := est, math.Inf(1)
	var worst float64
	for i := range e.list {
		c := e.center(i)
		var off, far float64
		for _, k := range ks {
			x := max(math.Abs(dist(c, k.at)-k.line)-k.walked, 0)
			off, far = off+x, max(far, x)
		}
		// A unit of the lines' misfit weighs as twenty of the distance from the log's places.
		if score := off/float64(max(len(ks), 1)) + dist(c, est)/20; score < bestOff {
			best, bestOff, worst = c, score, far
		}
	}
	return best, len(ks) > 0 && worst <= lineSlack && (len(makers) > 1 || dist(best, est) <= trackSlack)
}

// claims are a run's claims with a wide band, whose order alone the arms change; narrow counts the
// others' hours at farUnder or more.
func (e *nearEnv) claims(x *deepRun) (out []*deepClaim, narrow float64) {
	e.towns = x.towns
	byKey := map[claimKey]*deepClaim{}
	policy := botclient.DefaultPersona().Spots
	for i := range x.stays {
		s, j := x.stays[i], x.joins[i]
		if _, known := e.tops[s.Spot]; !j.ok || !known {
			continue
		}
		k := claimKey{j.account, j.route.at}
		c := byKey[k]
		if c == nil {
			at := j.route.at
			if j.preParty {
				at = s.Start.Add(2 * time.Second)
			}
			members := x.members(j.account, at)
			lo, hi := j.route.level, j.route.level
			for _, m := range members {
				lo, hi = min(lo, m.level), max(hi, m.level)
			}
			c = &deepClaim{
				nearClaim: &nearClaim{key: k, spot: s.Spot, level: j.route.level, class: s.Class, role: s.Role, margin: s.Margin, members: members},
				run:       x, line: j.route.line, kind: j.route.kind, preParty: j.preParty, lo: lo, hi: hi,
			}
			if i, ok := e.index[s.Spot]; ok {
				est := e.track(x.accounts[j.account], j.route.at, e.center(i))
				c.from, c.agrees = e.place(est, j.route.at, x.deep[j.account].linesNear(j.route.at, lineSpan))
				c.placed = c.agrees
			}
			byKey[k] = c
			out = append(out, c)
		}
		c.stays = append(c.stays, s)
	}
	wide := out[:0]
	for _, c := range out {
		if policy.WideBand(int(c.lo), int(c.hi)) {
			wide = append(wide, c)
		} else {
			narrow += c.farHours(e.tops)
		}
	}
	slices.SortFunc(wide, func(a, b *deepClaim) int {
		return cmp.Or(a.key.at.Compare(b.key.at), cmp.Compare(a.key.account, b.key.account))
	})
	return wide, narrow
}

// refusedLog keeps the makers the route question refused the pick.
type refusedLog struct {
	slog.Handler
	refused map[string]bool
}

func (refusedLog) Enabled(context.Context, slog.Level) bool { return true }

func (h refusedLog) Handle(_ context.Context, r slog.Record) error {
	if r.Message != "spots: route" {
		return nil
	}
	var maker, answer string
	r.Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case "maker":
			maker = a.Value.String()
		case "answer":
			answer = a.Value.String()
		}
		return true
	})
	if strings.HasPrefix(answer, "refused") {
		h.refused[maker] = true
	}
	return nil
}

// orderArm changes what the pick's order reads of its candidates: their lines, which part them at
// MaxTravel, and their exp an hour, which ranks them. nil is the pick as it is.
type orderArm struct {
	name   string
	change func(cands []spots.Cand, exp map[int]float64)
}

// oneReach ranks the candidates within MaxTravel and beyond it together.
func oneReach(cands []spots.Cand, _ map[int]float64) {
	for k := range cands {
		cands[k].Line = 0
	}
}

// netOfWalk is oneReach with each candidate's exp an hour taken over a stay of hours and the walk to
// it at speed units a second.
func netOfWalk(hours, speed float64) func([]spots.Cand, map[int]float64) {
	return func(cands []spots.Cand, exp map[int]float64) {
		for _, c := range cands {
			if v, ok := exp[c.I]; ok {
				exp[c.I] = v * hours / (hours + float64(c.D)/speed/3600)
			}
		}
		oneReach(cands, exp)
	}
}

// betweenKills is the time a party's kill takes beyond the model's fight: the walk to the next mob
// and the wait for one. From 24 levels under up the runs' party leaders landed a kill every 31 to 38
// seconds (44 at 18 to 23 under on night 7), while the model's fight took 8 to 10 at 24 to 35 under
// and 2 at 46. Those are a leader's own kills: the party's pace is not measured.
const betweenKills = 20.0

// killGap ranks the candidates by their exp a kill over the model's kill time and between seconds.
// The rank's figure is the exp a kill times the kills an hour; the replay's server takes nothing
// off a kill by level (registry), so the exp a kill is the spot's mean.
func (e *nearEnv) killGap(between float64) func([]spots.Cand, map[int]float64) {
	return func(cands []spots.Cand, exp map[int]float64) {
		for _, c := range cands {
			v, ok := exp[c.I]
			if !ok {
				continue
			}
			var n, total float64
			for _, mob := range e.list[c.I].Monsters {
				n += float64(mob.Count)
				total += float64(mob.Count) * mob.Exp
			}
			exp[c.I] = betweenKillsRate(total/n, v, between)
		}
	}
}

// betweenKillsRate is rate, the exp an hour of a kill of exp back to back, with between seconds
// added to each kill.
func betweenKillsRate(exp, rate, between float64) float64 {
	return exp * 3600 / (exp*3600/rate + between)
}

type deepPick struct {
	spot string
	// line is the straight distance of the walk to it, from where the pick, or its trip, began.
	line float64
	trip bool
	// cands are the band pick's candidates, and refused the makers the route question refused it.
	cands   []spots.Cand
	rates   map[int]float64
	refused map[string]bool
}

// deepBot is bot for a claim of a wide band. The claim's margin is scaled to what the run recorded of
// its leader's model (calibrate); the member's model was never so calibrated, so its reading takes
// the same scale and the lowest member is judged at the run's own margin.
func (e *nearEnv) deepBot(c *nearClaim, reg *botclient.SpotRegistry, held map[string]int, from botclient.Point) *nearBot {
	o := e.bot(c, reg, arm{}, false, held, from)
	h := o.s.Hooks()
	if inner, scale := h.MemberDie, c.scale; inner != nil && scale > 0 {
		h.MemberDie = func(sp *datapack.Spot, lo int) (float64, bool) {
			die, ok := inner(sp, lo)
			return die * scale, ok
		}
	}
	return o
}

func (e *nearEnv) pickDeep(c *deepClaim, reg *botclient.SpotRegistry, a orderArm, held map[string]int) deepPick {
	got := deepPick{refused: map[string]bool{}}
	from := c.from
	captured := false
	for range 3 {
		e.log = slog.New(refusedLog{slog.DiscardHandler, got.refused})
		o := e.deepBot(c.nearClaim, reg, held, from)
		e.log = nil
		h := o.s.Hooks()
		inner := h.PartyExpRates
		h.PartyExpRates = func(cands []spots.Cand, now time.Time) map[int]float64 {
			exp := inner(cands, now)
			if !captured {
				got.cands, got.rates, captured = slices.Clone(cands), maps.Clone(exp), true
			}
			if a.change != nil {
				a.change(cands, exp)
			}
			return exp
		}
		o.s.Rule(c.key.at)
		farm := o.s.Farm()
		if farm.Held || farm.Beside {
			sp := &reg.Spots()[farm.Spot]
			got.spot = sp.Maker
			got.line = math.Hypot(float64(from.X-sp.Center.X), float64(from.Y-sp.Center.Y))
			o.s.Leave()
			return got
		}
		if !o.tr.Active() {
			break
		}
		got.trip, from = true, o.tr.Goal()
	}
	return got
}

// The causes of the hours a claim kept its party farUnder or more, the first that holds.
var deepCauses = []string{
	"not a band pick: another claim kind, or before the party",
	"the lowest member's level forbids anything nearer",
	"no nearer spot safe by level within 40k",
	"the leader's pack model fails every nearer one within 40k",
	"the lowest member's model fails the rest",
	"the nearer ones left are closed, avoided, barred or out of walking reach",
	"the replay picks a nearer one",
	"the nearer ones that pass are all held",
	"the nearer ones with room are all refused for the walk",
	"a nearer one with room only beyond 20k",
	"a nearer one with room within 20k, ranked lower",
}

// cause is why c's party stayed far under its leader, judged by the control pick p; mapRoom says a
// nearer spot of its band with room lies somewhere on the map.
func (e *nearEnv) cause(c *deepClaim, reg *botclient.SpotRegistry, p deepPick, held map[string]int) (cause int, mapRoom bool) {
	nearer := func(maker string) bool { return int(c.level)-e.tops[maker] < farUnder }
	room := func(i int) bool {
		if _, ok := reg.ClaimN([]int{i}, 1+len(c.members)); !ok {
			return false
		}
		reg.ReleaseN(i, 1+len(c.members))
		return true
	}
	o := e.deepBot(c.nearClaim, reg, held, c.from)
	lo, hi, _ := o.s.FitBand()
	for i := range e.list {
		if nearer(e.list[i].Maker) && held[e.list[i].Maker] == 0 && o.s.FitsBand(&e.list[i], lo, hi, c.key.at) && room(i) {
			mapRoom = true
			break
		}
	}
	policy := botclient.DefaultPersona().Spots
	switch {
	case c.kind != "pick" || c.preParty:
		return 0, mapRoom
	case int(c.lo)+int(policy.Below) <= int(c.level)-farUnder:
		return 1, mapRoom
	}
	near := slices.DeleteFunc(slices.Clone(p.cands), func(x spots.Cand) bool { return !nearer(e.list[x.I].Maker) })
	switch {
	case len(near) == 0:
		var level, leader, member int
		for i := range e.list {
			sp := &e.list[i]
			if !nearer(sp.Maker) || dist(c.from, e.center(i)) > float64(policy.Wander) || !policy.FitsBand(sp, lo, hi) {
				continue
			}
			level++
			switch e.modelRefusal(o, sp, lo, c.key.at) {
			case refusedLeader:
				leader++
			case refusedMember:
				member++
			}
		}
		switch {
		case level == 0:
			return 2, mapRoom
		case leader == level:
			return 3, mapRoom
		case leader+member == level:
			return 4, mapRoom
		}
		return 5, mapRoom
	case p.spot != "" && nearer(p.spot):
		return 6, mapRoom
	}
	near = slices.DeleteFunc(near, func(x spots.Cand) bool { return !room(x.I) })
	if len(near) == 0 {
		return 7, mapRoom
	}
	near = slices.DeleteFunc(near, func(x spots.Cand) bool { return p.refused[e.list[x.I].Maker] })
	switch {
	case len(near) == 0:
		return 8, mapRoom
	case !slices.ContainsFunc(near, func(x spots.Cand) bool { return x.Line <= float64(policy.MaxTravel) }):
		return 9, mapRoom
	}
	return 10, mapRoom
}

// The model's verdicts on a spot for a claim's party.
const (
	passes = iota
	refusedLeader
	refusedMember
)

// modelRefusal is whose pack model refuses sp: the leader's, else its lowest member's of level lo.
func (e *nearEnv) modelRefusal(o *nearBot, sp *datapack.Spot, lo int, at time.Time) int {
	margin, kill, die, ok := o.s.PackOdds(sp, at)
	if !ok {
		return passes
	}
	if die < margin*kill {
		return refusedLeader
	}
	if mdie, ok := o.s.Hooks().MemberDie(sp, lo); ok && mdie < margin*kill {
		return refusedMember
	}
	return passes
}

// ownFit counts, over the claims, what refuses the run's own spot in the replay: its level, the
// leader's model or the lowest member's, with the margin as calibrated.
func (e *nearEnv) ownFit(claims []*deepClaim) (out [3]int, level int) {
	policy := botclient.DefaultPersona().Spots
	for _, c := range claims {
		i, ok := e.index[c.spot]
		if !ok {
			continue
		}
		o := e.deepBot(c.nearClaim, e.registry(nil), nil, c.from)
		lo, hi, _ := o.s.FitBand()
		if !policy.FitsBand(&e.list[i], lo, hi) {
			level++
			continue
		}
		out[e.modelRefusal(o, &e.list[i], lo, c.key.at)]++
	}
	return out, level
}

// TestReplayPartyDeep is the replay of a party leader's claims with a wide band (#1745): why each
// claim that held its party farUnder or more under its leader took that spot, and the pick's order
// as it is (the control) beside the order without the MaxTravel part (one reach), with each
// candidate's exp net of its walk, and with time between kills in the exp an hour (kill gap). A pick
// is judged by the other leaders' stays at its spot, never by the model figure it ranks by, with the walk to it charged: its time by the middle speed of the
// run's claims and its deaths by the run's deaths on the way for its line. The report is in
// docs/unfamiliar-spot-deaths.md, "A party far under its leader, replayed". It skips as
// TestReplayPartyNear does. BOT_DEEP_RUN replays one run's claims, the records still pooled,
// BOT_DEEP_SAMPLE=n every nth claim, BOT_DEEP_MODE one of "held left out" and "held claimed" and
// BOT_DEEP_ARMS the named arms beside the control, ";" separated.
func TestReplayPartyDeep(t *testing.T) {
	xmlDir, runs := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_THIN_RUN")
	files := botclient.NavFiles{
		Geodata: os.Getenv("BOT_NAV_GEODATA"), Geoengine: os.Getenv("BOT_NAV_GEOENGINE"),
		Cache: os.Getenv("BOT_NAV_GEODATA_CACHE"), NavCache: os.Getenv("BOT_NAV_CACHE"), LRUBytes: nav.DefaultMemberCacheBytes,
	}
	if xmlDir == "" || runs == "" || files.Geodata == "" || files.Geoengine == "" || files.Cache == "" || files.NavCache == "" {
		t.Skip("BOT_DATAPACK_XML, BOT_THIN_RUN or BOT_NAV_* not set")
	}
	e := newNearEnv(t, xmlDir, files)
	var read []*deepRun
	var records []pstay
	for _, dir := range strings.Split(runs, ",") {
		x := readDeepRun(t, dir)
		read = append(read, x)
		// A record is a joined leader's stay alone: an unjoined one could be the judged leader's.
		for _, s := range x.stays {
			if s.account != "" {
				records = append(records, s)
			}
		}
	}
	for _, x := range read {
		if only := os.Getenv("BOT_DEEP_RUN"); only != "" && x.name != only {
			continue
		}
		e.deep(x, records)
	}
}

func (e *nearEnv) deep(x *deepRun, records []pstay) {
	t := e.t
	claims, narrow := e.claims(x)
	if n, err := strconv.Atoi(os.Getenv("BOT_DEEP_SAMPLE")); err == nil && n > 1 {
		var some []*deepClaim
		for i := 0; i < len(claims); i += n {
			some = append(some, claims[i])
		}
		claims = some
	}
	if len(claims) == 0 {
		t.Fatal("no claim joined")
	}
	var hours []float64
	var agree int
	for _, c := range claims {
		hours = append(hours, c.hours())
		if c.agrees {
			agree++
		}
	}
	slices.Sort(hours)
	stay, speed := at(hours, .5), x.walks.speed()
	var near []*nearClaim
	for _, c := range claims {
		near = append(near, c.nearClaim)
	}
	e.calibrate(near)
	t.Logf("%s: %d claims of a wide band, %d with a position that agrees with the claim line; middle claim %.2f h, middle walking speed %.0f; narrow bands' hours far under %.1f",
		x.name, len(claims), agree, stay, speed, narrow)
	logWalks(t, x.name, &x.walks)
	own, level := e.ownFit(claims)
	t.Logf("%s: the run's own spot passes the replay's fit for %d claims; refused by level %d, by the leader's model %d, by the lowest member's %d", x.name, own[passes], level, own[refusedLeader], own[refusedMember])
	e.reference(x, claims, speed)

	gap := e.killGap(betweenKills)
	arms := []orderArm{
		{name: "control"},
		{name: "one reach", change: oneReach},
		{name: "net of walk", change: netOfWalk(stay, speed)},
		{name: "kill gap", change: gap},
		{name: "kill gap, one reach", change: func(cands []spots.Cand, exp map[int]float64) { gap(cands, exp); oneReach(cands, exp) }},
	}
	if only := os.Getenv("BOT_DEEP_ARMS"); only != "" {
		arms = slices.DeleteFunc(arms, func(a orderArm) bool {
			return a.name != "control" && !slices.Contains(strings.Split(only, ";"), a.name)
		})
	}
	for _, leftOut := range []bool{true, false} {
		mode := "held claimed"
		if leftOut {
			mode = "held left out"
		}
		if only := os.Getenv("BOT_DEEP_MODE"); only != "" && only != mode {
			continue
		}
		picks := make([][]deepPick, len(claims))
		causes, roomy, agreeing := make([]float64, len(deepCauses)), make([]float64, len(deepCauses)), make([]float64, len(deepCauses))
		var far, farAgreeing float64
		var same, agreed, heldPlaces int
		model, recorded := map[string]float64{}, map[string]float64{}
		rated := map[string]int{}
		for i, c := range claims {
			// Every stay holds its places, a solo bot's and an unjoined party's too.
			taken := heldSpots(x.stays, c.key.at, c.key.account)
			for _, n := range taken {
				heldPlaces += n
			}
			var reg *botclient.SpotRegistry
			var out map[string]int
			if leftOut {
				reg, out = e.registry(nil), taken
			} else {
				reg = e.registry(taken)
			}
			for _, a := range arms {
				picks[i] = append(picks[i], e.pickDeep(c, reg, a, out))
			}
			if c.agrees {
				agreed++
				if picks[i][0].spot == c.spot {
					same++
				}
			}
			for k, v := range picks[i][0].rates {
				maker := e.list[k].Maker
				if r, ok := spotRecord(records, maker, c.level, c.key.account); ok {
					bin := deepBin(int(c.level) - e.tops[maker])
					model[bin] += v
					recorded[bin] += r.exp
					rated[bin]++
				}
			}
			if h := c.farHours(e.tops); h > 0 && !leftOut {
				k, mapRoom := e.cause(c, reg, picks[i][0], out)
				causes[k] += h
				far += h
				if c.agrees {
					agreeing[k] += h
					farAgreeing += h
				}
				if mapRoom {
					roomy[k] += h
				}
			}
		}
		t.Logf("%s, %s: the control picks the run's own spot %d of %d claims whose position agrees; %.0f places held by others a claim", x.name, mode, same, agreed, float64(heldPlaces)/float64(len(claims)))
		for _, bin := range deepBins {
			if n := float64(rated[bin]); n > 0 {
				t.Logf("%s, %s, candidates with a record, gap %s: %d, the rank's exp an hour %.2fM, recorded %.1fM a leader", x.name, mode, bin, rated[bin], model[bin]/n/1e6, recorded[bin]/n/1e6)
			}
		}
		for k, name := range deepCauses {
			if leftOut {
				break
			}
			t.Logf("%s, %s, far under %.0f h, %s: %.1f h (%.0f %%, %.0f %% of the %.0f h with an agreeing position); a nearer spot with room somewhere on the map for %.1f h",
				x.name, mode, far, name, causes[k], 100*causes[k]/far, 100*agreeing[k]/farAgreeing, farAgreeing, roomy[k])
		}
		for k := 1; k < len(arms); k++ {
			for _, only := range []struct {
				name string
				keep func(*deepClaim) bool
			}{{"all claims", func(*deepClaim) bool { return true }}, {"position agrees", func(c *deepClaim) bool { return c.agrees }}} {
				e.judge(x, claims, picks, k, arms[k].name, mode+", "+only.name, only.keep, records, speed)
			}
		}
	}
}

// charge is what a stay of h hours at r paid an hour of the stay and its walk of line, with the
// deaths on the way.
func charge(r rate, h, line, speed float64, w *walks) rate {
	walk := line / speed / 3600
	total := h + walk
	return rate{deaths: (r.deaths*h + w.death(lineBin(line))) / total, exp: r.exp * h / total, adena: r.adena * h / total, hours: h}
}

// reference writes the deaths an hour of the run's own stays 24 to 35 under their leader, on the
// spot only as outcomes.jsonl counts them and with their claims' walks charged as an arm's are.
func (e *nearEnv) reference(x *deepRun, claims []*deepClaim, speed float64) {
	var spot, charged []paired
	for _, c := range claims {
		r := rate{}
		for _, s := range c.stays {
			if bin := deepBin(int(s.Level) - e.tops[s.Spot]); bin == "24-29" || bin == "30-35" {
				r.hours += s.Minutes / 60
				r.deaths += float64(s.Deaths)
				r.exp += s.Exp
				r.adena += s.Adena
			}
		}
		if r.hours <= 0 {
			continue
		}
		r.deaths, r.exp, r.adena = r.deaths/r.hours, r.exp/r.hours, r.adena/r.hours
		spot = append(spot, paired{c.key.account, r.hours, r, r})
		v := charge(r, r.hours, c.line, speed, &x.walks)
		charged = append(charged, paired{c.key.account, r.hours, v, v})
	}
	a, _ := sums(spot)
	b, _ := sums(charged)
	e.t.Logf("%s: the run's stays 24 to 35 under, %.1f h: %.3f deaths an hour on the spot, %.3f with their claims' walks", x.name, a.hours, a.deaths, b.deaths)
}

// binRecord is the record of the other leaders' party stays of a gap bin near level.
func binRecord(stays []pstay, tops map[string]int, bin string, level int32, leader string) (rate, bool) {
	return rateOf(stays, func(s pstay) bool {
		top, ok := tops[s.Spot]
		return ok && s.party() && s.account != leader && deepBin(int(s.Level)-top) == bin && max(s.Level-level, level-s.Level) <= recordLevels
	})
}

// judge writes arm k's picks beside the control's over the claims keep keeps.
func (e *nearEnv) judge(x *deepRun, claims []*deepClaim, picks [][]deepPick, k int, name, mode string, keep func(*deepClaim) bool, records []pstay, speed float64) {
	t := e.t
	var total, changed, none, onlyControl, onlyArm, trips int
	var recorded, filled, moved, raw []paired
	bins := [2]map[string]int{{}, {}}
	var lines [2]float64
	var size, share [2]float64
	var shapes float64
	for i, c := range claims {
		if !keep(c) {
			continue
		}
		total++
		base, got := picks[i][0], picks[i][k]
		if got.trip {
			trips++
		}
		switch {
		case base.spot == "" && got.spot == "":
			none++
			continue
		case base.spot == "":
			onlyArm++
			continue
		case got.spot == "":
			onlyControl++
			continue
		}
		if got.spot != base.spot {
			changed++
		}
		h := c.hours()
		if h <= 0 {
			continue
		}
		var own, fill, bare [2]rate
		var ownOK, fillOK [2]bool
		for j, p := range []deepPick{base, got} {
			bin := deepBin(int(c.level) - e.tops[p.spot])
			bins[j][bin]++
			lines[j] += p.line
			r, ok := spotRecord(records, p.spot, c.level, c.key.account)
			ownOK[j] = ok
			if !ok {
				r, fillOK[j] = binRecord(records, e.tops, bin, c.level, c.key.account)
			} else {
				fillOK[j] = true
			}
			v := charge(r, h, p.line, speed, &x.walks)
			own[j], fill[j], bare[j] = v, v, r
		}
		if ownOK[0] && ownOK[1] {
			recorded = append(recorded, paired{c.key.account, h, own[0], own[1]})
			raw = append(raw, paired{c.key.account, h, bare[0], bare[1]})
			if got.spot != base.spot {
				moved = append(moved, paired{c.key.account, h, own[0], own[1]})
			}
			var sh [2]shape
			for j, p := range []deepPick{base, got} {
				sh[j] = recordShape(records, p.spot, c.level, c.key.account)
			}
			for j := range sh {
				size[j] += sh[j].size * h
				share[j] += sh[j].share * h
			}
			shapes += h
		}
		if fillOK[0] && fillOK[1] {
			filled = append(filled, paired{c.key.account, h, fill[0], fill[1]})
		}
	}
	t.Logf("%s, %s, %s: %d claims, %d changed, none for both %d, only the arm %d, only the control %d, trips %d; mean line %.0f -> %.0f; by gap %s -> %s; record stays' party %.2f -> %.2f, leader's share %.2f -> %.2f",
		x.name, mode, name, total, changed, none, onlyArm, onlyControl, trips,
		lines[0]/float64(max(total-none-onlyArm-onlyControl, 1)), lines[1]/float64(max(total-none-onlyArm-onlyControl, 1)),
		binCounts(bins[0]), binCounts(bins[1]), size[0]/shapes, size[1]/shapes, share[0]/shapes, share[1]/shapes)
	for _, y := range []struct {
		name  string
		pairs []paired
	}{{"on record", recorded}, {"on record, changed picks", moved}, {"on record, walk not charged", raw}, {"bin filled", filled}} {
		if len(y.pairs) == 0 {
			t.Logf("%s, %s, %s, %s: no pair", x.name, mode, name, y.name)
			continue
		}
		co, ar := sums(y.pairs)
		lo, hi := spread(y.pairs, 2000)
		t.Logf("%s, %s, %s, %s: %d claims, %.1f h; control -> arm: deaths %.3f -> %.3f (diff %+.3f..%+.3f), exp %.1fM -> %.1fM (%+.1f..%+.1f), adena %.2fM -> %.2fM (%+.2f..%+.2f)",
			x.name, mode, name, y.name, len(y.pairs), co.hours, co.deaths, ar.deaths, lo.deaths, hi.deaths,
			co.exp/1e6, ar.exp/1e6, lo.exp/1e6, hi.exp/1e6, co.adena/1e6, ar.adena/1e6, lo.adena/1e6, hi.adena/1e6)
	}
}

func binCounts(m map[string]int) string {
	var out []string
	for _, b := range deepBins {
		out = append(out, fmt.Sprintf("%s:%d", b, m[b]))
	}
	return "[" + strings.Join(out, " ") + "]"
}

// shape is the mean party size and leader's share of the stays a record is made of.
type shape struct{ size, share float64 }

func recordShape(stays []pstay, spot string, level int32, leader string) (out shape) {
	var hours float64
	for _, s := range stays {
		if s.party() && s.Spot == spot && s.account != leader && max(s.Level-level, level-s.Level) <= recordLevels {
			h := s.Minutes / 60
			out.size += float64(s.size) * h
			out.share += s.share * h
			hours += h
		}
	}
	if hours > 0 {
		out.size, out.share = out.size/hours, out.share/hours
	}
	return out
}

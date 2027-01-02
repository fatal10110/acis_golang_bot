package spots_test

import (
	"cmp"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/actor/player"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestReplayPartyNear is the replay of a party leader's near picks of a run (#1591): the claims a
// leader made of a spot whose highest monster is at most nearGap levels under it, which hold
// nearly half the deaths at party spots. Each claim is picked again with the new brain's real rule
// "spot" and the party's hooks on the shipped datapack and geodata, from where the leader last
// was before the claim, with the spots the run's other stays hold then: claimed by their parties'
// size ("held claimed") or all left out ("held left out"). The arms are the pick as it is (the
// control, the model scaled per claim to what the run's own stay recorded), a floor on die/kill
// for near spots, and every near spot refused, each also with the band's floor under its top
// monster dropped when the pick finds nothing (option A of #1373). No arm is the bot's rule.
//
// An arm's pick is judged against the control's by the record of other leaders' party stays at the
// two spots, never by the reading the floor selects on nor by what the replaced stay did. The
// report is in docs/unfamiliar-spot-deaths.md, "A party's near picks, replayed". It logs
// aggregates only. It skips without BOT_DATAPACK_XML, BOT_THIN_RUN (run directories with
// outcomes.jsonl, ui.log.final and bots-final.json, comma separated: their records pool) and the
// navigation (BOT_NAV_GEODATA, BOT_NAV_GEOENGINE, BOT_NAV_GEODATA_CACHE, BOT_NAV_CACHE).
//
//	BOT_DATAPACK_XML=... BOT_THIN_RUN=night6dir,night7dir BOT_NAV_...=... go test ./internal/brain/spots -run TestReplayPartyNear -timeout 30m -v
func TestReplayPartyNear(t *testing.T) {
	xmlDir, runs := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_THIN_RUN")
	files := botclient.NavFiles{
		Geodata: os.Getenv("BOT_NAV_GEODATA"), Geoengine: os.Getenv("BOT_NAV_GEOENGINE"),
		Cache: os.Getenv("BOT_NAV_GEODATA_CACHE"), NavCache: os.Getenv("BOT_NAV_CACHE"), LRUBytes: nav.DefaultMemberCacheBytes,
	}
	if xmlDir == "" || runs == "" || files.Geodata == "" || files.Geoengine == "" || files.Cache == "" || files.NavCache == "" {
		t.Skip("BOT_DATAPACK_XML, BOT_THIN_RUN or BOT_NAV_* not set")
	}
	e := newNearEnv(t, xmlDir, files)

	var all []pstay
	var claims []*nearClaim
	for _, dir := range strings.Split(runs, ",") {
		stays, cs := e.readRun(dir)
		all, claims = append(all, stays...), append(claims, cs...)
	}
	if len(claims) == 0 {
		t.Fatal("no near claim joined")
	}

	arms := []arm{
		{name: "control, model as it is", raw: true},
		{name: "control"},
		{name: "floor 2.5", floor: 2.5},
		{name: "floor 3", floor: 3},
		{name: "floor 4", floor: 4},
		{name: "no near spot", floor: math.Inf(1)},
		{name: "floor 2.5 + lower spots", floor: 2.5, low: true},
		{name: "floor 3 + lower spots", floor: 3, low: true},
		{name: "no near spot + lower spots", floor: math.Inf(1), low: true},
	}
	e.calibrate(claims)
	e.logParties(claims, all)
	for _, leftOut := range []bool{false, true} {
		e.replay(claims, all, arms, leftOut)
	}
}

// TestReplayPartyAdena is the adena of a run's party stays at near and at lower spots (#1591): per
// run, a night's totals and whether a few stays make them, and the record of the spot left out,
// which an arm may still pick; over all the runs, the near stays' deaths by the die/kill each
// recorded. It skips without BOT_DATAPACK_XML and
// BOT_THIN_RUN (as TestReplayPartyNear, without the navigation).
func TestReplayPartyAdena(t *testing.T) {
	xmlDir, runs := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_THIN_RUN")
	if xmlDir == "" || runs == "" {
		t.Skip("BOT_DATAPACK_XML or BOT_THIN_RUN not set")
	}
	dp, err := datapack.Load(xmlDir)
	if err != nil {
		t.Fatal(err)
	}
	tops := make(map[string]int)
	for _, sp := range dp.Spots() {
		tops[sp.Maker] = sp.MaxLevel
	}
	var near []pstay
	for _, dir := range strings.Split(runs, ",") {
		f, err := os.Open(filepath.Join(dir, "outcomes.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		stays, err := readPartyStays(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		var fleet float64
		by := make(map[string][]pstay)
		for _, s := range stays {
			if s.Brain == "new" {
				fleet += s.Adena
			}
			if top, ok := tops[s.Spot]; ok && s.party() {
				class := gapClass(s.Level, top)
				by[class] = append(by[class], s)
			}
		}
		for _, class := range []string{"near", "mid", "low"} {
			x := splitAdena(by[class])
			t.Logf("%s, %s: %d stays, %.0f h, adena %.0fM of the %.0fM of all stays; %.1fM an hour, the middle stay %.1fM, without the top twentieth of stays %.1fM (they hold %.0f %%)",
				filepath.Base(dir), class, x.n, x.hours, x.rate*x.hours/1e6, fleet/1e6, x.rate/1e6, x.median/1e6, x.trimmed/1e6, 100*x.topPart)
		}
		near = append(near, by["near"]...)
		if r, ok := rateOf(stays, func(s pstay) bool {
			return s.Party >= 2 && s.Brain == "new" && strings.HasPrefix(s.Spot, nearExcluded)
		}); ok {
			t.Logf("%s, %s, left out: %.1f h, %.2f deaths an hour, exp %.1fM, adena %.1fM",
				filepath.Base(dir), nearExcluded, r.hours, r.deaths, r.exp/1e6, r.adena/1e6)
		}
	}
	edges := []float64{0, 1.6, 2, 2.5, 3, math.Inf(1)}
	for k := range len(edges) - 1 {
		var h, died float64
		for _, s := range near {
			if x := s.ModelDie / s.ModelKill; x >= edges[k] && x < edges[k+1] {
				h, died = h+s.Minutes/60, died+float64(s.Deaths)
			}
		}
		t.Logf("near stays of all runs, die/kill %.1f to %.1f: %.1f h, %.2f leader deaths an hour", edges[k], edges[k+1], h, died/h)
	}
}

type nearClock struct{ now time.Time }

func (c *nearClock) Now() time.Time                         { return c.now }
func (c *nearClock) NewTimer(time.Duration) botclient.Timer { return nil }

type nearEnv struct {
	t      *testing.T
	nav    *botclient.Nav
	tm     *botclient.TravelMap
	levels *player.LevelTable
	list   []datapack.Spot
	index  map[string]int
	tops   map[string]int
	towns  []botclient.Point
	// learnable is tm with the class trees less the heals a bot cannot learn; nil without an arm
	// that reads it. every joins the claims of every gap, not the near ones alone.
	learnable *botclient.TravelMap
	every     bool
	// log is the logger of the bots built while it is set; else they log nothing.
	log *slog.Logger
}

func newNearEnv(t *testing.T, xmlDir string, files botclient.NavFiles) *nearEnv {
	t.Helper()
	quiet := slog.New(slog.DiscardHandler)
	n, closeNav, err := botclient.OpenNav(files, xmlDir, quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeNav() })
	dp, err := datapack.Load(xmlDir)
	if err != nil {
		t.Fatal(err)
	}
	levels, err := xml.LoadPlayerLevels(filepath.Join(xmlDir, "playerLevels.xml"))
	if err != nil {
		t.Fatal(err)
	}
	list, _, _ := n.DrySpots(dp.Spots(), botclient.DefaultSpotDryShare)
	if err := spots.MarkGated(list, dp.Zones.Sieges, xmlDir, n, quiet); err != nil {
		t.Fatal(err)
	}
	e := &nearEnv{
		t: t, nav: n, levels: levels, list: list, tm: botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig()),
		index: map[string]int{}, tops: map[string]int{},
	}
	for i := range list {
		e.index[list[i].Maker] = i
	}
	for _, sp := range dp.Spots() {
		e.tops[sp.Maker] = sp.MaxLevel
	}
	return e
}

// who is a bot of the run's bots-final.json, by its character's name.
type who struct {
	account      string
	class, level int32
}

type nearMember struct {
	name         string
	class, level int32
}

// nearClaim is one claim of a near spot and the party stays it held.
type nearClaim struct {
	key          claimKey
	spot         string
	level, class int32
	role         string
	stays        []pstay
	members      []nearMember
	from         botclient.Point
	// placed is a claim picked from where the leader last was, not from its spot.
	placed bool
	// narrow is a band within the level window, which alone option A widens.
	narrow        bool
	margin, scale float64
}

func (c *nearClaim) hours() (h float64) {
	for _, s := range c.stays {
		h += s.Minutes / 60
	}
	return h
}

// readRun is the run's stays, the party ones joined to their leaders, and its near claims.
func (e *nearEnv) readRun(dir string) ([]pstay, []*nearClaim) {
	t := e.t
	t.Helper()
	open := func(name string) *os.File {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	stays, err := readPartyStays(open("outcomes.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := readAccounts(open("ui.log.final"))
	if err != nil {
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
	if err := json.NewDecoder(open("bots-final.json")).Decode(&bots); err != nil {
		t.Fatal(err)
	}
	class := make(map[string]int32)
	byName := make(map[string]who)
	for _, b := range bots {
		class[b.Account] = b.Class
		byName[b.Live.Character] = who{b.Account, b.Class, b.Live.Level}
		if b.Live.TownName != "" && !slices.Contains(e.towns, b.Live.Town) {
			e.towns = append(e.towns, b.Live.Town)
		}
	}

	var near, joined, unlinked, ambiguous, noPlace int
	byKey := make(map[claimKey]*nearClaim)
	var claims []*nearClaim
	for i := range stays {
		s := &stays[i]
		if !s.party() {
			continue
		}
		top, known := e.tops[s.Spot]
		isNear := known && gapClass(s.Level, top) == "near"
		if isNear {
			near++
		}
		// wanted is a stay the replay claims from: a near one, or with every one of any gap.
		wanted := isNear || e.every && known
		k, ok, many := joinStay(*s, accounts, class)
		if !ok {
			if wanted && many {
				ambiguous++
			} else if wanted {
				unlinked++
			}
			continue
		}
		a := accounts[k.account]
		var members []nearMember
		var levels []int32
		lo, hi := s.Level, s.Level
		for _, name := range a.membersAt(k.at) {
			m, found := byName[name]
			if !found {
				continue
			}
			level := m.level
			if ma := accounts[m.account]; ma != nil {
				if l, ok := ma.levelNear(k.at); ok {
					level = l
				}
			}
			lo, hi = min(lo, level), max(hi, level)
			members, levels = append(members, nearMember{name, m.class, level}), append(levels, level)
		}
		policy := botclient.DefaultPersona().Spots
		s.account, s.share = k.account, leaderShare(s.Level, levels)
		s.size, s.wide = 1+len(members), policy.WideBand(int(lo), int(hi))
		if !wanted {
			continue
		}
		joined++
		c := byKey[k]
		if c == nil {
			c = &nearClaim{key: k, spot: s.Spot, level: s.Level, class: s.Class, role: s.Role, margin: s.Margin, members: members, narrow: !s.wide}
			from, ok := e.from(a, k.at, c.spot)
			if !ok {
				noPlace++
			}
			c.from, c.placed = from, ok
			byKey[k] = c
			claims = append(claims, c)
		}
		c.stays = append(c.stays, *s)
	}
	var narrow int
	for _, c := range claims {
		if c.narrow {
			narrow++
		}
	}
	t.Logf("%s: %d near stays; of the stays claimed from, %d joined to %d claims (%d of a narrow band), %d unlinked, %d more than one leader fits; %d claims picked from their spot (no place in reach before)",
		filepath.Base(dir), near, joined, len(claims), narrow, unlinked, ambiguous, noPlace)
	return stays, claims
}

// from is where the leader stood when it claimed spot: its last place before, a restart's being the
// nearest town; false, and the spot's own centre, with none within the pick's reach of it.
func (e *nearEnv) from(a *account, at time.Time, spot string) (botclient.Point, bool) {
	center := func(maker string) (botclient.Point, bool) {
		i, ok := e.index[maker]
		if !ok {
			return botclient.Point{}, false
		}
		sp := &e.list[i]
		return botclient.Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z}, true
	}
	own, _ := center(spot)
	p, ok := a.placeBefore(at)
	if !ok {
		return own, false
	}
	var got botclient.Point
	switch {
	case p.maker != "":
		if got, ok = center(p.maker); !ok {
			return own, false
		}
	case p.town && len(e.towns) > 0:
		got = slices.MinFunc(e.towns, func(x, y botclient.Point) int {
			return cmp.Compare(math.Hypot(float64(x.X-p.x), float64(x.Y-p.y)), math.Hypot(float64(y.X-p.x), float64(y.Y-p.y)))
		})
	default:
		got = botclient.Point{X: p.x, Y: p.y, Z: p.z}
	}
	if math.Hypot(float64(got.X-own.X), float64(got.Y-own.Y)) > float64(botclient.DefaultPersona().Spots.Wander) {
		return own, false
	}
	return got, true
}

type nearBot struct {
	s     *spots.Spots
	tr    *trip.Trip
	wk    *walk.Walker
	prof  charmodel.Profile
	build func() facts.Build
}

// bot is a leader of claim c standing at from at its claim's time, with its members beside it, under
// arm a.
func (e *nearEnv) bot(c *nearClaim, reg *botclient.SpotRegistry, a arm, lowered bool, held map[string]int, from botclient.Point) *nearBot {
	at := c.key.at
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: 1}, at)
	w.SetGround(e.nav.Engine)
	self := &w.Self
	self.Name, self.ClassID, self.Level, self.RunSpeed = c.key.account, c.class, c.level, 140
	row, _ := charmodel.ClassRow(c.class, false)
	f, _ := e.tm.RefFighter(c.class, row.Shoots(), int(c.level))
	o := &nearBot{prof: f.Profile}
	self.MaxHP, self.HP = int32(o.prof.MaxHP), int32(o.prof.MaxHP)
	self.PAtk, self.PDef, self.Evasion = int32(o.prof.PAtk), int32(o.prof.PDef), int32(o.prof.Evasion)
	self.Accuracy, self.PAtkSpd = int32(o.prof.Accuracy), int32(o.prof.PAtkSpd)
	w.Apply(botclient.StopMove{ObjectID: 1, Pos: from}, at)
	w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 2, TemplateID: 57, Count: 100_000_000}}}, at)

	p := botclient.DefaultPersona()
	p.IdleChance = 0
	p.Role = botclient.RoleDamage
	if c.role == "support" {
		p.Role = botclient.RoleSupport
	}
	if !a.raw && c.scale > 0 {
		p.Spots.Margin = c.margin * c.scale
	}
	if lowered {
		p.Spots.Above = 1000
	}
	cfg := &botclient.BrainConfig{Persona: p, Spots: reg, Travel: e.tm}
	var names []string
	var members []botclient.PartyMember
	var places []botclient.PartyMemberAt
	for i, m := range c.members {
		id := int32(10 + i)
		names = append(names, m.name)
		members = append(members, botclient.PartyMember{ObjectID: id, Name: m.name, ClassID: m.class, Level: m.level, HP: 1000, MaxHP: 1000, MP: 2000, MaxMP: 2000})
		places = append(places, botclient.PartyMemberAt{ObjectID: id, Pos: from})
	}
	cfg.AttachLink()
	cfg.Link().SetParty(botclient.Command{Kind: botclient.CommandLead, Arg: strings.Join(names, " ")})
	w.Apply(botclient.PartySmallWindowAll{LeaderID: 1, Loot: 1, Members: members}, at)
	w.Apply(botclient.PartyMemberPosition{Members: places}, at)

	quiet := cmp.Or(e.log, slog.New(slog.DiscardHandler))
	clock := &nearClock{at}
	o.wk = walk.New(w, clock, quiet, botmetrics.NewRegistry().NewBot(), e.nav, walk.Hooks{Dry: func() { o.s.Dry() }})
	var build kit.BuildCache
	o.build = func() facts.Build { return build.Get(self.ClassID, self.Level, &cfg.Persona, cfg) }
	o.s = spots.New(spots.Deps{
		World: w, Persona: &cfg.Persona, Cfg: cfg, Walker: o.wk, Clock: clock, Log: quiet,
		Build: o.build,
	})
	o.tr = trip.New(trip.Deps{World: w, Persona: &cfg.Persona, Cfg: cfg, Walker: o.wk, Spots: o.s, Log: quiet})
	partyCfg := cfg
	if a.learnable {
		other := *cfg
		other.Travel = e.learnable
		partyCfg = &other
	}
	lead := party.New(party.Deps{World: w, Persona: &cfg.Persona, Cfg: partyCfg, Spots: o.s, Trip: o.tr})
	h := o.s.Hooks()
	h.Profile = func() charmodel.Profile { return o.prof }
	h.Crew, h.MemberDie = lead.Crew, lead.MemberDie
	h.ClaimHunt, h.PartyExpRates = lead.ClaimHunt, lead.PartyExpRates
	h.PlanTrip, h.TripActive = o.tr.PlanTrip, o.tr.Active
	// The arm's refusals and the spots left out go through the breaker's seam, which every claim
	// path asks and the band's level test does not.
	h.DeathBars = func(sp *datapack.Spot, now time.Time) bool {
		if held[sp.Maker] > 0 && sp.Maker != c.spot {
			return true
		}
		var kill, die float64
		read := false
		if a.floor > 0 && !math.IsInf(a.floor, 1) && gapClass(c.level, sp.MaxLevel) == "near" {
			_, kill, die, read = o.s.PackOdds(sp, now)
		}
		return a.refuses(c.level, sp.MaxLevel, die, kill, read, cmp.Or(c.scale, 1), lowered)
	}
	return o
}

// calibrate scales each claim's model: the replay's die/kill at the run's own spot over the run's.
func (e *nearEnv) calibrate(claims []*nearClaim) {
	var scales []float64
	for _, c := range claims {
		i, ok := e.index[c.spot]
		s := c.stays[0]
		if !ok || s.ModelKill <= 0 || s.ModelDie <= 0 {
			continue
		}
		o := e.bot(c, botclient.NewSpotRegistry(e.list, 1), arm{raw: true}, false, nil, c.from)
		if _, kill, die, ok := o.s.PackOdds(&e.list[i], c.key.at); ok && kill > 0 {
			c.scale = die / kill / (s.ModelDie / s.ModelKill)
			scales = append(scales, c.scale)
		}
	}
	slices.Sort(scales)
	var ratios []float64
	for _, c := range claims {
		if s := c.stays[0]; s.ModelKill > 0 {
			ratios = append(ratios, s.ModelDie/s.ModelKill)
		}
	}
	slices.Sort(ratios)
	e.t.Logf("%d claims; recorded die/kill p10 %.2f p50 %.2f p90 %.2f; replay over recorded (%d claims) p10 %.2f p50 %.2f p90 %.2f",
		len(claims), at(ratios, .1), at(ratios, .5), at(ratios, .9), len(scales), at(scales, .1), at(scales, .5), at(scales, .9))
}

func at(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return math.NaN()
	}
	return sorted[int(q*float64(len(sorted)-1))]
}

// nearPick is what an arm picked: the spot's maker ("" for none), after a trip and with the band's
// floor dropped or not.
type nearPick struct {
	spot          string
	trip, lowered bool
}

// pick is the arm's pick for claim c: the rule's, after its trips picked again where each ends, and,
// for a narrow band under an arm with lower spots that found nothing, once more with them.
func (e *nearEnv) pick(c *nearClaim, reg *botclient.SpotRegistry, a arm, held map[string]int) nearPick {
	var got nearPick
	for _, lowered := range []bool{false, true} {
		if lowered && !(a.low && c.narrow) {
			break
		}
		got = nearPick{lowered: lowered}
		from := c.from
		for range 3 {
			o := e.bot(c, reg, a, lowered, held, from)
			o.s.Rule(c.key.at)
			farm := o.s.Farm()
			if farm.Held || farm.Beside {
				got.spot = reg.Spots()[farm.Spot].Maker
				o.s.Leave()
				return got
			}
			if !o.tr.Active() {
				break
			}
			got.trip, from = true, o.tr.Goal()
		}
	}
	return got
}

// registry holds the places of held, as the live registry would.
func (e *nearEnv) registry(held map[string]int) *botclient.SpotRegistry {
	reg := botclient.NewSpotRegistry(e.list, 1)
	reg.SetDropRates(botclient.DropRates{Item: 100, Spoil: 1, Currency: 1})
	reg.SetKillFalloff(botclient.KillFalloff{Gap: 5, Factor: 1})
	for name, n := range held {
		if i, ok := e.index[name]; ok {
			reg.ClaimOverN([]int{i}, n)
		}
	}
	return reg
}

// loss is the exp a death takes at level, before any raise gives a part back.
func (e *nearEnv) loss(level int32) float64 {
	now, ok := e.levels.Level(int(level))
	next, more := e.levels.Level(int(level) + 1)
	if !ok || !more {
		return 0
	}
	return float64(next.RequiredExpToLevelUp-now.RequiredExpToLevelUp) * now.ExpLossAtDeath / 100
}

// armTally is what an arm's picks were and how they judge against the control's.
type armTally struct {
	// classes counts the picks by gap class, "none" for none.
	classes                                map[string]int
	trips, broke, lowered, same, sameAsRun int
	// lost and lostBroke are the claims with no spot, and likely a break, where the control has one.
	lost, lostBroke, accepts int
	spots                    map[string]int
	// recorded pairs the claims where both picks' spots have a record of their own, filled every claim
	// with two picks, a spot without one read by its gap class's.
	recorded, filled, placed   []paired
	netRec, netFill, netPlaced [2]float64
}

func (e *nearEnv) replay(claims []*nearClaim, all []pstay, arms []arm, leftOut bool) {
	t := e.t
	tallies := make([]armTally, len(arms))
	for k := range tallies {
		tallies[k] = armTally{classes: map[string]int{}, spots: map[string]int{}}
	}
	var farmed struct{ h, deaths, exp, adena, net float64 }
	// own judges the judge: the run's spots by the other leaders' record against what was done there.
	var own struct{ h, record, died float64 }
	leaders, at := map[string]bool{}, map[string]bool{}
	control := slices.IndexFunc(arms, func(a arm) bool { return a.name == "control" })
	for _, c := range claims {
		h := c.hours()
		leaders[c.key.account], at[c.spot] = true, true
		for _, s := range c.stays {
			farmed.h += s.Minutes / 60
			farmed.deaths += float64(s.Deaths)
			farmed.exp += s.Exp
			farmed.adena += s.Adena
			farmed.net += s.Exp - float64(s.Deaths)*e.loss(c.level)
		}
		// held is, by the minutes from the claim, the places others hold.
		held := func(after time.Duration) (*botclient.SpotRegistry, map[string]int) {
			taken := heldSpots(all, c.key.at.Add(after), c.key.account)
			if leftOut {
				return e.registry(nil), taken
			}
			return e.registry(taken), nil
		}
		if r, found := spotRecord(all, c.spot, c.level, c.key.account); found {
			var died float64
			for _, s := range c.stays {
				died += float64(s.Deaths)
			}
			own.h, own.record, own.died = own.h+h, own.record+r.deaths*h, own.died+died
		}
		reg, out := held(0)
		picks := make([]nearPick, len(arms))
		for k, a := range arms {
			picks[k] = e.pick(c, reg, a, out)
		}
		judge := func(spot string) (own, filled rate, recorded, ok bool) {
			if r, found := spotRecord(all, spot, c.level, c.key.account); found {
				return r, r, true, true
			}
			r, found := classRecord(all, e.tops, gapClass(c.level, e.tops[spot]), c.level, c.key.account)
			return rate{}, r, false, found
		}
		for k, a := range arms {
			y, p := &tallies[k], picks[k]
			o := e.bot(c, reg, a, false, out, c.from)
			if i, found := e.index[c.spot]; found {
				lo, hi, _ := o.s.FitBand()
				if o.s.FitsBand(&e.list[i], lo, hi, c.key.at) || o.s.Fits(&e.list[i], c.key.at) {
					y.accepts++
				}
			}
			if p.trip {
				y.trips++
			}
			if p.spot == "" {
				y.classes["none"]++
				// A party breaks after NoSpotFor (15 minutes) with no spot: ask again as the
				// others move on.
				broke := true
				for _, after := range []time.Duration{5 * time.Minute, 10 * time.Minute, 15 * time.Minute} {
					later, gone := held(after)
					if e.pick(c, later, a, gone).spot != "" {
						broke = false
						break
					}
				}
				if broke {
					y.broke++
				}
				if picks[control].spot != "" {
					y.lost++
					if broke {
						y.lostBroke++
					}
				}
				continue
			}
			if p.lowered {
				y.lowered++
			}
			y.classes[gapClass(c.level, e.tops[p.spot])]++
			y.spots[p.spot]++
			if p.spot == c.spot {
				y.sameAsRun++
			}
			base := picks[control]
			if p.spot == base.spot {
				y.same++
			}
			if base.spot == "" {
				continue
			}
			co, cf, crec, cok := judge(base.spot)
			ao, af, arec, aok := judge(p.spot)
			loss := e.loss(c.level)
			add := func(to *[]paired, net *[2]float64, x, z rate) {
				*to = append(*to, paired{c.key.account, h, x, z})
				net[0] += (x.exp - x.deaths*loss) * h
				net[1] += (z.exp - z.deaths*loss) * h
			}
			if crec && arec {
				add(&y.recorded, &y.netRec, co, ao)
			}
			if cok && aok {
				add(&y.filled, &y.netFill, cf, af)
				if c.placed {
					add(&y.placed, &y.netPlaced, cf, af)
				}
			}
		}
	}
	mode := "held claimed"
	if leftOut {
		mode = "held left out"
	}
	t.Logf("%s: %d claims of %d leaders at %d spots, %.1f h; the run's own stays: %.2f deaths an hour, exp %.1fM (net of deaths %.1fM), adena %.1fM",
		mode, len(claims), len(leaders), len(at), farmed.h, farmed.deaths/farmed.h, farmed.exp/farmed.h/1e6, farmed.net/farmed.h/1e6, farmed.adena/farmed.h/1e6)
	t.Logf("%s: at the run's own spots with a record (%.1f h): %.2f deaths an hour by the other leaders' record, %.2f by the claims' own stays",
		mode, own.h, own.record/own.h, own.died/own.h)
	for k, a := range arms {
		y := &tallies[k]
		t.Logf("%s, %s: none the control has a spot for %d (likely break %d)", mode, a.name, y.lost, y.lostBroke)
		t.Logf("%s, %s: near %d, mid %d, low %d, none %d (likely break %d); trips %d, with lower spots %d; accepts the run's spot %d, picks it %d, the control's pick %d; %d spots, most %s",
			mode, a.name, y.classes["near"], y.classes["mid"], y.classes["low"], y.classes["none"], y.broke, y.trips, y.lowered,
			y.accepts, y.sameAsRun, y.same, len(y.spots), top(y.spots, 3))
		for _, x := range []struct {
			name  string
			pairs []paired
			net   [2]float64
		}{{"on record", y.recorded, y.netRec}, {"class filled", y.filled, y.netFill}, {"class filled, place known", y.placed, y.netPlaced}} {
			if len(x.pairs) == 0 {
				t.Logf("%s, %s, %s: no pair", mode, a.name, x.name)
				continue
			}
			co, ar := sums(x.pairs)
			lo, hi := spread(x.pairs, 2000)
			leaders := map[string]bool{}
			for _, p := range x.pairs {
				leaders[p.leader] = true
			}
			t.Logf("%s, %s, %s: %d claims, %d leaders, %.1f h; control -> arm: deaths %.2f -> %.2f (diff %+.2f..%+.2f), exp %.1fM -> %.1fM (%+.1f..%+.1f), net %.1fM -> %.1fM, adena %.1fM -> %.1fM (%+.1f..%+.1f)",
				mode, a.name, x.name, len(x.pairs), len(leaders), co.hours, co.deaths, ar.deaths, lo.deaths, hi.deaths,
				co.exp/1e6, ar.exp/1e6, lo.exp/1e6, hi.exp/1e6, x.net[0]/co.hours/1e6, x.net[1]/co.hours/1e6,
				co.adena/1e6, ar.adena/1e6, lo.adena/1e6, hi.adena/1e6)
		}
	}
}

// top is the n spots picked most.
func top(picked map[string]int, n int) string {
	names := make([]string, 0, len(picked))
	for s := range picked {
		names = append(names, s)
	}
	slices.SortFunc(names, func(x, y string) int { return cmp.Or(cmp.Compare(picked[y], picked[x]), cmp.Compare(x, y)) })
	var b strings.Builder
	for _, s := range names[:min(n, len(names))] {
		fmt.Fprintf(&b, "%s %d, ", s, picked[s])
	}
	return strings.TrimSuffix(b.String(), ", ")
}

// logParties is how the near claims' parties compare with those whose stays are the record of a
// lower spot: the leader's exp share is what a record's exp does not carry over.
func (e *nearEnv) logParties(claims []*nearClaim, all []pstay) {
	type shape struct {
		n, wide     int
		size, share float64
	}
	add := func(x *shape, s pstay) {
		x.n++
		x.size += float64(s.size)
		x.share += s.share
		if s.wide {
			x.wide++
		}
	}
	var near, low shape
	for _, c := range claims {
		add(&near, c.stays[0])
	}
	for _, s := range all {
		if top, ok := e.tops[s.Spot]; ok && s.party() && s.account != "" && gapClass(s.Level, top) == "low" {
			add(&low, s)
		}
	}
	for _, x := range []struct {
		name string
		shape
	}{{"near claims", near}, {"stays at lower spots", low}} {
		e.t.Logf("%s: %d, %d of a wide band, party of %.2f, the leader's share of the party's exp %.2f",
			x.name, x.n, x.wide, x.size/float64(x.n), x.share/float64(x.n))
	}
	// What the few narrow bands found at a lower spot did there, beside the wide ones whose stays
	// make most of its record.
	for _, wide := range []bool{false, true} {
		r, ok := rateOf(all, func(s pstay) bool {
			top, known := e.tops[s.Spot]
			return known && s.party() && s.account != "" && s.wide == wide && gapClass(s.Level, top) == "low"
		})
		if ok {
			e.t.Logf("stays at lower spots, wide band %v: %.0f h, %.2f deaths an hour, exp %.1fM, adena %.1fM",
				wide, r.hours, r.deaths, r.exp/1e6, r.adena/1e6)
		}
	}
}

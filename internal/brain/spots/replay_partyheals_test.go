package spots_test

import (
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
	"github.com/fatal10110/acis_golang_bot/internal/nav"
)

// TestReplayPartyHeals replays a run's party claims of every gap with the crew's heals read from
// the class trees (the control) and from the trees less the heals a bot cannot learn (#1766): those
// whose spellbook no spawned merchant sells. Both arms are calibrated by the control's scale and
// the spots the run's other stays hold are left out. The two picks are judged by the record of
// other leaders' party stays, as TestReplayPartyNear judges them. It reports by the gap class of
// the run's spot, over every claim and over those whose pick changes, and the sit decision's
// verdict at the run's spot. The report is in docs/party-heal-model.md. It skips as
// TestReplayPartyNear; one run directory a call gives one night.
func TestReplayPartyHeals(t *testing.T) {
	xmlDir, runs := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_THIN_RUN")
	files := botclient.NavFiles{
		Geodata: os.Getenv("BOT_NAV_GEODATA"), Geoengine: os.Getenv("BOT_NAV_GEOENGINE"),
		Cache: os.Getenv("BOT_NAV_GEODATA_CACHE"), NavCache: os.Getenv("BOT_NAV_CACHE"), LRUBytes: nav.DefaultMemberCacheBytes,
	}
	if xmlDir == "" || runs == "" || files.Geodata == "" || files.Geoengine == "" || files.Cache == "" || files.NavCache == "" {
		t.Skip("BOT_DATAPACK_XML, BOT_THIN_RUN or BOT_NAV_* not set")
	}
	e := newNearEnv(t, xmlDir, files)
	e.every = true
	dropped := e.dropUnlearnable(xmlDir)

	var all []pstay
	var claims []*nearClaim
	for _, dir := range strings.Split(runs, ",") {
		stays, cs := e.readRun(dir)
		all, claims = append(all, stays...), append(claims, cs...)
	}
	e.calibrate(claims)

	got := make([]healClaim, len(claims))
	next := make(chan int)
	var wg sync.WaitGroup
	for range runtime.NumCPU() {
		wg.Go(func() {
			for i := range next {
				got[i] = e.replayHeals(claims[i], all, dropped, i%10 == 0)
			}
		})
	}
	started := time.Now()
	for i := range claims {
		if i%500 == 0 {
			t.Logf("claim %d of %d after %s", i, len(claims), time.Since(started).Round(time.Second))
		}
		next <- i
	}
	close(next)
	wg.Wait()

	var checked, unequal int
	for _, g := range got {
		if g.checked {
			checked++
			if g.picks[0] != g.picks[1] {
				unequal++
			}
		}
	}
	turnedBy := map[int32]int{}
	for _, g := range got {
		for _, class := range g.turned {
			turnedBy[class]++
		}
	}
	t.Logf("members turned from healer to attacker, over the claims, by class id: %v", turnedBy)
	// The spot left out of the record (#1688) can still be picked: it is then judged by its gap class.
	var excluded [2]int
	var excludedHours [2]float64
	for _, g := range got {
		for k, spot := range g.picks {
			if g.picks[0] != g.picks[1] && strings.HasPrefix(spot, nearExcluded) {
				excluded[k]++
				excludedHours[k] += g.hours
			}
		}
	}
	t.Logf("changed claims with a pick at %s: control %d (%.1f h), learnable %d (%.1f h)", nearExcluded, excluded[0], excludedHours[0], excluded[1], excludedHours[1])
	t.Logf("claims with no member that loses a heal, replayed under both: %d, picks differ %d", checked, unequal)
	if unequal > 0 {
		t.Errorf("%d claims that lose no heal pick differently: they cannot be counted unchanged unreplayed", unequal)
	}
	if !slices.ContainsFunc(got, func(g healClaim) bool { return g.class != "near" }) {
		t.Error("no claim but near ones: the replay judges every gap")
	}
	if !slices.ContainsFunc(got, func(g healClaim) bool { return g.picks[0] != g.picks[1] }) {
		t.Error("no pick differs: the learnable arm did not take the other trees")
	}
	for _, turned := range []bool{false, true} {
		e.reportHeals(fmt.Sprintf("a member turns attacker %v", turned), true, slices.DeleteFunc(slices.Clone(got), func(g healClaim) bool {
			return (len(g.turned) > 0) != turned || g.picks[0] == g.picks[1]
		}))
	}
	for _, class := range []string{"all", "near", "mid", "low"} {
		for _, changed := range []bool{false, true} {
			e.reportHeals(class, changed, slices.DeleteFunc(slices.Clone(got), func(g healClaim) bool {
				return class != "all" && g.class != class || changed && g.picks[0] == g.picks[1]
			}))
		}
	}
}

// dropUnlearnable builds e.learnable, and reports the skill ids it leaves out of the class trees:
// the heals whose spellbook (spellbooks.xml, level 1) no spawned merchant sells.
func (e *nearEnv) dropUnlearnable(xmlDir string) map[int32]bool {
	t := e.t
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(xmlDir, "spellbooks.xml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Books []struct {
			Skill int32 `xml:"skillId,attr"`
			Item  int32 `xml:"itemId,attr"`
		} `xml:"book"`
	}
	if err := xml.Unmarshal(raw, &doc); err != nil || len(doc.Books) == 0 {
		t.Fatalf("spellbooks.xml: %d books, %v", len(doc.Books), err)
	}
	dp, err := datapack.Load(xmlDir)
	if err != nil {
		t.Fatal(err)
	}
	book := make(map[int32]int32)
	for _, b := range doc.Books {
		book[b.Skill] = b.Item
	}
	classes, kept, dropped := learnableClasses(dp.Classes, dp.Skills, book, e.tm.SpawnedSold())
	dp.Classes = classes
	e.learnable = botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
	ids := func(m map[int32]bool) (out []int32) {
		for id := range m {
			out = append(out, id)
		}
		slices.Sort(out)
		return out
	}
	t.Logf("heals in the class trees: %d learnable %v, left out %v", len(kept), ids(kept), ids(dropped))
	return dropped
}

// learnableClasses is classes less the heals a bot cannot learn: those whose spellbook (books, by
// skill id: a book is asked at a skill's first level, without which no higher one is learned) is
// not in sold. kept and dropped are the heals' skill ids. classes is left as it is.
func learnableClasses(classes map[int32]datapack.Class, skills map[datapack.SkillRef]datapack.Skill, books map[int32]int32, sold map[int32]bool) (out map[int32]datapack.Class, kept, dropped map[int32]bool) {
	out, kept, dropped = make(map[int32]datapack.Class, len(classes)), map[int32]bool{}, map[int32]bool{}
	for id, cl := range classes {
		var grants []datapack.SkillGrant
		for _, g := range cl.Skills {
			_, heal := botclient.HealOf(skills[datapack.SkillRef{ID: g.ID, Level: int32(g.Level)}])
			if heal && books[g.ID] != 0 && !sold[books[g.ID]] {
				dropped[g.ID] = true
				continue
			}
			if heal {
				kept[g.ID] = true
			}
			grants = append(grants, g)
		}
		cl.Skills = grants
		out[id] = cl
	}
	return out, kept, dropped
}

// turns reports whether a member of class cl at level loses every heal the crew model counts for
// it (its Support kit's), which then counts it as an attacker.
func turns(cl datapack.Class, skills map[datapack.SkillRef]datapack.Skill, level int32, dropped map[int32]bool) bool {
	race, _ := datapack.ClassRace(cl.ID)
	var had, left bool
	for _, h := range botclient.CompileBuild(race, cl.ID, level, botclient.RoleSupport, botclient.BranchChoice{}).Kit.Heals {
		// A skill not granted yet is level 0, which the datapack has no heal at.
		lv := botclient.GrantedLevel(cl, h.Skill, int(level))
		if _, heal := botclient.HealOf(skills[datapack.SkillRef{ID: h.Skill, Level: int32(lv)}]); heal {
			had, left = true, left || !dropped[h.Skill]
		}
	}
	return had && !left
}

// healClaim is one claim under the two crews: 0 the tree's heals, 1 the learnable ones.
type healClaim struct {
	leader string
	class  string // the gap class of the run's spot
	level  int32
	hours  float64
	// died are the deaths of the claim's own stays.
	died              float64
	affected, checked bool
	// turned are the classes of the members that turn from healer to attacker (turns).
	turned                  []int32
	picks                   [2]string
	accepts, broke, carries [2]bool
	loss                    float64
	recorded, filled        *paired
}

func (e *nearEnv) replayHeals(c *nearClaim, all []pstay, dropped map[int32]bool, sample bool) healClaim {
	got := healClaim{
		leader: c.key.account, class: gapClass(c.level, e.tops[c.spot]), level: c.level,
		hours: c.hours(), loss: e.loss(c.level),
	}
	for _, s := range c.stays {
		got.died += float64(s.Deaths)
	}
	for _, m := range c.members {
		for _, g := range e.tm.Classes()[m.class].Skills {
			got.affected = got.affected || dropped[g.ID] && g.MinLevel <= int(m.level)
		}
		if turns(e.tm.Classes()[m.class], e.tm.Skills(), m.level, dropped) {
			got.turned = append(got.turned, m.class)
		}
	}
	gone := func(after time.Duration) map[string]int { return heldSpots(all, c.key.at.Add(after), c.key.account) }
	arms := []arm{{name: "control"}, {name: "learnable heals", learnable: true}}
	held := gone(0)
	for k, a := range arms {
		if k == 1 && !got.affected && !sample {
			got.picks[1], got.accepts[1], got.broke[1], got.carries[1] = got.picks[0], got.accepts[0], got.broke[0], got.carries[0]
			break
		}
		got.checked = got.checked || k == 1 && !got.affected
		reg := e.registry(nil)
		got.picks[k] = e.pick(c, reg, a, held).spot
		if got.picks[k] == "" {
			got.broke[k] = !slices.ContainsFunc([]time.Duration{5 * time.Minute, 10 * time.Minute, 15 * time.Minute}, func(after time.Duration) bool {
				return e.pick(c, reg, a, gone(after)).spot != ""
			})
		}
		o := e.bot(c, reg, a, false, held, c.from)
		if i, ok := e.index[c.spot]; ok {
			sp := &e.list[i]
			lo, hi, _ := o.s.FitBand()
			got.accepts[k] = o.s.FitsBand(sp, lo, hi, c.key.at) || o.s.Fits(sp, c.key.at)
			got.carries[k] = carries(o, sp, c.key.at)
		}
	}
	judge := func(spot string) (own, filled rate, recorded, ok bool) {
		if r, found := spotRecord(all, spot, c.level, c.key.account); found {
			return r, r, true, true
		}
		r, found := classRecord(all, e.tops, gapClass(c.level, e.tops[spot]), c.level, c.key.account)
		return rate{}, r, false, found
	}
	if got.picks[0] != "" && got.picks[1] != "" {
		co, cf, crec, cok := judge(got.picks[0])
		ao, af, arec, aok := judge(got.picks[1])
		if crec && arec {
			got.recorded = &paired{c.key.account, got.hours, co, ao}
		}
		if cok && aok {
			got.filled = &paired{c.key.account, got.hours, cf, af}
		}
	}
	return got
}

// carries is the sit decision's party verdict at sp (rest.partyCarries, less its persona gates):
// the fight passes the spot's margin with the plain hit alone and the MP of each healer pays for
// the HP it costs.
func carries(o *nearBot, sp *datapack.Spot, now time.Time) bool {
	bd := o.build()
	margin := o.s.FitMargin(&bd, sp)
	h := o.s.Hooks()
	if margin <= 0 || h.Crew == nil {
		return false
	}
	in := o.s.SpotInput(sp, &bd, margin, h.Crew(now))
	in.Step = charmodel.Attack{}
	f, ok := charmodel.PackFight(in)
	if !ok || f.Kill <= 0 || f.Die < in.Margin*f.Kill || len(in.Healers) == 0 {
		return false
	}
	return !slices.ContainsFunc(in.Healers, func(x charmodel.CrewHealer) bool {
		var hp float64
		for _, heal := range x.Heals {
			hp = max(hp, math.Floor(x.MP/heal.MPCost)*charmodel.HealAmount(x.Profile, heal))
		}
		return hp < f.HPLost
	})
}

func (e *nearEnv) reportHeals(class string, changed bool, got []healClaim) {
	name := class
	if changed {
		name += ", changed picks"
	}
	var hours, died, refusedHours, refusedDied float64
	var n struct{ affected, changed, runCtl, runAlt, refused, admitted, carryCtl, carryAlt, noneCtl, noneAlt, lost, lostBroke, gained int }
	count := func(p *int, b bool) {
		if b {
			*p++
		}
	}
	var recorded, filled []paired
	var netRec, netFill [2]float64
	for _, g := range got {
		hours, died = hours+g.hours, died+g.died
		if g.accepts[0] && !g.accepts[1] {
			refusedHours, refusedDied = refusedHours+g.hours, refusedDied+g.died
		}
		count(&n.affected, g.affected)
		count(&n.changed, g.picks[0] != g.picks[1])
		count(&n.runCtl, g.accepts[0])
		count(&n.runAlt, g.accepts[1])
		count(&n.refused, g.accepts[0] && !g.accepts[1])
		count(&n.admitted, !g.accepts[0] && g.accepts[1])
		count(&n.carryCtl, g.carries[0])
		count(&n.carryAlt, g.carries[1])
		count(&n.noneCtl, g.picks[0] == "")
		count(&n.noneAlt, g.picks[1] == "")
		count(&n.lost, g.picks[0] != "" && g.picks[1] == "")
		count(&n.lostBroke, g.picks[0] != "" && g.picks[1] == "" && g.broke[1])
		count(&n.gained, g.picks[0] == "" && g.picks[1] != "")
		for _, x := range []struct {
			pair  *paired
			pairs *[]paired
			net   *[2]float64
		}{{g.recorded, &recorded, &netRec}, {g.filled, &filled, &netFill}} {
			if p := x.pair; p != nil {
				*x.pairs = append(*x.pairs, *p)
				x.net[0] += (p.control.exp - p.control.deaths*g.loss) * p.hours
				x.net[1] += (p.option.exp - p.option.deaths*g.loss) * p.hours
			}
		}
	}
	t := e.t
	t.Logf("%s: %d claims, %.1f h, own deaths %.0f; affected %d, picks changed %d; run's spot accepted %d -> %d (refused %d, admitted %d); carry verdict %d -> %d; no pick %d -> %d (lost %d, likely break %d; gained %d)",
		name, len(got), hours, died, n.affected, n.changed, n.runCtl, n.runAlt, n.refused, n.admitted, n.carryCtl, n.carryAlt, n.noneCtl, n.noneAlt, n.lost, n.lostBroke, n.gained)
	t.Logf("%s: the claims whose run's spot is refused held %.1f h and %.0f own deaths", name, refusedHours, refusedDied)
	for _, x := range []struct {
		name  string
		pairs []paired
		net   [2]float64
	}{{"on record", recorded, netRec}, {"class filled", filled, netFill}} {
		if len(x.pairs) == 0 {
			t.Logf("%s, %s: no pair", name, x.name)
			continue
		}
		co, ar := sums(x.pairs)
		lo, hi := spread(x.pairs, 2000)
		t.Logf("%s, %s: %d claims, %.1f h; control -> learnable: deaths %.3f -> %.3f (diff %+.3f..%+.3f), exp %.2fM -> %.2fM (%+.2f..%+.2f), net %.2fM -> %.2fM, adena %.2fM -> %.2fM (%+.2f..%+.2f)",
			name, x.name, len(x.pairs), co.hours, co.deaths, ar.deaths, lo.deaths, hi.deaths,
			co.exp/1e6, ar.exp/1e6, lo.exp/1e6, hi.exp/1e6, x.net[0]/co.hours/1e6, x.net[1]/co.hours/1e6,
			co.adena/1e6, ar.adena/1e6, lo.adena/1e6, hi.adena/1e6)
	}
}

package botclient

// The replay of a demand party's bar (#1748): the organizer's choice with a
// bot's EarnHour counting a kill's worth twice, as the brains report it, and
// once, beside what the members really made in the run. Nothing here is read by
// the bot.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestReplayEarnCounts: counted once the kill's DROP and CURRENCY value leaves
// one copy, and a spoiler's SPOIL value and the hunt items' premium over their
// sale stay counted once either way.
func TestReplayEarnCounts(t *testing.T) {
	const npc, wanted, other int32 = 7, 1, 2
	tm := &TravelMap{
		drops: indexDrops(map[int32]datapack.NPC{npc: {Drops: []datapack.DropCategory{
			{Kind: datapack.DropKindDrop, Chance: 100, Drops: []datapack.Drop{{ItemID: wanted, Min: 1, Max: 1, Chance: 100}}},
			{Kind: datapack.DropKindSpoil, Chance: 100, Drops: []datapack.Drop{{ItemID: other, Min: 1, Max: 1, Chance: 100}}},
		}}}),
		prices:      map[int32]int32{wanted: 200},
		killValues:  map[int32]float64{npc: 150},
		spoilValues: map[int32]float64{npc: 40},
	}
	// The wanted item sells at 100 and hunts at 130: a premium of 30 a unit.
	l := &Ledger{Items: []LedgerItem{{Item: wanted, Hunt: 130, Outstanding: 5}}, at: map[int32]int{wanted: 0}}
	sp := &datapack.Spot{Monsters: []datapack.Mob{{NPCID: npc, Level: 40, Count: 3}}}
	perHour := 3600 / replayKillSeconds
	for _, c := range []struct {
		name   string
		spoils bool
		counts float64
		kill   float64
	}{
		{"twice", false, replayTwice, 150 + 150 + 30},
		{"once", false, replayOnce, 150 + 30},
		{"spoiler twice", true, replayTwice, 150 + 150 + 40 + 30},
		{"spoiler once", true, replayOnce, 150 + 40 + 30},
	} {
		got := replayEarn(tm, l, sp, 40, c.spoils, DefaultDropRates(), c.counts)
		if want := c.kill * perHour; math.Abs(got-want) > 1e-6 {
			t.Errorf("%s: %v an hour, want %v", c.name, got, want)
		}
	}
}

// replayMade is what the run says its bots made: the session meter's adena an
// hour by account (the server's obtain notices, so no sale of a drop), the
// adena an hour of the stays of the last hour by spot, class and level
// (outcomes.jsonl, the inventory's adena), the adena its solo stays took a kill
// over the datapack's at currency rate 1, their wall seconds a kill, and the
// demand parties its log formed.
type replayMade struct {
	meter             map[string]float64
	hour              map[replayStay][2]float64 // adena, minutes
	hours             float64
	currency, seconds []float64
	ledger            []string
	drive, driveFree  int
}

type replayStay struct {
	spot         string
	class, level int32
}

var (
	replayMeter  = regexp.MustCompile(`msg="session meter" account=(\S+) played_s=(\d+) .*? adena=(-?\d+)`)
	replayFormed = regexp.MustCompile(`msg="party demand formed" .* npc=(\d+) .* worth=(\S+) earn=(\S+)`)
)

// replayCurrency is the adena a kill of n drops at currency rate 1.
func replayCurrency(n datapack.NPC) (v float64) {
	for _, cat := range n.Drops {
		if cat.Kind != datapack.DropKindCurrency {
			continue
		}
		for d, chance := range dropChances(cat) {
			v += cat.Chance * chance / 10000 * float64(d.Min+d.Max) / 2
		}
	}
	return v
}

// readReplayMade streams run's log and outcomes; end is the run's end.
func readReplayMade(t *testing.T, run string, dp *datapack.Datapack, end time.Time) *replayMade {
	t.Helper()
	m := &replayMade{meter: map[string]float64{}, hour: map[replayStay][2]float64{}}
	open := func(name string) *os.File {
		f, err := os.Open(filepath.Join(run, name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	s := bufio.NewScanner(open("ui.log.final"))
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		if x := replayMeter.FindStringSubmatch(s.Text()); x != nil {
			played, _ := strconv.ParseFloat(x[2], 64)
			adena, _ := strconv.ParseFloat(x[3], 64)
			m.hours = max(m.hours, played/3600)
			if played >= 3600 {
				m.meter[x[1]] = adena / played * 3600
			}
		} else if x := replayFormed.FindStringSubmatch(s.Text()); x != nil {
			worth, _ := strconv.ParseFloat(x[2], 64)
			earn, _ := strconv.ParseFloat(x[3], 64)
			// A drive party's worth is its scrolls an hour, a demand party's adena.
			if worth > 1000 {
				m.ledger = append(m.ledger, fmt.Sprintf("npc %s worth %.0f earn %.0f", x[1], worth, earn))
				continue
			}
			m.drive++
			if earn == 0 {
				m.driveFree++
			}
		}
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	spots := map[string]*datapack.Spot{}
	all := dp.Spots()
	for i := range all {
		spots[all[i].Maker] = &all[i]
	}
	d := json.NewDecoder(bufio.NewReader(open("outcomes.jsonl")))
	for {
		var o struct {
			Start        time.Time `json:"start"`
			Spot         string    `json:"spot"`
			Class, Level int32
			Party        int     `json:"party"`
			Minutes      float64 `json:"minutes"`
			Adena        float64 `json:"adena"`
			Deaths       int     `json:"deaths"`
			Kills        int     `json:"kills"`
			Shared       int     `json:"kills_shared"`
		}
		if err := d.Decode(&o); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if o.Minutes <= 0 {
			continue
		}
		if sp := spots[o.Spot]; sp != nil && o.Party == 1 && o.Deaths == 0 && o.Shared == 0 && o.Kills >= 20 && o.Adena > 0 {
			var total, v float64
			for _, mob := range sp.Monsters {
				total += float64(mob.Count)
				v += float64(mob.Count) * replayCurrency(dp.NPCs[mob.NPCID]) * dropShare(int(o.Level), mob.Level)
			}
			if v > 0 {
				m.currency = append(m.currency, o.Adena/float64(o.Kills)/(v/total))
				m.seconds = append(m.seconds, o.Minutes*60/float64(o.Kills))
			}
		}
		from, to := o.Start, o.Start.Add(time.Duration(o.Minutes*float64(time.Minute)))
		if lo := end.Add(-time.Hour); from.Before(lo) {
			from = lo
		}
		if to.After(end.Add(time.Minute)) {
			to = end.Add(time.Minute)
		}
		if in := to.Sub(from).Minutes(); in > 0 {
			k := replayStay{o.Spot, o.Class, o.Level}
			h := m.hour[k]
			m.hour[k] = [2]float64{h[0] + o.Adena*min(in/o.Minutes, 1), h[1] + in}
		}
	}
	slices.Sort(m.currency)
	slices.Sort(m.seconds)
	return m
}

// quantile is the p quantile of the sorted vs, 0 of none.
func quantile(vs []float64, p float64) float64 {
	if len(vs) == 0 {
		return 0
	}
	return vs[int(p*float64(len(vs)-1))]
}

// replayHunt is a party of the replay beside what it could take and what its
// members made.
type replayHunt struct {
	p botparty.Party
	// take is what the hunt could pay at the run's rates: its hunt items sold at
	// their hunt price, no more units than are outstanding, and the adena its
	// kills drop.
	items, adena float64
	// made is the members' session meter adena an hour, hour their last hour's,
	// joined of n members.
	made, hour   float64
	n, joined    int
	free, noMade int
}

func (h replayHunt) take() float64 { return h.items + h.adena }

func (h replayHunt) key() string {
	return fmt.Sprint(h.p.Hunt.Spot, accountsOf(h.p))
}

func accountsOf(p botparty.Party) []string {
	out := []string{p.Leader.Account}
	for _, m := range p.Members {
		out = append(out, m.Account)
	}
	return out
}

// TestReplayEarnOnce replays the organizer's demand parties over a run's board
// (orders and earnings at the stock rates, as today) with a kill's worth counted
// twice in EarnHour, once, and with no earnings at all (the most any margin
// rule could form), and logs aggregates only. It skips without BOT_DATAPACK_XML
// and BOT_ORDERS_RUN (TestReplayOrderRates' run, outcomes.jsonl included).
func TestReplayEarnOnce(t *testing.T) {
	xml, run := os.Getenv("BOT_DATAPACK_XML"), os.Getenv("BOT_ORDERS_RUN")
	if xml == "" || run == "" {
		t.Skip("BOT_DATAPACK_XML or BOT_ORDERS_RUN not set")
	}
	dp, err := datapack.Load(xml)
	if err != nil {
		t.Fatal(err)
	}
	spots := dp.Spots()
	n := readReplayNight(t, run)
	tm := NewTravelMap(dp, DefaultSupplyConfig())
	rm := ratedDrops(NewTravelMap(dp, DefaultSupplyConfig()), replayRates)
	made := readReplayMade(t, run, dp, n.built)
	// The run's adena a kill over the datapack's: its currency rate and whatever
	// else lands in a solo stay's inventory.
	currency := quantile(made.currency, 0.5)
	t.Logf("run: %.1f h; solo stays %d: adena a kill over the datapack's at rate 1: p25 %.1f, p50 %.1f, p75 %.1f; wall seconds a kill p50 %.0f (the replay takes %.0f)",
		made.hours, len(made.currency), quantile(made.currency, 0.25), currency, quantile(made.currency, 0.75), quantile(made.seconds, 0.5), replayKillSeconds)
	t.Logf("run's log: %d demand parties by the ledger's orders (%s); %d drive parties, %d of them formed with earnings 0",
		len(made.ledger), strings.Join(made.ledger, "; "), made.drive, made.driveFree)

	account := func(b string) int { i, _ := strconv.Atoi(strings.TrimPrefix(b, "b")); return i }
	leaderSpot := map[string]string{}
	for _, b := range n.bots {
		leaderSpot[b.Live.Character] = b.Live.Spot
	}
	// lastHour is the bot's adena an hour over the last hour's stays at its spot,
	// class and level (one off allowed), at least ten minutes of them.
	lastHour := func(i int) (float64, bool) {
		lv := n.bots[i].Live
		spot := lv.Spot
		if spot == "" {
			spot = leaderSpot[lv.Leader]
		}
		for _, d := range []int32{0, -1, 1} {
			if h := made.hour[replayStay{spot, lv.ClassID, lv.Level + d}]; h[1] >= 10 {
				return h[0] / h[1] * 60, true
			}
		}
		return 0, false
	}
	var spotted, joined int
	for i, b := range n.bots {
		if b.Live.State != "online" || (b.Live.Spot == "" && leaderSpot[b.Live.Leader] == "") {
			continue
		}
		spotted++
		if _, ok := lastHour(i); ok {
			joined++
		}
	}
	t.Logf("run's last hour to %s: %d stays' keys; %d of %d online bots with a spot join one", n.built.Format(time.TimeOnly), len(made.hour), joined, spotted)

	for _, night := range []bool{false, true} {
		title := map[bool]string{false: "end of night", true: "night's posted demand"}[night]
		l := replayLedger(n, tm, night)
		dumpedOutstanding(n, l)
		v := newReplayView(l, spots)
		byNPC := func(npc int32) string {
			return fmt.Sprintf("#%d %s (%d)", v.rank[npc], dp.NPCs[npc].Name, dp.NPCs[npc].Level)
		}
		twice := replayCandidates(n, tm, l, spots, DefaultDropRates(), replayTwice)
		once := replayCandidates(n, tm, l, spots, DefaultDropRates(), replayOnce)
		none := slices.Clone(once)
		for i := range none {
			none[i].EarnHour = 0
		}
		cells := []struct {
			title string
			cands []botparty.Candidate
		}{{"twice (today)", twice}, {"once", once}, {"no earnings", none}}
		by := map[string]botparty.Candidate{}
		for _, c := range twice {
			by[c.Account] = c
		}
		onceBy := map[string]float64{}
		for _, c := range once {
			onceBy[c.Account] = c.EarnHour
		}

		hunt := func(p botparty.Party) replayHunt {
			h := replayHunt{p: p}
			o := v.hunts[v.rank[p.Hunt.NPC]-1]
			var hitters, share float64
			spoils := false
			for _, a := range accountsOf(p) {
				c, i := by[a], account(a)
				if p.Kills[a] > 0 {
					hitters++
					spoils = spoils || c.Spoils
				}
				h.n++
				if c.EarnHour == 0 {
					h.free++
				}
				if r, ok := made.meter[n.bots[i].Account]; ok {
					h.made += r
				} else {
					h.noMade++
				}
				if r, ok := lastHour(i); ok {
					h.hour += r
					h.joined++
				}
			}
			for _, s := range o.Spots {
				if s.Spot == p.Hunt.Spot {
					share = s.Share
				}
			}
			kills := hitters * share * 3600 / replayKillSeconds
			units := map[int32]float64{}
			for _, d := range rm.drops[p.Hunt.NPC] {
				if !d.spoil || spoils {
					units[d.item] += d.each
				}
			}
			for _, id := range o.Items {
				it, _ := l.Item(id)
				h.items += min(units[id]*kills, float64(it.Outstanding)) * float64(it.Hunt)
			}
			h.adena = kills * replayCurrency(dp.NPCs[p.Hunt.NPC]) * currency
			return h
		}
		line := func(h replayHunt) string {
			var e2, e1 float64
			for _, a := range accountsOf(h.p) {
				e2 += by[a].EarnHour
				e1 += onceBy[a]
			}
			return fmt.Sprintf("%s at %s: worth %.0f an hour; bar twice %.0f, once %.0f (%d of %d earn 0); could take at the run's rates %.0f (items %.0f, adena %.0f); members made %.0f (meter, %d without), last hour %.0f (%d of %d joined)",
				byNPC(h.p.Hunt.NPC), h.p.Hunt.Spot, h.p.Worth, e2, e1, h.free, h.n, h.take(), h.items, h.adena, h.made, h.noMade, h.hour, h.joined, h.n)
		}
		members := func(h replayHunt) string {
			var b strings.Builder
			for _, a := range accountsOf(h.p) {
				c, i := by[a], account(a)
				spoils := ""
				if c.Spoils {
					spoils = " spoils"
				}
				last := "-"
				if r, ok := lastHour(i); ok {
					last = fmt.Sprintf("%.0f", r)
				}
				fmt.Fprintf(&b, "\n    %s level %d class %d%s: earnings twice %.0f, once %.0f; made %.0f, last hour %s",
					c.Preset, c.Level, c.ClassID, spoils, c.EarnHour, onceBy[a], made.meter[n.bots[i].Account], last)
			}
			return b.String()
		}
		// summary is how many hunts' members would have earned no less than they
		// did, by each measure, and what is left of the margins.
		summary := func(hs []replayHunt) string {
			var worth, items, take, hour, ofHour int
			var ratio []float64
			for _, h := range hs {
				if h.p.Worth >= h.made {
					worth++
				}
				if h.items >= h.made {
					items++
				}
				if h.take() >= h.made {
					take++
				}
				if h.joined == h.n {
					ofHour++
					if h.take() >= h.hour {
						hour++
					}
				}
				if h.made > 0 {
					ratio = append(ratio, h.take()/h.made)
				}
			}
			slices.Sort(ratio)
			return fmt.Sprintf("worth at least what members made %d of %d; hunt items alone %d; could take at least it %d (last hour, all members joined: %d of %d); could take over made p50 %.3f, p90 %.3f, max %.3f",
				worth, len(hs), items, take, hour, ofHour, quantile(ratio, 0.5), quantile(ratio, 0.9), quantile(ratio, 1))
		}

		var earnings, ratios []float64
		var swaps, pairs int
		for i, c := range twice {
			if c.EarnHour == 0 {
				continue
			}
			ratios = append(ratios, once[i].EarnHour/c.EarnHour)
			earnings = append(earnings, c.EarnHour)
			// The drive ranks hitters of a level cut by earnings, cheapest first.
			for j := i + 1; j < len(twice); j++ {
				d := twice[j]
				if !c.Attacks || !d.Attacks || d.EarnHour == 0 || max(c.Level-d.Level, d.Level-c.Level) > 5 {
					continue
				}
				pairs++
				if (c.EarnHour-d.EarnHour)*(once[i].EarnHour-once[j].EarnHour) < 0 {
					swaps++
				}
			}
		}
		slices.Sort(ratios)
		slices.Sort(earnings)
		t.Logf("%s: %d bots, %d with earnings (median %.0f twice); once over twice p10 %.2f, p50 %.2f, p90 %.2f; attackers within 5 levels: %d of %d pairs swap order",
			title, len(twice), len(earnings), quantile(earnings, 0.5), quantile(ratios, 0.1), quantile(ratios, 0.5), quantile(ratios, 0.9), swaps, pairs)

		alone := make([]map[int32]replayHunt, len(cells))
		for i, cell := range cells {
			alone[i] = map[int32]replayHunt{}
			var all []replayHunt
			first := 0
			for j, o := range v.hunts {
				p, ok := replayParty(cell.cands, []botparty.HuntOrder{o}, n.built)
				if !ok {
					continue
				}
				h := hunt(p)
				alone[i][o.NPC] = h
				all = append(all, h)
				if j < 20 {
					first++
				}
			}
			t.Logf("%s, %s: a party forms alone for %d of %d orders, %d of the first 20; %s", title, cell.title, len(all), len(v.hunts), first, summary(all))
		}
		// What only counting once forms: the parties the bar's fall makes.
		var fresh []replayHunt
		var other []string
		var lines strings.Builder
		same := 0
		for _, o := range v.hunts {
			h, ok := alone[1][o.NPC]
			if !ok {
				continue
			}
			was, had := alone[0][o.NPC]
			switch {
			case !had:
				fresh = append(fresh, h)
			case was.key() == h.key():
				same++
			default:
				other = append(other, fmt.Sprintf("\n  was %s\n  is  %s", line(was), line(h)))
			}
		}
		for _, h := range fresh[:min(len(fresh), 10)] {
			fmt.Fprintf(&lines, "\n  %s%s", line(h), members(h))
		}
		t.Logf("%s, once against twice: %d parties the same, %d with another spot or members, %d formed only because the bar fell; of those %s%s%s",
			title, same, len(other), len(fresh), summary(fresh), lines.String(), strings.Join(other[:min(len(other), 5)], ""))

		// The two parties DefaultDemand stands, formed one after another at a
		// moment; then one round an hour over the night, the orders and members
		// of the round before cooling (Hold and Cooldown, an hour each). The
		// night has one snapshot of the bots, so this is an upper bound.
		for _, cell := range cells {
			cooled, orders := map[string]bool{}, map[int32]bool{}
			var night []replayHunt
			targets, taken := map[int32]int{}, map[string]bool{}
			for round := range max(int(made.hours), 1) {
				free := slices.DeleteFunc(slices.Clone(cell.cands), func(c botparty.Candidate) bool { return cooled[c.Account] })
				hunts := slices.DeleteFunc(slices.Clone(v.hunts), func(h botparty.HuntOrder) bool { return orders[h.NPC] })
				cooled, orders = map[string]bool{}, map[int32]bool{}
				var first strings.Builder
				for range botparty.DefaultDemand().Parties {
					p, ok := replayParty(free, hunts, n.built)
					if !ok {
						break
					}
					h := hunt(p)
					night = append(night, h)
					targets[p.Hunt.NPC]++
					orders[p.Hunt.NPC] = true
					for _, a := range accountsOf(p) {
						cooled[a], taken[a] = true, true
					}
					free = slices.DeleteFunc(free, func(c botparty.Candidate) bool { return cooled[c.Account] })
					hunts = slices.DeleteFunc(hunts, func(h botparty.HuntOrder) bool { return h.NPC == p.Hunt.NPC })
					fmt.Fprintf(&first, "\n  %s%s", line(h), members(h))
				}
				if round == 0 {
					t.Logf("%s, %s: formed at a moment%s", title, cell.title, first.String())
				}
			}
			var names []string
			for _, o := range v.hunts {
				if c := targets[o.NPC]; c > 0 {
					names = append(names, fmt.Sprintf("%s x%d", byNPC(o.NPC), c))
				}
			}
			t.Logf("%s, %s, over %d hourly rounds: %d parties, %d targets (%s), %d distinct members; %s",
				title, cell.title, int(made.hours), len(night), len(targets), strings.Join(names, ", "), len(taken), summary(night))
		}
	}
}

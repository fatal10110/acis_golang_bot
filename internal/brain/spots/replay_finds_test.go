package spots

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// findsBot is a bot of a run with the materials it lacks: a recipe project's (the recipe's
// base materials, nothing held) or a workshop's (its last "workshop waits" lines).
type findsBot struct {
	stay   stay
	lacks  []int32
	weight float64 // the hunt weight its wants carry
}

// TestReplayFindsHunt measures what the found-only rule (view.Finds, #1640) does to a spot
// pick: every solo bot of a run with a recipe project, and every workshop with a "workshop
// waits" line, picks twice, wanting the materials it lacks that no buylist names (the rule
// before #1647) and those view.Finds hunts (the rule now). It logs the picks that move, the
// commonest moves, and what the run's own stays did at the two spots.
//
// What it stands in for: a project's lacks are its recipe's chain from no stock (an upper
// bound), a workshop's its scroll hunts left out; the bot stands where the run left it, with
// the class template's stats (replayBot); the walk is the straight line; a want opens no lower
// spot (TestBaseWantKeepsTheLevelBand), so no demand claim; party members are left out. Both
// nights ran with the rule, so the stays at a spot were drawn by it too.
//
// It skips without BOT_DATAPACK_XML and BOT_THIN_RUN (the run's directory).
func TestReplayFindsHunt(t *testing.T) {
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
	stays := readStays(t, filepath.Join(run, "outcomes.jsonl"))
	rates, buckets := newSpotRates(stays), newRatioBuckets(stays)
	every := newRealized(readAllStays(t, filepath.Join(run, "outcomes.jsonl")))

	var finds view.Finds
	listed, found := 0, 0
	for id := range tm.Cheapest() {
		if !tm.SpawnedSold()[id] {
			listed++
		}
		if finds.Only(tm, id) {
			found++
		}
	}
	t.Logf("%d items only an unspawned merchant's list names, %d of them found only", listed, found)
	projects, workshops := readFindsBots(t, run, tm)
	for _, arm := range []struct {
		name string
		bots []findsBot
	}{{"recipe projects", projects}, {"workshops", workshops}} {
		var m findsMoves
		for _, b := range arm.bots {
			var before, now []int32
			for _, id := range b.lacks {
				if _, listed := tm.Cheapest()[id]; !listed {
					before = append(before, id)
				}
				if finds.Hunted(tm, id) {
					now = append(now, id)
				}
			}
			m.bots++
			if len(now) == len(before) {
				continue
			}
			m.more++
			s, cfg, _, held := replayBot(b.stay, tm, reg)
			cfg.Persona.Spots.ProjectHuntWeight = b.weight
			pick := func(wants []int32) (int, bool) {
				held.wants = make(map[int32]bool)
				for _, id := range wants {
					held.wants[id] = true
				}
				return findsPick(s, spots, b.stay, t0)
			}
			old, ok := pick(before)
			if !ok {
				m.none++
				continue
			}
			at, _ := pick(now)
			if at == old {
				continue
			}
			m.add(s, &spots[old], &spots[at], b.stay, rates, every, buckets)
		}
		t.Logf("%s: %s", arm.name, &m)
	}
}

// findsPick is replayPick of a want that opens no lower spot: the spots of the level, unless
// every one is thin and a lower spot pays, else the lower spots by worth; false for no spot.
func findsPick(s *Spots, spots []datapack.Spot, b stay, now time.Time) (int, bool) {
	level := int(b.Level)
	far := float64(max(s.p.Spots.MaxTravel, s.p.Spots.Wander))
	var own, lower []Cand
	for i := range spots {
		sp := &spots[i]
		line := math.Hypot(float64(sp.Center.X-b.X), float64(sp.Center.Y-b.Y))
		c := Cand{I: i, D: line, Line: line}
		if c.Line > far || sp.MaxLevel > level+s.p.Spots.Above {
			continue
		}
		switch {
		case s.spotFitsBand(sp, level, level, now):
			own = append(own, c)
		case s.lowerFits(sp, now):
			lower = append(lower, c)
		}
	}
	if s.allThin(own, now) && len(lower) > 0 {
		hunt := s.lowerWorth(lower, now)
		if paying := slices.DeleteFunc(slices.Clone(lower), func(c Cand) bool { return hunt[c.I] <= 0 }); len(paying) > 0 {
			s.sortLower(paying, func(int) int { return 0 }, hunt)
			return paying[0].I, true
		}
	}
	if len(own) > 0 {
		order, _ := s.claimOrderWants(own, nil, now)
		return claimFirst(s, order), true
	}
	if len(lower) == 0 {
		return 0, false
	}
	s.sortLower(lower, func(int) int { return 0 }, s.lowerWorth(lower, now))
	return lower[0].I, true
}

// findsMoves are the picks of one arm that the rule moves, and what the run's stays did at
// the spot before and after.
type findsMoves struct {
	bots, more, none, moved int
	moves                   map[string]int
	// deaths, exp and adena an hour, after less before, of the moves both spots have stays
	// for; and the deaths before and after of them, and of every move by the model's bucket.
	deaths, exp, adena, was, is []float64
	modelWas, modelIs, model    []float64
	// wide is deaths an hour, after less before, by every stay at the two spots (parties
	// too) within realizedBand levels of the bot.
	wide  []float64
	every realized
}

func (m *findsMoves) add(s *Spots, old, at *datapack.Spot, b stay, rates spotRates, every realized, buckets *ratioBuckets) {
	m.moved++
	m.every = every
	h0, _, _, d0 := every.at(old.Maker, b.Level)
	if h1, _, _, d1 := every.at(at.Maker, b.Level); h0 >= .5 && h1 >= .5 {
		m.wide = append(m.wide, d1/h1-d0/h0)
	}
	if m.moves == nil {
		m.moves = make(map[string]int)
	}
	m.moves[old.Maker+" -> "+at.Maker]++
	now := t0
	if _, k0, d0, ok0 := s.packOdds(old, now); ok0 {
		if _, k1, d1, ok1 := s.packOdds(at, now); ok1 {
			m.modelWas = append(m.modelWas, buckets.perHour(d0/k0))
			m.modelIs = append(m.modelIs, buckets.perHour(d1/k1))
			m.model = append(m.model, buckets.perHour(d1/k1)-buckets.perHour(d0/k0))
		}
	}
	x, ok0 := rates.at(old.Maker, b.Level, b.Start)
	y, ok1 := rates.at(at.Maker, b.Level, b.Start)
	if ok0 && ok1 {
		m.was, m.is = append(m.was, x.deaths), append(m.is, y.deaths)
		m.deaths = append(m.deaths, y.deaths-x.deaths)
		m.exp = append(m.exp, y.exp-x.exp)
		m.adena = append(m.adena, y.adena-x.adena)
	}
}

func (m *findsMoves) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d bots, %d with more wants, %d with no spot, %d picks moved", m.bots, m.more, m.none, m.moved)
	fmt.Fprintf(&b, "\n  model deaths/h (%d moves): %.2f -> %.2f, diff %+.2f (%s)", len(m.model), mean(m.modelWas), mean(m.modelIs), mean(m.model), interval(m.model))
	fmt.Fprintf(&b, "\n  every stay at both spots (%d moves): deaths/h diff %+.2f (%s)", len(m.wide), mean(m.wide), interval(m.wide))
	fmt.Fprintf(&b, "\n  measured (%d moves with stays at both): deaths/h %.2f -> %.2f, diff %+.2f (%s); exp/h %+.0f (%s); adena/h %+.0f (%s)",
		len(m.deaths), mean(m.was), mean(m.is), mean(m.deaths), interval(m.deaths), mean(m.exp), interval(m.exp), mean(m.adena), interval(m.adena))
	keys := make([]string, 0, len(m.moves))
	for k := range m.moves {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(x, y string) int {
		if m.moves[x] != m.moves[y] {
			return m.moves[y] - m.moves[x]
		}
		return strings.Compare(x, y)
	})
	for i, k := range keys {
		if i >= 8 && m.moves[k] < 2 {
			break
		}
		old, at, _ := strings.Cut(k, " -> ")
		fmt.Fprintf(&b, "\n  %4d %s: %s -> %s", m.moves[k], k, m.spot(old), m.spot(at))
	}
	return b.String()
}

// spot is every stay's deaths an hour at spot, at any level, with its hours.
func (m *findsMoves) spot(spot string) string {
	var h, d float64
	for _, x := range m.every[spot] {
		h += x.Minutes / 60
		d += float64(x.Deaths)
	}
	if h == 0 {
		return "no stay"
	}
	return fmt.Sprintf("%.2f deaths/h (%.0f h)", d/h, h)
}

// interval is the 95 % bootstrap interval of the mean of x.
func interval(x []float64) string {
	if len(x) == 0 {
		return "none"
	}
	r := rand.New(rand.NewPCG(1, 2))
	means := make([]float64, 2000)
	for i := range means {
		var sum float64
		for range x {
			sum += x[r.IntN(len(x))]
		}
		means[i] = sum / float64(len(x))
	}
	return fmt.Sprintf("%+.2f..%+.2f", quantile(means, .025), quantile(means, .975))
}

// readFindsBots are the run's solo bots with a recipe project at its end (bots-final.json,
// parties-final.json) and its workshops with a "workshop waits" line (ui.log.final).
func readFindsBots(t *testing.T, run string, tm *botclient.TravelMap) (projects, workshops []findsBot) {
	t.Helper()
	read := func(name string, v any) {
		data, err := os.ReadFile(filepath.Join(run, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, v); err != nil {
			t.Fatal(err)
		}
	}
	type member struct {
		Account string `json:"account"`
	}
	var parties struct {
		Parties []struct {
			Leader  member   `json:"leader"`
			Members []member `json:"members"`
		} `json:"parties"`
	}
	read("parties-final.json", &parties)
	grouped := make(map[string]bool)
	for _, p := range parties.Parties {
		for _, x := range append(p.Members, p.Leader) {
			grouped[x.Account] = true
		}
	}
	var bots []struct {
		Account string `json:"account"`
		Project *struct {
			Recipe int32 `json:"recipe"`
		} `json:"project"`
		Live struct {
			ClassID  int32 `json:"class_id"`
			Level    int32 `json:"level"`
			Position struct {
				X int32 `json:"x"`
				Y int32 `json:"y"`
			} `json:"position"`
			Build struct {
				Role string `json:"role"`
			} `json:"build"`
		} `json:"live"`
	}
	read("bots-final.json", &bots)
	waits := readWaits(t, filepath.Join(run, "ui.log.final"))
	solo, members := 0, 0
	for _, x := range bots {
		s := stay{Class: x.Live.ClassID, Level: x.Live.Level, X: x.Live.Position.X, Y: x.Live.Position.Y, Role: x.Live.Build.Role}
		if s.Level == 0 {
			continue
		}
		if w := waits[x.Account]; len(w) > 0 {
			workshops = append(workshops, findsBot{stay: s, lacks: w, weight: botclient.DefaultPersona().Spots.HuntWeight})
		}
		if x.Project == nil {
			continue
		}
		if grouped[x.Account] {
			members++
			continue
		}
		in := craftplan.Input{Recipes: tm.Recipes(), Prices: tm.Prices(), DwarvenLevel: 9, CommonLevel: 9}
		need, ok := craftplan.Shortfall(in, craftplan.DefaultConfig(), x.Project.Recipe, 1)
		if !ok {
			continue
		}
		solo++
		var lacks []int32
		for _, g := range need.Lacks {
			if g.ItemID != adenaID {
				lacks = append(lacks, g.ItemID)
			}
		}
		projects = append(projects, findsBot{stay: s, lacks: lacks, weight: botclient.DefaultPersona().Spots.ProjectHuntWeight})
	}
	t.Logf("%s: %d solo bots with a project (%d in a party left out), %d workshops with a waits line", run, solo, members, len(workshops))
	return projects, workshops
}

// readWaits are each workshop account's lacked items: those of its last "workshop waits" line
// of each product. The log is streamed.
func readWaits(t *testing.T, path string) map[string][]int32 {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	type key struct{ account, product string }
	last := make(map[key]string)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<16), 1<<22)
	for sc.Scan() {
		line := sc.Text()
		if !strings.Contains(line, `msg="workshop waits"`) {
			continue
		}
		_, rest, _ := strings.Cut(line, " account=")
		account, rest, _ := strings.Cut(rest, " ")
		_, rest, _ = strings.Cut(rest, "product=")
		product, rest, _ := strings.Cut(rest, " ")
		_, rest, ok := strings.Cut(rest, `for="`)
		if !ok {
			continue
		}
		items, _, _ := strings.Cut(rest, `"`)
		last[key{account, product}] = items
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	out := make(map[string][]int32)
	for k, items := range last {
		for _, part := range strings.Fields(items) {
			id, _, _ := strings.Cut(part, "x")
			n, err := strconv.Atoi(id)
			if err != nil {
				t.Fatalf("workshop waits item %q", part)
			}
			if !slices.Contains(out[k.account], int32(n)) {
				out[k.account] = append(out[k.account], int32(n))
			}
		}
	}
	return out
}

package botclient

// The replay of the hunt orders at a run's drop rates (#1556, item 2): a
// measurement for the owner's decision whether to rate Ledger.Orders. Nothing
// here is read by the bot.

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botparty"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// replayRates are the home runs' drop rates.
var replayRates = DropRates{Item: 100, Spoil: 1, Currency: 1}

// replayKillSeconds is a bot's wall time a kill, walking and resting counted
// (botregistry's driveKillSeconds, measured on run 54a3822), the same against
// every monster. It sets the hours only: a demand party's worth and its
// members' earnings are both a kill's worth over it, so it cancels out of the
// margin.
const replayKillSeconds = 146.0

// replayLevelOver is the most a monster stands above a bot that the replay
// lets report a kill time against it, a stand-in for the fight model.
const replayLevelOver = 5

// ratedDrops replaces tm's drops by their counts a kill at r, so that its
// ledger's orders count them. tm is the caller's own.
func ratedDrops(tm *TravelMap, r DropRates) *TravelMap {
	for npc, ds := range tm.drops {
		rated := slices.Clone(ds)
		for i := range rated {
			rated[i].each = rated[i].RatedEach(r)
		}
		tm.drops[npc] = rated
	}
	return tm
}

// atLeastOne is the chance a kill of n gives a unit of item or more at rates
// r, no level penalty and a spoil landed: the server rolls a category once a
// whole unit of its rate (rolls), a DROP roll picking one drop at most and a
// SPOIL roll each on its own (shared/model/item/drop.go rollOrdered). The 100 %
// cap of a roll is the category's and the drop's chance as the datapack has them.
func atLeastOne(n datapack.NPC, item int32, r DropRates) float64 {
	miss := 1.0
	for _, cat := range n.Drops {
		spoil := cat.Kind == datapack.DropKindSpoil
		if cat.Kind != datapack.DropKindDrop && !spoil {
			continue
		}
		var pick float64
		none := 1.0
		for d, chance := range dropChances(cat) {
			if d.ItemID == item {
				pick += chance / 100
				none *= 1 - min(chance/100, 1)
			}
		}
		if spoil {
			pick = 1 - none
		}
		rolled := r.ItemRolls()
		if spoil {
			rolled = r.SpoilRolls()
		}
		miss *= math.Pow(1-min(cat.Chance/100, 1)*min(pick, 1), rolled)
	}
	return 1 - miss
}

func TestRatedDrops(t *testing.T) {
	npc := datapack.NPC{Drops: []datapack.DropCategory{
		{Kind: datapack.DropKindDrop, Chance: 50, Drops: []datapack.Drop{{ItemID: 1, Min: 1, Max: 1, Chance: 10}}},
		{Kind: datapack.DropKindSpoil, Chance: 20, Drops: []datapack.Drop{{ItemID: 2, Min: 1, Max: 1, Chance: 50}, {ItemID: 2, Min: 1, Max: 1, Chance: 50}}},
	}}
	tm := &TravelMap{drops: indexDrops(map[int32]datapack.NPC{7: npc})}
	want := map[int32]float64{1: 100 * 0.05, 2: 0.2}
	rated := ratedDrops(tm, replayRates).drops[7]
	if len(rated) != len(want) {
		t.Fatalf("drops: %d, want %d", len(rated), len(want))
	}
	for _, d := range rated {
		if math.Abs(d.each-want[d.item]) > 1e-12 {
			t.Errorf("item %d: %v units a kill, want %v", d.item, d.each, want[d.item])
		}
	}
	// Item 2: one spoil roll of 20 %, its two drops of 50 % each on its own.
	for item, p := range map[int32]float64{1: 1 - math.Pow(0.95, 100), 2: 0.2 * 0.75, 3: 0} {
		if got := atLeastOne(npc, item, replayRates); math.Abs(got-p) > 1e-12 {
			t.Errorf("item %d: at least one %v, want %v", item, got, p)
		}
	}
}

// replayNight is what a run's directory says of its board and its finds.
type replayNight struct {
	wants []struct {
		ID        int32   `json:"id"`
		Units     int64   `json:"units"`
		Price     int64   `json:"price"`
		Workshops []int32 `json:"workshops"`
		Found     []int32 `json:"found"`
	}
	demand []struct {
		ID    int32 `json:"id"`
		Units int64 `json:"units"`
		Most  int64 `json:"most"`
	}
	listings []struct {
		ID        int32 `json:"id"`
		SellUnits int64 `json:"sell_units"`
	}
	built time.Time
	top   []struct {
		ID          int32  `json:"id"`
		Name        string `json:"name"`
		Source      string `json:"source"`
		Customers   int    `json:"customers"`
		Units       int64  `json:"units"`
		Outstanding int64  `json:"outstanding"`
		Worth       int64  `json:"worth"`
	}
	bots []struct {
		Account string `json:"account"`
		Preset  string `json:"preset"`
		Live    struct {
			State     string `json:"state"`
			Character string `json:"character"`
			ClassID   int32  `json:"class_id"`
			Level     int32  `json:"level"`
			Position  Point  `json:"position"`
			Town      *Point `json:"town"`
			Spot      string `json:"spot"`
			Leader    string `json:"leader"`
			Build     struct {
				Role   string  `json:"role"`
				Skills []int32 `json:"skills"`
				Heals  []int32 `json:"heals"`
			} `json:"build"`
		} `json:"live"`
	}
	// books are the recipes each account has learned (recipebook.tsv).
	books map[string][]int32
	// found are the log's "hunt: demand found" lines by item and account,
	// claimed its "hunt: demand spot" lines by item, price the last price
	// those lines give, learned the recipe sales settled by recipe.
	found   map[int32]map[string]int
	claimed map[int32]map[string]int
	price   map[int32]int64
	learned map[int32]int
}

var (
	replayLine  = regexp.MustCompile(`msg="(hunt: demand spot|hunt: demand found|recipe hand-over sale settled)" account=(\S+)`)
	replayField = regexp.MustCompile(` (item|price|recipe)=(\d+)`)
)

func readReplayNight(t *testing.T, run string) *replayNight {
	t.Helper()
	n := &replayNight{
		books: map[string][]int32{}, found: map[int32]map[string]int{}, claimed: map[int32]map[string]int{},
		price: map[int32]int64{}, learned: map[int32]int{},
	}
	read := func(name string, v any) {
		raw, err := os.ReadFile(filepath.Join(run, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, v); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var market struct {
		Wants    any `json:"wants"`
		Demand   any `json:"demand"`
		Listings any `json:"listings"`
	}
	market.Wants, market.Demand, market.Listings = &n.wants, &n.demand, &n.listings
	read("market-final.json", &market)
	var demand struct {
		Built time.Time `json:"built"`
		Top   any       `json:"top"`
	}
	demand.Top = &n.top
	read("demand-final.json", &demand)
	n.built = demand.Built
	read("bots-final.json", &n.bots)
	lines := func(name string, each func(string)) {
		f, err := os.Open(filepath.Join(run, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		s := bufio.NewScanner(f)
		s.Buffer(nil, 1<<20)
		for s.Scan() {
			each(s.Text())
		}
		if err := s.Err(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	lines("recipebook.tsv", func(l string) {
		account, id, _ := strings.Cut(l, "\t")
		if v, err := strconv.Atoi(id); err == nil {
			n.books[account] = append(n.books[account], int32(v))
		}
	})
	lines("ui.log.final", func(l string) {
		m := replayLine.FindStringSubmatch(l)
		if m == nil {
			return
		}
		var item, recipe int32
		var price int64
		for _, f := range replayField.FindAllStringSubmatch(l, -1) {
			v, _ := strconv.ParseInt(f[2], 10, 64)
			switch f[1] {
			case "item":
				item = int32(v)
			case "price":
				price = v
			case "recipe":
				recipe = int32(v)
			}
		}
		count := func(by map[int32]map[string]int) {
			if by[item] == nil {
				by[item] = map[string]int{}
			}
			by[item][m[2]]++
		}
		switch m[1] {
		case "hunt: demand found":
			count(n.found)
		case "hunt: demand spot":
			count(n.claimed)
			n.price[item] = price
		default:
			n.learned[recipe]++
		}
	})
	return n
}

// replayLedger builds the ledger of n's board: the wants, the demand (pays not
// dumped: taken as its most), the listings, the found claims, the workshops'
// books, and the top 50's crafted items as next-grade pieces, whose chains the
// dump leaves out. night also posts, at one unit, each item a bot claimed
// during the night that no want or demand of the end holds, at the price its
// claim logged. Not dumped at all: projects, source pieces, craft stock.
func replayLedger(n *replayNight, tm *TravelMap, night bool) *Ledger {
	var in ledgerInput
	posted := map[int32]bool{}
	for _, w := range n.wants {
		posted[w.ID] = true
		var owner int32
		if len(w.Workshops) > 0 {
			owner = w.Workshops[0]
		}
		in.wants = append(in.wants, marketWant{owner: owner, WantPiece: WantPiece{item: w.ID, units: int32(w.Units), price: w.Price}})
		for _, bot := range w.Found {
			in.claims = append(in.claims, wantClaim{bot: bot, item: w.ID, found: true})
		}
	}
	for i, d := range n.demand {
		posted[d.ID] = true
		in.demand = append(in.demand, MarketDemand{customer: int32(i + 1), DemandPiece: DemandPiece{item: d.ID, units: int32(d.Units), most: d.Most, pays: d.Most}})
	}
	if night {
		for _, id := range slices.Sorted(maps.Keys(n.price)) {
			if !posted[id] {
				in.wants = append(in.wants, marketWant{WantPiece: WantPiece{item: id, units: 1, price: n.price[id]}})
			}
		}
	}
	for _, l := range n.listings {
		in.listings = append(in.listings, MarketListing{sell: []MarketSellRow{{item: l.ID, count: int32(l.SellUnits)}}})
	}
	for _, b := range n.bots {
		if b.Preset != botparty.PresetWorkshop {
			continue
		}
		e := RosterEntry{book: n.books[b.Account]}
		for _, id := range e.book {
			e.createItem = max(e.createItem, tm.recipes[id].Level)
		}
		in.roster = append(in.roster, e)
	}
	for _, it := range n.top {
		if it.Source != SourceCrafted.String() {
			continue
		}
		for c := range it.Units {
			in.grade = append(in.grade, marketGrade{customer: int32(1_000_000 + c), GradePiece: GradePiece{item: it.ID, most: it.Worth}})
		}
	}
	return buildLedger(&in, newLedgerIndex(tm), n.built)
}

// dumpedOutstanding sets l's outstanding units to the run's for the items its
// dump holds, and returns how many of them l held and how many of those, not
// posted by the replay itself as next-grade pieces, it had within 10 %.
func dumpedOutstanding(n *replayNight, l *Ledger) (held, chain, close int) {
	for _, it := range n.top {
		i, ok := l.at[it.ID]
		if !ok {
			continue
		}
		held++
		if it.Source != SourceCrafted.String() {
			chain++
			if math.Abs(float64(l.Items[i].Outstanding-it.Outstanding)) <= 0.1*float64(it.Outstanding) {
				close++
			}
		}
		l.Items[i].Outstanding = it.Outstanding
	}
	return held, chain, close
}

// replayHunts are the orders as the organizer reads them (botregistry
// demandOrders.read): at level 1 with spoil, every spot admitted.
func replayHunts(l *Ledger, spots []datapack.Spot) []botparty.HuntOrder {
	var out []botparty.HuntOrder
	for _, o := range l.Orders(spots, 1, true, nil) {
		h := botparty.HuntOrder{NPC: o.NPC, Level: int32(o.Level), Drop: o.Drop, Spoiled: o.Spoiled}
		for _, it := range l.Items {
			if it.Hunt > 0 && it.Outstanding > 0 && slices.Contains(it.Monsters, o.NPC) {
				h.Items = append(h.Items, it.Item)
				h.Units += it.Outstanding
			}
		}
		slices.Sort(h.Items)
		for _, s := range o.Spots {
			sp := &spots[s.Spot]
			h.Spots = append(h.Spots, botparty.OrderSpot{
				Spot: sp.Maker, Share: s.Share, Event: s.Event,
				Center: botparty.Point{X: sp.Center.X, Y: sp.Center.Y, Z: sp.Z},
			})
		}
		out = append(out, h)
	}
	return out
}

// replayTwice and replayOnce are the times a bot's EarnHour counts a kill's DROP
// and CURRENCY value (#1748): twice as the brains report it, once without the
// hunt value's own copy of it.
const replayTwice, replayOnce = 2.0, 1.0

// replayEarn is what a bot of level farming sp reports an hour (market
// earnHour): the spot's earn rate, a kill's DROP and CURRENCY value, plus its
// hunt value, that value again (counts replayTwice), a spoiler's SPOIL value and
// what the hunt items pay above their sale. The death shares, the kill gap and
// the fight model are left out.
func replayEarn(tm *TravelMap, l *Ledger, sp *datapack.Spot, level int, spoils bool, r DropRates, counts float64) float64 {
	var total float64
	for _, mob := range sp.Monsters {
		total += float64(mob.Count)
	}
	if total == 0 {
		return 0
	}
	kill, spoil := tm.RatedKillValues(r), tm.RatedSpoilValues(r)
	var v float64
	for _, mob := range sp.Monsters {
		c := float64(mob.Count) / total * dropShare(level, mob.Level)
		worth := counts * kill[mob.NPCID]
		if spoils {
			worth += spoil[mob.NPCID]
		}
		v += c * worth
		for _, d := range tm.drops[mob.NPCID] {
			if x := float64(l.HuntWorth(d.item)) - sellValue(d.item, tm.prices); x > 0 && (!d.spoil || spoils) {
				v += c * d.RatedEach(r) * x
			}
		}
	}
	return v * 3600 / replayKillSeconds
}

// replayCandidates are n's online bots as the organizer reads them, their
// orders ranked by l (the top orderKillsTop at their level and spoil, of those
// within reach and replayLevelOver) and their earnings at earn's rates, a
// kill's worth counted counts times.
func replayCandidates(n *replayNight, tm *TravelMap, l *Ledger, spots []datapack.Spot, earn DropRates, counts float64) []botparty.Candidate {
	bySpot := map[string]*datapack.Spot{}
	open := make([]bool, len(spots))
	for i := range spots {
		bySpot[spots[i].Maker] = &spots[i]
		open[i] = !spots[i].Unfarmable() && spots[i].Event == ""
	}
	var hunted []int32
	for _, it := range l.Items {
		if it.Hunt > 0 && it.Outstanding > 0 {
			hunted = append(hunted, it.Item)
		}
	}
	spotOf := map[string]string{}
	for _, b := range n.bots {
		spotOf[b.Live.Character] = b.Live.Spot
	}
	var cands []botparty.Candidate
	for i, b := range n.bots {
		lv := b.Live
		if lv.State != "online" || lv.Town == nil {
			continue
		}
		support, workshop := b.Preset == botparty.PresetSupport, b.Preset == botparty.PresetWorkshop
		c := botparty.Candidate{
			Account: fmt.Sprintf("b%d", i), Character: fmt.Sprintf("C%d", i), Preset: b.Preset, ClassID: lv.ClassID, Level: lv.Level,
			Heals: len(lv.Build.Heals) > 0, HP: 1, Online: true, Attacks: lv.Build.Role == "damage" || lv.Build.Role == "",
			Spoils:      slices.Contains(lv.Build.Skills, 254),
			Position:    botparty.Point{X: lv.Position.X, Y: lv.Position.Y, Z: lv.Position.Z},
			Town:        &botparty.Point{X: lv.Town.X, Y: lv.Town.Y, Z: lv.Town.Z},
			PlaysParty:  true,
			SeatsHealer: support, PlaysSupport: support, KeepersOnly: workshop, ReceivesByTargets: workshop,
		}
		if workshop {
			c.HuntTargets = hunted
		} else {
			c.Sells = hunted
		}
		// A follower farms beside its leader's spot, and reports it.
		if sp := bySpot[cmp.Or(lv.Spot, spotOf[lv.Leader])]; sp != nil {
			c.EarnHour = replayEarn(tm, l, sp, int(lv.Level), c.Spoils, earn, counts)
		}
		orders := l.OrdersOpen(spots, int(lv.Level), c.Spoils, open)
		for _, o := range orders[:min(len(orders), orderKillsTop)] {
			if o.Level > int(lv.Level)+replayLevelOver {
				continue
			}
			k := botparty.OrderKill{NPC: o.NPC, Seconds: replayKillSeconds}
			for _, s := range o.Spots {
				sp := &spots[s.Spot]
				if math.Hypot(float64(sp.Center.X-lv.Position.X), float64(sp.Center.Y-lv.Position.Y)) <= botparty.HuntReach {
					k.Spots = append(k.Spots, sp.Maker)
				}
			}
			c.OrderKills = append(c.OrderKills, k)
		}
		cands = append(cands, c)
	}
	return cands
}

// replayParty is the demand party the planner forms for the first of hunts
// that a party of cands beats its earnings on, false for none.
func replayParty(cands []botparty.Candidate, hunts []botparty.HuntOrder, now time.Time) (botparty.Party, bool) {
	st, _ := botparty.PlanDemand(botparty.State{}, slices.Clone(cands), hunts, botparty.DefaultPolicy(), now)
	for _, p := range st.Parties {
		if p.Hunt != nil {
			return p, true
		}
	}
	return botparty.Party{}, false
}

// replayView is one rating of the replay: its ledger and organizer orders.
type replayView struct {
	l     *Ledger
	hunts []botparty.HuntOrder
	rank  map[int32]int
}

func newReplayView(l *Ledger, spots []datapack.Spot) replayView {
	v := replayView{l: l, hunts: replayHunts(l, spots), rank: map[int32]int{}}
	for i, h := range v.hunts {
		v.rank[h.NPC] = i + 1
	}
	return v
}

func (v replayView) worth(npc int32) float64 {
	if i := v.rank[npc]; i > 0 {
		return v.hunts[i-1].Spoiled
	}
	return 0
}

// orderParts is where an order's worth comes from at its view's counts: its
// top item and that item's share of a kill's worth, the SPOIL categories'
// share, the hours a party at kills an hour fills the top item's outstanding
// units, and the share of an hour's worth (huntRate's, which has no cap an
// hour) those units allow.
type orderParts struct {
	top                              int32
	topShare, spoilShare, fill, real float64
}

func (v replayView) parts(h botparty.HuntOrder, kills float64) orderParts {
	units := map[int32][2]float64{}
	for _, d := range v.l.m.drops[h.NPC] {
		u := units[d.item]
		if d.spoil {
			u[1] += d.each
		} else {
			u[0] += d.each
		}
		units[d.item] = u
	}
	var o orderParts
	var topWorth, worth, capped, spoil float64
	for _, id := range h.Items {
		it, _ := v.l.Item(id)
		u := units[id][0] + units[id][1]
		x := min(u, float64(it.Outstanding)) * float64(it.Hunt)
		worth += x
		spoil += x - min(units[id][0], float64(it.Outstanding))*float64(it.Hunt)
		capped += min(u*kills, float64(it.Outstanding)) * float64(it.Hunt)
		if x > topWorth {
			o.top, topWorth, o.fill = id, x, float64(it.Outstanding)/(u*kills)
		}
	}
	o.topShare, o.spoilShare, o.real = topWorth/worth, spoil/worth, capped/(worth*kills)
	return o
}

// best is the best rank of an order giving item, 0 for none.
func (v replayView) best(item int32) int {
	for i, h := range v.hunts {
		if slices.Contains(h.Items, item) {
			return i + 1
		}
	}
	return 0
}

// TestReplayOrderRates replays the hunt orders over a run's board at the stock
// rates (the control, what Ledger.Orders counts) and at the run's rates
// (replayRates), and logs aggregates only: no account or character name. It
// skips without BOT_DATAPACK_XML (the server's aCis_datapack/data/xml) and
// BOT_ORDERS_RUN (a run directory with market-, demand- and bots-final.json,
// recipebook.tsv and ui.log.final).
func TestReplayOrderRates(t *testing.T) {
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
	views := func(night bool) (stock, rated replayView) {
		a, b := replayLedger(n, tm, night), replayLedger(n, rm, night)
		held, chain, close := dumpedOutstanding(n, a)
		dumpedOutstanding(n, b)
		if !night {
			t.Logf("rebuilt ledger: %d items; holds %d of the dump's top %d; of the %d not posted as next-grade pieces %d were within 10 %% of its outstanding before it was set",
				len(a.Items), held, len(n.top), chain, close)
		}
		stock, rated = newReplayView(a, spots), newReplayView(b, spots)
		if len(stock.hunts) == 0 || len(rated.hunts) == 0 {
			t.Fatalf("orders: %d at stock rates, %d rated", len(stock.hunts), len(rated.hunts))
		}
		return stock, rated
	}
	stock, rated := views(false)
	// The control of the replay itself: rating at the stock rates changes no
	// order, rating at the run's does.
	same := replayLedger(n, ratedDrops(NewTravelMap(dp, DefaultSupplyConfig()), DefaultDropRates()), false)
	dumpedOutstanding(n, same)
	if got := replayHunts(same, spots); !reflect.DeepEqual(got, stock.hunts) {
		t.Errorf("rated at the stock rates the orders differ: %d orders, the control %d", len(got), len(stock.hunts))
	}
	if reflect.DeepEqual(rated.hunts, stock.hunts) {
		t.Errorf("rated at %+v the orders are the control's", replayRates)
	}
	stockNight, ratedNight := views(true)
	names := tm.ItemNames()
	name := func(id int32) string { return cmp.Or(names[id], strconv.Itoa(int(id))) }

	var hunted, dropOnly, spoilOnly int
	ix := newLedgerIndex(tm)
	for _, it := range stock.l.Items {
		if it.Hunt > 0 && it.Outstanding > 0 {
			hunted++
			switch {
			case len(ix.drops[it.Item]) > 0 && len(ix.spoils[it.Item]) == 0:
				dropOnly++
			case len(ix.drops[it.Item]) == 0 && len(ix.spoils[it.Item]) > 0:
				spoilOnly++
			}
		}
	}
	t.Logf("hunt items with units outstanding: %d (drop only %d, spoil only %d); orders: %d stock, %d rated", hunted, dropOnly, spoilOnly, len(stock.hunts), len(rated.hunts))

	// finds is the night's distinct (account, item) finds of the items.
	finds := func(items []int32) (sum int) {
		for _, id := range items {
			sum += len(n.found[id])
		}
		return sum
	}

	// The first 20 orders of each rating, the organizer's ranking.
	table := func(title string, v, other replayView) {
		var b strings.Builder
		items := map[int32]bool{}
		for i, h := range v.hunts[:min(20, len(v.hunts))] {
			npc := dp.NPCs[h.NPC]
			share := 0.0
			for _, s := range h.Spots {
				share = max(share, s.Share)
			}
			o := v.parts(h, 3*share*3600/replayKillSeconds)
			for _, id := range h.Items {
				items[id] = true
			}
			raid := ""
			if strings.Contains(npc.Type, "Boss") {
				raid = " BOSS"
			}
			p := atLeastOne(npc, o.top, DefaultDropRates())
			q := atLeastOne(npc, o.top, replayRates)
			fmt.Fprintf(&b, "%2d | was %3d | %s (%d)%s | worth %.0f | other %.0f | top %s %.0f%% | spoil %.0f%% | 1 unit %.3gh / %.3gh | top fills in %.3gh | real/hour %.0f%% | top found by %d\n",
				i+1, other.rank[h.NPC], npc.Name, npc.Level, raid, h.Spoiled, other.worth(h.NPC), name(o.top), 100*o.topShare, 100*o.spoilShare,
				replayKillSeconds/3600/p, replayKillSeconds/3600/q, o.fill, 100*o.real, len(n.found[o.top]))
		}
		ids := slices.Sorted(maps.Keys(items))
		found := 0
		for _, id := range ids {
			if len(n.found[id]) > 0 {
				found++
			}
		}
		t.Logf("%s: first 20 orders (rank | other rating's rank | monster | worth a kill | other's | top item | spoil | hours to one unit stock/rated | hours 3 hitters fill the top item | share of an hour's worth the outstanding units allow | bots that found the top item)\n%s%d items, %d found in the night, %d distinct (bot, item) finds",
			title, b.String(), len(ids), found, finds(ids))
	}
	table("end of night, stock", stock, rated)
	table("end of night, rated", rated, stock)
	table("night's posted demand, stock", stockNight, ratedNight)
	table("night's posted demand, rated", ratedNight, stockNight)

	// What a bot's brain times: the top orderKillsTop at its level and spoil.
	open := make([]bool, len(spots))
	for i := range spots {
		open[i] = !spots[i].Unfarmable() && spots[i].Event == ""
	}
	// Spoil apart: without it the item rate multiplies every order alike, and
	// only the cap by outstanding units can reorder them.
	type split struct{ bots, changed, kept, of int }
	var all, spoilers, others split
	for _, b := range n.bots {
		if b.Live.State != "online" {
			continue
		}
		spoils := slices.Contains(b.Live.Build.Skills, 254)
		top := func(v replayView) (out []int32) {
			o := v.l.OrdersOpen(spots, int(b.Live.Level), spoils, open)
			for _, h := range o[:min(len(o), orderKillsTop)] {
				out = append(out, h.NPC)
			}
			return out
		}
		x, y := top(stock), top(rated)
		same := 0
		for _, npc := range x {
			if slices.Contains(y, npc) {
				same++
			}
		}
		part := &others
		if spoils {
			part = &spoilers
		}
		for _, c := range []*split{&all, part} {
			c.bots, c.kept, c.of = c.bots+1, c.kept+same, c.of+len(x)
			if same < len(x) {
				c.changed++
			}
		}
	}
	for _, c := range []struct {
		who string
		split
	}{{"bots", all}, {"spoilers", spoilers}, {"others", others}} {
		t.Logf("a bot's top %d orders: %d of %d %s see a change, %d of %d orders kept", orderKillsTop, c.changed, c.bots, c.who, c.kept, c.of)
	}

	// The organizer's parties, in the three readings.
	byNPC := func(npc int32) string { return fmt.Sprintf("%s (%d)", dp.NPCs[npc].Name, dp.NPCs[npc].Level) }
	for _, set := range []struct {
		title        string
		stock, rated replayView
	}{{"end of night", stock, rated}, {"night's posted demand", stockNight, ratedNight}} {
		for _, cell := range []struct {
			title string
			v     replayView
			earn  DropRates
		}{
			{"orders stock, earnings stock (today)", set.stock, DefaultDropRates()},
			{"orders rated, earnings rated", set.rated, replayRates},
			{"orders rated, earnings stock", set.rated, DefaultDropRates()},
		} {
			cands := replayCandidates(n, tm, cell.v.l, spots, cell.earn, replayTwice)
			var formable, first20 int
			for i, h := range cell.v.hunts {
				_, ok := replayParty(cands, []botparty.HuntOrder{h}, n.built)
				if !ok {
					continue
				}
				formable++
				if i < 20 {
					first20++
				}
			}
			// The two parties DefaultDemand stands, formed one after another.
			var formed []string
			free, hunts := slices.Clone(cands), slices.Clone(cell.v.hunts)
			for range botparty.DefaultDemand().Parties {
				p, ok := replayParty(free, hunts, n.built)
				if !ok {
					break
				}
				h := cell.v.hunts[cell.v.rank[p.Hunt.NPC]-1]
				var hitters, share float64
				for _, m := range append([]botparty.Member{p.Leader}, p.Members...) {
					if p.Kills[m.Account] > 0 {
						hitters++
					}
				}
				for _, s := range h.Spots {
					if s.Spot == p.Hunt.Spot {
						share = s.Share
					}
				}
				o := cell.v.parts(h, hitters*share*3600/replayKillSeconds)
				formed = append(formed, fmt.Sprintf("order #%d %s at %s: worth %.0f an hour, earnings %.0f; top item %s (%.0f%%) filled in %.3gh; %.0f%% of the hour's worth real",
					cell.v.rank[p.Hunt.NPC], byNPC(p.Hunt.NPC), p.Hunt.Spot, p.Worth, p.Earn, name(o.top), 100*o.topShare, o.fill, 100*o.real))
				taken := []string{p.Leader.Account}
				for _, m := range p.Members {
					taken = append(taken, m.Account)
				}
				free = slices.DeleteFunc(free, func(c botparty.Candidate) bool { return slices.Contains(taken, c.Account) })
				hunts = slices.DeleteFunc(hunts, func(h botparty.HuntOrder) bool { return h.NPC == p.Hunt.NPC })
			}
			timed := map[int32]bool{}
			for _, c := range cands {
				for _, k := range c.OrderKills {
					if len(k.Spots) > 0 && c.Attacks {
						timed[k.NPC] = true
					}
				}
			}
			var earning []float64
			for _, c := range cands {
				if c.EarnHour > 0 {
					earning = append(earning, c.EarnHour)
				}
			}
			slices.Sort(earning)
			var earnMedian float64
			if len(earning) > 0 {
				earnMedian = earning[len(earning)/2]
			}
			t.Logf("parties, %s, %s: %d bots, median earnings %.0f of %d; %d orders some attacker times and can reach; a party forms alone for %d of %d orders, %d of the first 20\n%s",
				set.title, cell.title, len(cands), earnMedian, len(earning), len(timed), formable, len(cell.v.hunts), first20, strings.Join(formed, "\n"))
		}
	}

	// C grade: the scrolls of C products and the materials of their chains.
	const gradeC = 2
	scrolls, materials := map[int32]bool{}, map[int32]bool{}
	index := newLedgerIndex(tm)
	byProduct := index.recipeOf
	var chain func(id int32)
	chain = func(id int32) {
		for _, m := range tm.recipes[byProduct[id]].Materials {
			if !materials[m.ItemID] {
				materials[m.ItemID] = true
				chain(m.ItemID)
			}
		}
	}
	for _, r := range tm.recipes {
		if tm.Grades()[r.Product.ItemID] == gradeC && r.ScrollID != 0 {
			scrolls[r.ScrollID] = true
			chain(r.Product.ItemID)
		}
	}
	// hours is the hours to one unit of item from its likeliest monster.
	hours := func(id int32, r DropRates) float64 {
		var best float64
		for _, npc := range index.monsters(id) {
			best = max(best, atLeastOne(dp.NPCs[npc], id, r))
		}
		return replayKillSeconds / 3600 / best
	}
	for _, set := range []struct {
		title        string
		ids          map[int32]bool
		stock, rated replayView
	}{
		{"C recipe scrolls, end of night", scrolls, stock, rated},
		{"C recipe scrolls, night's posted demand", scrolls, stockNight, ratedNight},
		{"C materials, end of night", materials, stock, rated},
	} {
		type move struct {
			id                 int32
			was, is            int
			hoursWas, hoursNow float64
		}
		var moves []move
		var up, down, same, in, out int
		for _, id := range slices.Sorted(maps.Keys(set.ids)) {
			m := move{id: id, was: set.stock.best(id), is: set.rated.best(id)}
			if m.was == 0 || m.is == 0 {
				continue
			}
			m.hoursWas, m.hoursNow = hours(id, DefaultDropRates()), hours(id, replayRates)
			switch {
			case m.is < m.was:
				up++
			case m.is > m.was:
				down++
			default:
				same++
			}
			if m.is <= 20 && m.was > 20 {
				in++
			}
			if m.was <= 20 && m.is > 20 {
				out++
			}
			moves = append(moves, m)
		}
		slices.SortStableFunc(moves, func(x, y move) int { return cmp.Compare(min(x.was, x.is), min(y.was, y.is)) })
		var b strings.Builder
		for _, m := range moves[:min(len(moves), 30)] {
			fmt.Fprintf(&b, "%s | rank %d -> %d | 1 unit %.3gh -> %.3gh | found by %d bots\n", name(m.id), m.was, m.is, m.hoursWas, m.hoursNow, len(n.found[m.id]))
		}
		t.Logf("%s: %d in the datapack, %d hunted; best order's rank up %d, down %d, same %d; into the first 20 %d, out %d\n%s",
			set.title, len(set.ids), len(moves), up, down, same, in, out, b.String())
	}

	// What the night found, against both rankings.
	var learned []string
	for _, id := range slices.Sorted(maps.Keys(n.learned)) {
		r := tm.recipes[id]
		learned = append(learned, fmt.Sprintf("%s grade %d x%d: best order rank stock %d, rated %d (night's demand %d, %d); found by %d bots",
			name(r.ScrollID), tm.Grades()[r.Product.ItemID], n.learned[id], stock.best(r.ScrollID), rated.best(r.ScrollID),
			stockNight.best(r.ScrollID), ratedNight.best(r.ScrollID), len(n.found[r.ScrollID])))
	}
	t.Logf("recipe sales settled in the night: %d recipes\n%s", len(n.learned), strings.Join(learned, "\n"))
	byCount := func(by map[int32]map[string]int) []int32 {
		ids := slices.Sorted(maps.Keys(by))
		slices.SortStableFunc(ids, func(x, y int32) int { return cmp.Compare(len(by[y]), len(by[x])) })
		return ids
	}
	for _, set := range []struct {
		title string
		ids   []int32
	}{
		{"most claimed by solo bots", byCount(n.claimed)},
		{"most found", byCount(n.found)},
		{"recipe scrolls most found", slices.DeleteFunc(byCount(n.found), func(id int32) bool { return !strings.HasPrefix(names[id], "Recipe:") })},
	} {
		var b strings.Builder
		for _, id := range set.ids[:min(20, len(set.ids))] {
			fmt.Fprintf(&b, "%s: claimed by %d bots, found by %d; best order rank stock %d, rated %d (night's demand %d, %d)\n",
				name(id), len(n.claimed[id]), len(n.found[id]), stock.best(id), rated.best(id), stockNight.best(id), ratedNight.best(id))
		}
		t.Logf("%s (%d items)\n%s", set.title, len(set.ids), b.String())
	}
}

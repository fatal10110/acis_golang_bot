package botclient

import (
	"math"
	"sync"
	"time"
)

// The spot table (FE3b, #1111, docs/composition.md "FE3b"): what the bots of
// a process met at a spot, behind -spot-table (off by default, in memory
// only). A solo stay at a spot feeds its hours and its deaths to monsters,
// every tableFeedEvery of the stay and at its end; the claim and earning
// orders scale the spot values an hour by what the table knows of a spot's
// deaths an hour.

const (
	// tableBandWidth is how many levels one band of the table spans: the
	// bots of a band meet a spot alike.
	tableBandWidth = 5
	// tableHalfLife is the time in which a cell's hours and deaths count
	// half as much, so a bad night does not rank spots for days.
	tableHalfLife = 6 * time.Hour
	// tablePrior is the weight in hours of the fleet's pooled rate in a
	// cell's rate: a cell with this many hours of its own counts as much
	// as the pool.
	tablePrior = 2.0
	// tableFeedEvery is the stay time between two feeds of a stay (a death
	// and the stay's end feed at once), so the table hears of a survivor's
	// hours while it farms.
	tableFeedEvery = 5 * time.Minute
	// DefaultDeathHours is the hours a death is priced at when the flag
	// leaves it open: the walk back and the death penalty, in the
	// conservative range of a quarter hour.
	DefaultDeathHours = 0.25
)

// SpotTable is the table of exposure and deaths the bots of a process share,
// by spot (its index in the SpotRegistry the bots share), level band and
// role (the bot's), with its pooled totals by band and role. It is bounded
// by spots times bands times roles. mu owns the cells and the pools; no
// other lock is taken under it. A nil table feeds and scales nothing.
type SpotTable struct {
	mu    sync.Mutex
	price float64
	cells map[tableCell]*tableTally
	pools map[tableGroup]*tableTally
}

// tableGroup is a level band and a role.
type tableGroup struct {
	band int
	role Role
}

// tableCell is a spot of a group.
type tableCell struct {
	spot int
	tableGroup
}

// tableTally is hours and deaths as of at, decayed as of then.
type tableTally struct {
	hours, deaths float64
	at            time.Time
}

// NewSpotTable returns an empty table whose rate scales a spot's value by
// 1 / (1 + deaths an hour times deathHours): deathHours is the hours the
// owner prices a death at; 0 leaves the order alone and only gathers.
func NewSpotTable(deathHours float64) *SpotTable {
	if !(deathHours >= 0) || math.IsInf(deathHours, 1) {
		deathHours = 0
	}
	return &SpotTable{price: deathHours, cells: make(map[tableCell]*tableTally), pools: make(map[tableGroup]*tableTally)}
}

func tableBand(level int32) int { return int(max(level, 0)) / tableBandWidth }

// decay brings t to now: what it holds loses half in tableHalfLife. A now
// before t.at (another bot's clock) leaves it.
func (t *tableTally) decay(now time.Time) {
	if t.at.IsZero() {
		t.at = now
		return
	}
	if dt := now.Sub(t.at); dt > 0 {
		f := math.Exp2(-float64(dt) / float64(tableHalfLife))
		t.hours, t.deaths, t.at = t.hours*f, t.deaths*f, now
	}
}

// tallyAt returns the tally of m at k, made if it is missing, brought to now.
func tallyAt[K comparable](m map[K]*tableTally, k K, now time.Time) *tableTally {
	t := m[k]
	if t == nil {
		t = &tableTally{at: now}
		m[k] = t
	}
	t.decay(now)
	return t
}

// Feed adds hours of stay and deaths of a bot of level and role at spot,
// at now, to its cell and to the pool of its band and role. Negative or
// not-a-number amounts feed nothing.
func (t *SpotTable) Feed(spot int, level int32, role Role, hours, deaths float64, now time.Time) {
	if t == nil || spot < 0 || !(hours >= 0) || !(deaths >= 0) || math.IsInf(hours, 1) || math.IsInf(deaths, 1) || hours == 0 && deaths == 0 {
		return
	}
	g := tableGroup{band: tableBand(level), role: role}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, c := range []*tableTally{tallyAt(t.cells, tableCell{spot: spot, tableGroup: g}, now), tallyAt(t.pools, g, now)} {
		c.hours += hours
		c.deaths += deaths
	}
}

// Cell is the hours and deaths of the cell of spot for a bot of level and
// role at now, decayed.
func (t *SpotTable) Cell(spot int, level int32, role Role, now time.Time) (hours, deaths float64) {
	if t == nil {
		return 0, 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	c := t.cells[tableCell{spot: spot, tableGroup: tableGroup{band: tableBand(level), role: role}}]
	if c == nil {
		return 0, 0
	}
	c.decay(now)
	return c.hours, c.deaths
}

// Rate is the deaths an hour of spot for a bot of level and role at now:
// the cell's deaths over its hours, shrunk toward the pooled rate of its
// band and role by tablePrior hours. 0 while the pool has no hours: with
// nothing known no spot is told from another.
func (t *SpotTable) Rate(spot int, level int32, role Role, now time.Time) float64 {
	if t == nil {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.rateLocked(spot, tableGroup{band: tableBand(level), role: role}, now)
}

func (t *SpotTable) rateLocked(spot int, g tableGroup, now time.Time) float64 {
	p := t.pools[g]
	if p == nil {
		return 0
	}
	p.decay(now)
	if p.hours <= 0 {
		return 0
	}
	var hours, deaths float64
	if c := t.cells[tableCell{spot: spot, tableGroup: g}]; c != nil {
		c.decay(now)
		hours, deaths = c.hours, c.deaths
	}
	return (deaths + tablePrior*p.deaths/p.hours) / (hours + tablePrior)
}

// Factors are the multipliers 1 / (1 + rate * price) of spots for a bot of
// level and role at now, one lock for all: 1 for every spot while nothing
// is known or the price is 0.
func (t *SpotTable) Factors(spots []int, level int32, role Role, now time.Time) []float64 {
	out := make([]float64, len(spots))
	for i := range out {
		out[i] = 1
	}
	if t == nil || t.price <= 0 {
		return out
	}
	g := tableGroup{band: tableBand(level), role: role}
	t.mu.Lock()
	defer t.mu.Unlock()
	for i, s := range spots {
		out[i] = 1 / (1 + t.rateLocked(s, g, now)*t.price)
	}
	return out
}

// tableScale scales values, a value an hour by spot index, by the table's
// multiplier of each spot for this bot at now. Its keys stay, so a bot
// ranked by the walk alone (no value) is not touched, and the order the
// orders compare their keys in does not change.
func (b *Brain) tableScale(values map[int]float64, now time.Time) {
	t := b.cfg.SpotTable
	if t == nil || t.price <= 0 || len(values) == 0 {
		return
	}
	spots := make([]int, 0, len(values))
	for i := range values {
		spots = append(spots, i)
	}
	s := &b.world.Self
	for k, f := range t.Factors(spots, s.Level, b.persona.Role, now) {
		values[spots[k]] *= f
	}
}

// exposure is the minutes the stay has run at now.
func (st *spotStay) exposure(now time.Time) float64 {
	m := st.rec.Minutes
	if st.running() {
		m += max(now.Sub(st.since).Minutes(), 0)
	}
	return m
}

// stayDeathEvent notes, before the world applies ev, that ev is the bot's
// own death to a monster: the Die clears the attackers its killer is read
// from. A death to a player (killer), to nothing that attacked it (a fall,
// the water, whatever the bot had targeted) and one it entered the world
// with are not.
func (b *Brain) stayDeathEvent(ev Event, now time.Time) {
	s, st := &b.world.Self, &b.stay
	if e, ok := ev.(Die); !ok || !st.open || b.cfg.SpotTable == nil || e.ObjectID != s.ObjectID || s.Dead || b.enteredDie {
		return
	}
	st.monsterDied = b.killer(now) == "" && b.attackerNPC(now) != 0
}

// stayFeed feeds the stay's hours since its last feed, and its monster
// deaths, to the spot table at now: when tableFeedEvery of them are due,
// when force is set (a death, a pause, the stay's end) or when the bot has
// joined a party (the hours before were solo, and the stay feeds nothing
// more). Nothing for a stay that was in a party, nor for an earning spot's:
// a bot under a death penalty farms there by a looser survival bound
// (earnMargin), which would raise the rates of the healthy bots' band.
func (b *Brain) stayFeed(now time.Time, force bool) {
	t, st := b.cfg.SpotTable, &b.stay
	if t == nil || !st.open || st.grouped || st.rec.Earning {
		return
	}
	if b.world.Party.In() {
		st.grouped, st.deaths, force = true, 0, true
	}
	hours := st.exposure(now) - st.fedMin
	if !force && hours < tableFeedEvery.Minutes() || hours <= 0 && st.deaths == 0 {
		return
	}
	hours = max(hours, 0)
	s := &b.world.Self
	t.Feed(st.idx, s.Level, b.persona.Role, hours/60, float64(st.deaths), now)
	st.fedMin += hours
	st.deaths = 0
}

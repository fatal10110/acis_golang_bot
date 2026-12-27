package main

import (
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"sort"
	"strings"
)

// noPreset is the preset of an account with a meter line and no `bot
// starts` line.
const noPreset = "(no start line)"

var brainOrder = [...]string{brainPresent, brainNew}

// halves is a run's accounts grouped by brain, and by preset within a brain.
type halves struct {
	Brain  map[string]*unit            // brain -> its accounts together
	Preset map[string]map[string]*unit // preset -> brain -> its accounts together
	// NoMeter counts the accounts a `bot starts` line shows and no meter
	// line: their brain is not known. NoStart counts the accounts with a
	// meter line and no start line.
	NoMeter, NoStart int
}

func groupByBrain(l *runLog) *halves {
	h := &halves{
		Brain:  map[string]*unit{},
		Preset: map[string]map[string]*unit{},
	}
	for name, a := range l.Accounts {
		brain := l.Brain[name]
		preset, started := l.Preset[name]
		if !started {
			preset = noPreset
			h.NoStart++
		}
		if h.Brain[brain] == nil {
			h.Brain[brain] = &unit{}
		}
		h.Brain[brain].add(a)
		if h.Preset[preset] == nil {
			h.Preset[preset] = map[string]*unit{}
		}
		if h.Preset[preset][brain] == nil {
			h.Preset[preset][brain] = &unit{}
		}
		h.Preset[preset][brain].add(a)
	}
	for name := range l.Preset {
		if _, ok := l.Accounts[name]; !ok {
			h.NoMeter++
		}
	}
	return h
}

// split reports whether both brains have a half.
func (h *halves) split() bool {
	return h.Brain[brainPresent] != nil && h.Brain[brainNew] != nil
}

func (u *unit) rate() [figures]float64 { return rates([]unit{*u}) }

// presetDiff is, for the presets both halves have, the new half's rate less
// the present half's, weighted by the preset's share of the bot-hours of
// both halves together (direct standardization: both halves are read at the
// same preset mix). Presets on one half only are returned apart.
func (h *halves) presetDiff() (weighted [figures]float64, used, only []string) {
	var total float64
	for preset, byBrain := range h.Preset {
		p, n := byBrain[brainPresent], byBrain[brainNew]
		if p == nil || n == nil || p.Hours <= 0 || n.Hours <= 0 {
			only = append(only, preset)
			continue
		}
		used = append(used, preset)
		w := p.Hours + n.Hours
		total += w
		rp, rn := p.rate(), n.rate()
		for f := range figures {
			weighted[f] += w * (rn[f] - rp[f])
		}
	}
	sort.Strings(used)
	sort.Strings(only)
	for f := range figures {
		if total > 0 {
			weighted[f] /= total
		} else {
			weighted[f] = math.NaN()
		}
	}
	return weighted, used, only
}

// filter is the part of l whose accounts keep passes: their sessions, brain,
// preset, switches, character and join orders.
func filter(l *runLog, keep func(name string) bool) *runLog {
	out := &runLog{
		Accounts:  map[string]*account{},
		Character: map[string]string{},
		Joins:     map[string]map[string]int{},
		Brain:     map[string]string{},
		Preset:    map[string]string{},

		AccountSessions: map[string]int{},
		Switches:        map[string]map[string]int{},
	}
	for name, a := range l.Accounts {
		if !keep(name) {
			continue
		}
		out.AccountSessions[name] = l.AccountSessions[name]
		out.Sessions += l.AccountSessions[name]
		out.Accounts[name] = a
		out.Brain[name] = l.Brain[name]
		if c, ok := l.Character[name]; ok {
			out.Character[name] = c
		}
		if j, ok := l.Joins[name]; ok {
			out.Joins[name] = j
		}
		if p, ok := l.Preset[name]; ok {
			out.Preset[name] = p
		}
		if s, ok := l.Switches[name]; ok {
			out.Switches[name] = s
		}
	}
	return out
}

// onlyBrain is the part of l that played brain.
func onlyBrain(l *runLog, brain string) *runLog {
	return filter(l, func(name string) bool { return l.Brain[name] == brain })
}

// margins is the P90 of the difference between two random halves, per
// figure, as percent of the whole run's rate.
type margins [figures]float64

// marginOf draws reps random splits of the whole of units (the sample is all
// of them) and reads the P90, as the sweep does for its last row.
func marginOf(units []unit, reps int, rng *rand.Rand) margins {
	points := sweep(units, []float64{1}, reps, rng)
	if len(points) == 0 {
		var m margins
		for f := range m {
			m[f] = math.NaN()
		}
		return m
	}
	return points[len(points)-1].P90
}

// sides names the two halves of a comparison for its text: the control, whose
// spread gives the margin, and the half judged against it. The accounts of the
// control are the ones brainPresent keys, those of the other brainNew.
type sides struct {
	control, test string
	bots, hours   string // the per-preset table's headers of the two counts
}

// brainSides are the halves of a split run.
var brainSides = sides{control: brainPresent, test: brainNew, bots: "bots p/n", hours: "bot-hours p/n"}

// reading puts a signed difference (new less present, percent) beside the
// margins: inside both, beyond one, or beyond both, and which half it
// favours when it is beyond. test names the half that is not the control.
func reading(f figure, d float64, byBot, byParty float64, test string) string {
	if math.IsNaN(d) || math.IsNaN(byBot) || math.IsNaN(byParty) {
		return "n/a"
	}
	a := math.Abs(d)
	lo, hi := min(byBot, byParty), max(byBot, byParty)
	if a <= lo {
		return "inside both"
	}
	favours := side(f, d, test)
	if a <= hi {
		return "beyond one, " + favours
	}
	return "beyond both, " + favours
}

// side says whether a difference d (test less control) favours the half test:
// more deaths is worse; less exp or adena is worse.
func side(f figure, d float64, test string) string {
	worse := d > 0
	if f != deaths {
		worse = d < 0
	}
	if worse {
		return test + " worse"
	}
	return test + " better"
}

func signed(v float64) string {
	if math.IsNaN(v) {
		return "n/a"
	}
	return fmt.Sprintf("%+.2f %%", v)
}

// minMarginBots is the least number of bots a half needs for a margin to be
// taken from it (the present half, or the present half of one preset).
const minMarginBots = 4

// halfScale is the factor that takes a margin of two simulated halves, each
// half the present half's bot-hours hp, to the real halves of hp and hn
// bot-hours. The variance of a half's rate goes with 1/hours, so the
// difference of the real halves has 1/hp + 1/hn and the simulated one
// 2/hp + 2/hp = 4/hp: the margin falls with the square root of the bot-hours
// (the law of leastHours). It is below 1 for halves of one size, 1 for a new
// half a third of the present one and above 1 for a smaller one.
func halfScale(hp, hn float64) float64 {
	if hp <= 0 || hn <= 0 {
		return math.NaN()
	}
	return math.Sqrt((1 + hp/hn) / 4)
}

// scaled is m times factor.
func (m margins) scaled(factor float64) margins {
	for f := range m {
		m[f] *= factor
	}
	return m
}

// readingOne puts a signed difference (percent) beside one margin: inside
// it, or beyond it and which half it favours.
func readingOne(f figure, d, margin float64, test string) string {
	if math.IsNaN(d) || math.IsNaN(margin) {
		return "n/a"
	}
	if math.Abs(d) <= margin {
		return "inside the margin"
	}
	return "beyond the margin, " + side(f, d, test)
}

// onlyPreset is the part of l whose accounts have preset (noPreset: no start
// line).
func onlyPreset(l *runLog, preset string) *runLog {
	return filter(l, func(name string) bool {
		p, started := l.Preset[name]
		if !started {
			p = noPreset
		}
		return p == preset
	})
}

// rateText writes a figure's rate per bot-hour.
func rateText(f figure, v float64) string {
	if math.IsNaN(v) {
		return "n/a"
	}
	if f == deaths {
		return fmt.Sprintf("%.3f", v)
	}
	return thousands(v)
}

// diffPercent is b less a, in percent of a's magnitude; NaN when a is 0.
func diffPercent(a, b float64) float64 {
	if a == 0 {
		return math.NaN()
	}
	return (b - a) / math.Abs(a) * 100
}

// verdict prints the halves of a run by brain and, when the log holds both,
// each difference beside the margin, in all and by preset. The margin comes
// from the present half's own units, split at random into two halves of half
// its size and scaled to the real halves' bot-hours (halfScale).
func verdict(w io.Writer, l *runLog, cfg config) error {
	h := groupByBrain(l)
	fmt.Fprintln(w, "\n== the halves of the run, by brain ==")
	if l.Unlabelled > 0 {
		fmt.Fprintf(w, "%d of %d session lines carry no brain=: counted as present (a log from before the new brain)\n",
			l.Unlabelled, l.Sessions)
	}
	fmt.Fprintf(w, "accounts started and without a meter line: %d; accounts with a meter line and no start line: %d\n",
		h.NoMeter, h.NoStart)
	if l.PresetChanges > 0 {
		fmt.Fprintf(w, "%d start lines name another preset than the account's first: the first is kept\n", l.PresetChanges)
	}
	fmt.Fprintf(w, "%-9s %6s %11s %10s %14s %14s\n", "brain", "bots", "bot-hours", "deaths/h", "exp/h", "adena/h")
	for _, brain := range brainOrder {
		u := h.Brain[brain]
		if u == nil {
			fmt.Fprintf(w, "%-9s %6d\n", brain, 0)
			continue
		}
		r := u.rate()
		fmt.Fprintf(w, "%-9s %6d %11s %10.3f %14s %14s\n",
			brain, u.Bots, thousands(u.Hours), r[deaths], thousands(r[exp]), thousands(r[adena]))
	}
	if !h.split() {
		fmt.Fprintln(w, "no split in this log: one brain only, nothing to compare")
		return nil
	}
	if n := h.Brain[brainPresent].Bots; n < minMarginBots {
		return fmt.Errorf("%d accounts on the present half: too few to take a margin from", n)
	}
	compare(w, l, h, cfg, brainSides)
	return nil
}

// compare prints the difference of the test half of l from its control half
// (sides) beside the margin, in all and by preset. The control half has at
// least minMarginBots accounts.
func compare(w io.Writer, l *runLog, h *halves, cfg config, s sides) {
	control := onlyBrain(l, brainPresent)
	pu, nu := h.Brain[brainPresent], h.Brain[brainNew]
	rp, rn := pu.rate(), nu.rate()
	weighted, used, only := h.presetDiff()
	scale := halfScale(pu.Hours, nu.Hours)

	rngBot := rand.New(rand.NewPCG(cfg.Seed, 100))
	rngParty := rand.New(rand.NewPCG(cfg.Seed, 101))
	byBot := marginOf(botUnits(control), cfg.Reps, rngBot).scaled(scale)
	byParty := marginOf(partyUnits(control), cfg.Reps, rngParty).scaled(scale)

	fmt.Fprintf(w, "\n== verdict: %s half less %s half, against the margin ==\n", s.test, s.control)
	fmt.Fprintf(w, "margin: P90 of the difference between two random halves of the %s half (%s bot-hours, %d bots), %d splits, seed %d;\n",
		s.control, thousands(pu.Hours), pu.Bots, cfg.Reps, cfg.Seed)
	fmt.Fprintf(w, "each simulated half is half of the %s half, so the margin is scaled to the real halves (%s %s bot-hours, %s %s) by\n",
		s.control, s.control, thousands(pu.Hours), s.test, thousands(nu.Hours))
	fmt.Fprintf(w, "sqrt((1/%s + 1/%s) / (4/%s)) = %.2f (the 1/sqrt(bot-hours) law); difference and margin in percent of the %s half's rate\n",
		s.control, s.test, s.control, scale, s.control)
	fmt.Fprintf(w, "%-7s %10s %10s %10s %10s   %-28s %s\n",
		"figure", "raw", "weighted", "by bot", "by party", "raw reading", "weighted reading")
	for f := range figures {
		raw, wgt := math.NaN(), math.NaN()
		if rp[f] != 0 {
			raw = diffPercent(rp[f], rn[f])
			wgt = weighted[f] / math.Abs(rp[f]) * 100
		}
		fmt.Fprintf(w, "%-7s %10s %10s %10s %10s   %-28s %s\n",
			figureNames[f], signed(raw), signed(wgt), percent(byBot[f]), percent(byParty[f]),
			reading(f, raw, byBot[f], byParty[f], s.test), reading(f, wgt, byBot[f], byParty[f], s.test))
	}
	fmt.Fprintf(w, "weighted: the presets on both halves (%d), each by its share of the bot-hours of both halves together\n", len(used))
	fmt.Fprintln(w, "limit: the halves of a real run are not independent (they share spots, parties, the market and the ground); this margin does not include that")

	h.printPresets(w, l, cfg, s)
	if len(only) > 0 {
		fmt.Fprintf(w, "on one half only, left out of the weights: %v\n", only)
	}
	if len(used) == 0 {
		fmt.Fprintln(w, "no preset is on both halves: no weighted difference")
	}
}

// printPresets prints, per preset and figure, the present half's rate, the
// new half's, the difference (percent of the present rate) and the margin of
// that preset: the P90 of two random halves of the present half's bots of the
// preset, scaled to the preset's real halves (halfScale), by bot, with the
// reading. A preset on one half is listed with that half's numbers. A preset
// with fewer than minMarginBots bots on the present half has no margin.
func (h *halves) printPresets(w io.Writer, l *runLog, cfg config, s sides) {
	fmt.Fprintf(w, "\n== per preset, %s half against %s half ==\n", s.test, s.control)
	fmt.Fprintf(w, "difference and margin: percent of the preset's %s rate; margin: by bot, P90 of two random halves of the preset's %s bots\n", s.control, s.control)
	fmt.Fprintf(w, "%-16s %11s %13s %-7s %12s %12s %10s %9s  %s\n",
		"preset", s.bots, s.hours, "figure", s.control, s.test, "difference", "margin", "reading")
	presets := make([]string, 0, len(h.Preset))
	for p := range h.Preset {
		presets = append(presets, p)
	}
	sort.Strings(presets)
	for i, p := range presets {
		pp, nn := h.Preset[p][brainPresent], h.Preset[p][brainNew]
		var m margins
		for f := range m {
			m[f] = math.NaN()
		}
		if pp != nil && nn != nil && pp.Bots >= minMarginBots {
			rng := rand.New(rand.NewPCG(cfg.Seed, uint64(200+i)))
			m = marginOf(botUnits(onlyPreset(onlyBrain(l, brainPresent), p)), cfg.Reps, rng).scaled(halfScale(pp.Hours, nn.Hours))
		}
		nan := [figures]float64{math.NaN(), math.NaN(), math.NaN()}
		a, b := nan, nan
		var botsP, botsN int
		var hoursP, hoursN float64
		if pp != nil {
			a, botsP, hoursP = pp.rate(), pp.Bots, pp.Hours
		}
		if nn != nil {
			b, botsN, hoursN = nn.rate(), nn.Bots, nn.Hours
		}
		for f := range figures {
			head := strings.Repeat(" ", 16+1+11+1+13)
			if f == 0 {
				head = fmt.Sprintf("%-16s %5d/%-5d %6s/%-6s", p, botsP, botsN, thousands(hoursP), thousands(hoursN))
			}
			d := diffPercent(a[f], b[f])
			read := readingOne(f, d, m[f], s.test)
			if pp == nil || nn == nil {
				read = "one half only"
			}
			fmt.Fprintf(w, "%s %-7s %12s %12s %10s %9s  %s\n", head, figureNames[f],
				rateText(f, a[f]), rateText(f, b[f]), signed(d), percent(m[f]), read)
		}
	}
}

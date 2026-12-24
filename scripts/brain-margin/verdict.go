package main

import (
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"sort"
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

// onlyBrain is the part of l that played brain: its accounts, their
// characters, and their join orders.
func onlyBrain(l *runLog, brain string) *runLog {
	out := &runLog{
		Accounts:  map[string]*account{},
		Character: map[string]string{},
		Joins:     map[string]map[string]int{},
		Brain:     map[string]string{},
		Preset:    map[string]string{},

		AccountSessions: map[string]int{},
	}
	for name, a := range l.Accounts {
		if l.Brain[name] != brain {
			continue
		}
		out.AccountSessions[name] = l.AccountSessions[name]
		out.Sessions += l.AccountSessions[name]
		out.Accounts[name] = a
		out.Brain[name] = brain
		if c, ok := l.Character[name]; ok {
			out.Character[name] = c
		}
		if j, ok := l.Joins[name]; ok {
			out.Joins[name] = j
		}
		if p, ok := l.Preset[name]; ok {
			out.Preset[name] = p
		}
	}
	return out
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

// reading puts a signed difference (new less present, percent) beside the
// margins: inside both, beyond one, or beyond both, and which half it
// favours when it is beyond.
func reading(f figure, d float64, byBot, byParty float64) string {
	if math.IsNaN(d) || math.IsNaN(byBot) || math.IsNaN(byParty) {
		return "n/a"
	}
	a := math.Abs(d)
	lo, hi := min(byBot, byParty), max(byBot, byParty)
	if a <= lo {
		return "inside both"
	}
	worse := d > 0 // more deaths
	if f != deaths {
		worse = d < 0
	}
	side := "new better"
	if worse {
		side = "new worse"
	}
	if a <= hi {
		return "beyond one, " + side
	}
	return "beyond both, " + side
}

func signed(v float64) string {
	if math.IsNaN(v) {
		return "n/a"
	}
	return fmt.Sprintf("%+.2f %%", v)
}

// verdict prints the halves of a run by brain and, when the log holds both,
// each difference beside the margin. The margin comes from the present
// half's own units, split at random into two halves of half its size (so it
// is wider than one at the size of the real halves).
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
	present := onlyBrain(l, brainPresent)
	if len(present.Accounts) < 4 {
		return fmt.Errorf("%d accounts on the present half: too few to take a margin from", len(present.Accounts))
	}

	pu, nu := h.Brain[brainPresent], h.Brain[brainNew]
	rp, rn := pu.rate(), nu.rate()
	weighted, used, only := h.presetDiff()

	fmt.Fprintln(w, "\n== per preset, new half against present half ==")
	fmt.Fprintln(w, "difference: percent of the preset's present rate")
	fmt.Fprintf(w, "%-16s %11s %13s %9s %9s %9s\n", "preset", "bots p/n", "bot-hours p/n", "deaths", "exp", "adena")
	presets := make([]string, 0, len(h.Preset))
	for p := range h.Preset {
		presets = append(presets, p)
	}
	sort.Strings(presets)
	for _, p := range presets {
		pp, nn := h.Preset[p][brainPresent], h.Preset[p][brainNew]
		if pp == nil || nn == nil {
			continue
		}
		a, b := pp.rate(), nn.rate()
		fmt.Fprintf(w, "%-16s %5d/%-5d %6s/%-6s", p, pp.Bots, nn.Bots, thousands(pp.Hours), thousands(nn.Hours))
		for f := range figures {
			d := math.NaN()
			if a[f] != 0 {
				d = (b[f] - a[f]) / math.Abs(a[f]) * 100
			}
			fmt.Fprintf(w, " %9s", signed(d))
		}
		fmt.Fprintln(w)
	}
	if len(only) > 0 {
		fmt.Fprintf(w, "on one half only, left out of the weights: %v\n", only)
	}
	if len(used) == 0 {
		fmt.Fprintln(w, "no preset is on both halves: no weighted difference")
	}

	rngBot := rand.New(rand.NewPCG(cfg.Seed, 100))
	rngParty := rand.New(rand.NewPCG(cfg.Seed, 101))
	byBot := marginOf(botUnits(present), cfg.Reps, rngBot)
	byParty := marginOf(partyUnits(present), cfg.Reps, rngParty)

	fmt.Fprintln(w, "\n== verdict: new half less present half, against the margin ==")
	fmt.Fprintf(w, "margin: P90 of the difference between two random halves of the present half (%s bot-hours, %d bots; each simulated half is half of that,\n",
		thousands(pu.Hours), pu.Bots)
	fmt.Fprintf(w, "so it is wider than one at the real halves' size), %d splits, seed %d; difference and margin in percent of the present half's rate\n",
		cfg.Reps, cfg.Seed)
	fmt.Fprintf(w, "%-7s %10s %10s %10s %10s   %-28s %s\n",
		"figure", "raw", "weighted", "by bot", "by party", "raw reading", "weighted reading")
	for f := range figures {
		raw, wgt := math.NaN(), math.NaN()
		if rp[f] != 0 {
			raw = (rn[f] - rp[f]) / math.Abs(rp[f]) * 100
			wgt = weighted[f] / math.Abs(rp[f]) * 100
		}
		fmt.Fprintf(w, "%-7s %10s %10s %10s %10s   %-28s %s\n",
			figureNames[f], signed(raw), signed(wgt), percent(byBot[f]), percent(byParty[f]),
			reading(f, raw, byBot[f], byParty[f]), reading(f, wgt, byBot[f], byParty[f]))
	}
	fmt.Fprintf(w, "weighted: the presets on both halves (%d), each by its share of the bot-hours of both halves together\n", len(used))
	return nil
}

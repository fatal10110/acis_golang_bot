package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// switchSides are the halves of a switch comparison: the bots without it are
// the control.
var switchSides = sides{control: "off", test: "on", bots: "bots off/on", hours: "hours off/on"}

// addSwitches counts one session of account name under each switch of names,
// the meter's comma-separated switches=; "" names none.
func (l *runLog) addSwitches(name, names string) {
	seen := map[string]bool{}
	for _, s := range strings.Split(names, ",") {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		if l.Switches[name] == nil {
			l.Switches[name] = map[string]int{}
		}
		l.Switches[name][s]++
	}
}

// switchNames are the switches the accounts of l have on in any session,
// sorted.
func switchNames(l *runLog) []string {
	seen := map[string]bool{}
	for _, byName := range l.Switches {
		for s := range byName {
			seen[s] = true
		}
	}
	names := make([]string, 0, len(seen))
	for s := range seen {
		names = append(names, s)
	}
	sort.Strings(names)
	return names
}

// switchSplit is l, the accounts of one brain, with each account keyed by
// switch name in place of its brain, as compare reads halves: brainPresent
// (the control) without it, brainNew with it. An account that has it in some
// of its sessions only is on neither side and counted in mixed.
func switchSplit(l *runLog, name string) (split *runLog, mixed int) {
	split = filter(l, func(a string) bool {
		n := l.Switches[a][name]
		if n != 0 && n != l.AccountSessions[a] {
			mixed++
			return false
		}
		return true
	})
	for a := range split.Accounts {
		if split.Switches[a][name] != 0 {
			split.Brain[a] = brainNew
		} else {
			split.Brain[a] = brainPresent
		}
	}
	return split, mixed
}

// printSwitches compares, inside each brain the log has, the bots with a
// switch on against those with it off: the switch cfg names, or every switch a
// bot of the brain has.
func printSwitches(w io.Writer, l *runLog, cfg config) {
	fmt.Fprintln(w, "\n== switches: the bots with one on against those with it off, inside one brain ==")
	logged := switchNames(l)
	if len(logged) == 0 {
		fmt.Fprintln(w, "no session line of this log carries switches=: every switch is off for every bot")
	} else {
		fmt.Fprintf(w, "switches in the log: %s\n", strings.Join(logged, ", "))
	}
	for _, brain := range brainOrder {
		of := onlyBrain(l, brain)
		if len(of.Accounts) == 0 {
			continue
		}
		names := switchNames(of)
		if cfg.Switch != "" {
			names = []string{cfg.Switch}
		}
		for _, name := range names {
			printSwitch(w, of, brain, name, cfg)
		}
	}
}

// printSwitch compares the bots of l, those of one brain, with switch name on
// and off, or says in one line why there is nothing to compare.
func printSwitch(w io.Writer, l *runLog, brain, name string, cfg config) {
	split, mixed := switchSplit(l, name)
	h := groupByBrain(split)
	off, on := h.Brain[brainPresent], h.Brain[brainNew]
	fmt.Fprintf(w, "\n== switch %s on the %s brain ==\n", name, brain)
	if mixed > 0 {
		fmt.Fprintf(w, "left out: %d accounts with it in some of their sessions only\n", mixed)
	}
	switch {
	case off == nil && on == nil:
		fmt.Fprintln(w, "no bot has it on in every session or off in every session: nothing to compare")
		return
	case on == nil:
		fmt.Fprintf(w, "no bot of the %s brain has it: nothing to compare\n", brain)
		return
	case off == nil:
		fmt.Fprintf(w, "every bot of the %s brain has it: nothing to compare\n", brain)
		return
	case off.Bots < minMarginBots:
		fmt.Fprintf(w, "%d bots without it: too few to take a margin from (%d with it)\n", off.Bots, on.Bots)
		return
	}
	fmt.Fprintf(w, "%-9s %6s %11s %10s %14s %14s\n", "switch", "bots", "bot-hours", "deaths/h", "exp/h", "adena/h")
	for _, row := range []struct {
		name string
		u    *unit
	}{{switchSides.control, off}, {switchSides.test, on}} {
		r := row.u.rate()
		fmt.Fprintf(w, "%-9s %6d %11s %10.3f %14s %14s\n",
			row.name, row.u.Bots, thousands(row.u.Hours), r[deaths], thousands(r[exp]), thousands(r[adena]))
	}
	compare(w, split, h, cfg, switchSides)
}

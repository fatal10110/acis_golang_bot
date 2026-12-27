// Command brain-margin reads the `session meter` lines of a home run of the
// present brain and prints the margin of PQ13 (docs/composition.md, NB10):
// the 90th percentile of the difference between two random halves of its
// bots, for deaths, exp and adena per bot-hour, and the least bot-hours at
// which that quantile is smaller than an effect worth catching.
//
// Of a split run (`brain=` on the meter lines, the preset on `bot starts`) it
// prints the verdict too: each half, each preset, and the new half's
// difference from the present half beside the margin of the present half.
//
// Inside one brain it prints the same comparison of the bots with a switch on
// (`switches=` on the meter lines) against those with it off.
//
// It prints aggregates only: no account or character name leaves memory.
package main

import (
	"flag"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
)

type config struct {
	Seed    uint64
	Reps    int
	Effects []float64
	Profile string // a CPU profile to split by brain label, or empty
	Switch  string // the one switch to compare, or empty for every switch the log names
}

func main() {
	var cfg config
	var effects string
	flag.Uint64Var(&cfg.Seed, "seed", 1, "seed of the random splits")
	flag.IntVar(&cfg.Reps, "n", 2000, "random splits per sample size")
	flag.StringVar(&effects, "effects", "4,8,13,40", "effects to catch, in percent, comma separated")
	flag.StringVar(&cfg.Profile, "profile", "", "a CPU profile (pprof, gzipped or not) to split by its brain label")
	flag.StringVar(&cfg.Switch, "switch", "", "compare the bots with this switch= on against those with it off (default: every switch the log names)")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: brain-margin [flags] ui.log\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	var err error
	if cfg.Effects, err = parseEffects(effects); err == nil {
		err = runFile(os.Stdout, flag.Arg(0), cfg)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "brain-margin:", err)
		os.Exit(1)
	}
}

func parseEffects(s string) ([]float64, error) {
	var out []float64
	for _, w := range strings.Split(s, ",") {
		v, err := strconv.ParseFloat(strings.TrimSpace(w), 64)
		if err != nil || v <= 0 {
			return nil, fmt.Errorf("bad effect %q", w)
		}
		out = append(out, v)
	}
	return out, nil
}

func runFile(w io.Writer, path string, cfg config) error {
	l, err := readLog(path)
	if err != nil {
		return err
	}
	var prof *cpuProfile
	if cfg.Profile != "" {
		if prof, err = readProfileFile(cfg.Profile); err != nil {
			return err
		}
	}
	return run(w, l, prof, cfg)
}

func readLog(path string) (*runLog, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseLog(f)
}

func readProfileFile(path string) (*cpuProfile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readProfile(f)
}

// run prints the margin of the run (of its present half when it holds both
// brains), the halves by brain with the verdict, and the CPU by brain when a
// profile is given. Then it compares, inside each brain, the bots with a
// switch on against those with it off (printSwitches).
func run(w io.Writer, l *runLog, prof *cpuProfile, cfg config) error {
	h := groupByBrain(l)
	if h.Brain[brainPresent] == nil {
		// A switch is compared inside one brain, so a named one needs no present half.
		if cfg.Switch != "" && h.Brain[brainNew] != nil {
			printSwitches(w, l, cfg)
			return nil
		}
		return fmt.Errorf("no account on the present brain: the margin needs a run of it")
	}
	judged := l
	if h.split() {
		judged = onlyBrain(l, brainPresent)
		fmt.Fprintln(w, "split run: the margin below is of the present half")
	}
	if err := report(w, judged, cfg); err != nil {
		return err
	}
	if err := verdict(w, l, cfg); err != nil {
		return err
	}
	printSwitches(w, l, cfg)
	if prof != nil {
		cpuReport(w, prof, h)
	}
	return nil
}

func report(w io.Writer, l *runLog, cfg config) error {
	bots := botUnits(l)
	if len(bots) < 4 {
		return fmt.Errorf("%d accounts in the log: too few to split", len(bots))
	}
	parties := partyUnits(l)
	var hours float64
	for _, u := range bots {
		hours += u.Hours
	}
	base := rates(bots)
	fmt.Fprintf(w, "run: %d accounts, %d sessions, %s bot-hours\n", len(bots), l.Sessions, thousands(hours))
	fmt.Fprintf(w, "whole run per bot-hour: deaths %.3f, exp %s, adena %s\n",
		base[deaths], thousands(base[exp]), thousands(base[adena]))
	fmt.Fprintf(w, "random splits per sample size: %d, seed %d\n\n", cfg.Reps, cfg.Seed)

	fmt.Fprint(w, "party groups: ")
	describeGroups(w, parties, hours)

	for m, mode := range []struct {
		name  string
		units []unit
	}{
		{"split by bot", bots},
		{"split by whole party groups", parties},
	} {
		rng := rand.New(rand.NewPCG(cfg.Seed, uint64(m)))
		points := sweep(mode.units, defaultFractions, cfg.Reps, rng)
		fmt.Fprintf(w, "\n== %s (%d units) ==\n", mode.name, len(mode.units))
		printPoints(w, points)
		printLeast(w, points, cfg.Effects)
	}
	return nil
}

func describeGroups(w io.Writer, parties []unit, hours float64) {
	var multi, single, largest int
	var multiHours float64
	for _, u := range parties {
		if u.Bots > 1 {
			multi++
			multiHours += u.Hours
		} else {
			single++
		}
		largest = max(largest, u.Bots)
	}
	fmt.Fprintf(w, "%d groups of 2 or more bots (largest %d) hold %.1f %% of the bot-hours, %d bots stay single\n",
		multi, largest, multiHours/hours*100, single)
}

func printPoints(w io.Writer, points []point) {
	fmt.Fprintln(w, "P90 of |difference between the halves|, percent of the whole run's rate")
	fmt.Fprintf(w, "%7s %10s %9s %9s %9s\n", "units", "bot-hours", "deaths", "exp", "adena")
	for _, p := range points {
		fmt.Fprintf(w, "%7d %10s", p.Units, thousands(p.Hours))
		for f := range figures {
			fmt.Fprintf(w, " %9s", percent(p.P90[f]))
		}
		fmt.Fprintln(w)
	}
}

func printLeast(w io.Writer, points []point, effects []float64) {
	fmt.Fprintln(w, "\nleast bot-hours (both halves together) with the P90 under the effect;")
	fmt.Fprintln(w, "measured = smallest sample of the grid above that holds, fit = 1/sqrt(bot-hours) law")
	fmt.Fprintf(w, "%7s", "effect")
	for f := range figures {
		fmt.Fprintf(w, " %12s %12s", figureNames[f]+" meas.", figureNames[f]+" fit")
	}
	fmt.Fprintln(w)
	for _, e := range effects {
		fmt.Fprintf(w, "%6.0f%%", e)
		for f := range figures {
			measured, fit := leastHours(points, f, e)
			m := "not reached"
			if !math.IsNaN(measured) {
				m = thousands(measured)
			}
			fmt.Fprintf(w, " %12s %12s", m, thousands(fit))
		}
		fmt.Fprintln(w)
	}
}

func percent(v float64) string {
	if math.IsNaN(v) {
		return "n/a"
	}
	return strconv.FormatFloat(v, 'f', 2, 64) + " %"
}

// thousands writes v rounded to a whole number with commas.
func thousands(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "n/a"
	}
	s := strconv.FormatInt(int64(math.Round(math.Abs(v))), 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if v < 0 {
		s = "-" + s
	}
	return s
}

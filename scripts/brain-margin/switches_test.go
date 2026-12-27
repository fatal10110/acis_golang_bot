package main

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// switchLog builds a run of rows "name brain preset seconds deaths exp adena
// switches"; switches "-" writes no switches=, as a meter line without a
// switch on does.
func switchLog(rows ...string) string {
	var b strings.Builder
	for _, r := range rows {
		w := strings.Fields(r)
		fmt.Fprintf(&b, "time=T level=INFO msg=\"bot starts\" account=%s preset=%s\n", w[0], w[2])
		on := ""
		if w[7] != "-" {
			on = " switches=" + w[7]
		}
		fmt.Fprintf(&b, "time=T level=INFO msg=\"session meter\" account=%s played_s=%s deaths=%s exp=%s adena=%s brain=%s%s\n",
			w[0], w[3], w[4], w[5], w[6], w[1], on)
	}
	return b.String()
}

// nearLog: on the new brain four farmers without near, which differ, and two
// with it, which die twice as often; on the present brain four without it.
var nearLog = switchLog(
	"p1 present farmer 3600 1 1000 100 rest",
	"p2 present farmer 3600 1 1000 100 rest",
	"p3 present farmer 3600 1 1000 100 rest",
	"p4 present farmer 3600 1 1000 100 rest",
	"f1 new farmer 3600 1 900 100 rest",
	"f2 new farmer 3600 2 1000 100 rest",
	"f3 new farmer 3600 2 1000 100 rest",
	"f4 new farmer 3600 3 1100 100 rest",
	"s1 new farmer 3600 4 1000 100 rest,near",
	"s2 new farmer 3600 4 1000 100 near,rest",
)

// sectionOf is out from the header of the comparison of name on brain to the
// next comparison.
func sectionOf(t *testing.T, out, name, brain string) string {
	t.Helper()
	head := "== switch " + name + " on the " + brain + " brain =="
	_, after, ok := strings.Cut(out, head)
	if !ok {
		t.Fatalf("no section %q in\n%s", head, out)
	}
	section, _, _ := strings.Cut(after, "\n== switch ")
	return section
}

func TestSwitchComparisonInsideABrain(t *testing.T) {
	out, err := runText(t, nearLog, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "switches in the log: near, rest\n"; !strings.Contains(out, want) {
		t.Errorf("no line %q in\n%s", want, out)
	}
	near := sectionOf(t, out, "near", "new")
	for _, want := range []string{
		"off            4           4      2.000          1,000            100",
		"on             2           2      4.000          1,000            100",
		"== verdict: on half less off half, against the margin ==",
		"the off half (4 bot-hours, 4 bots)",
		"== per preset, on half against off half ==",
		"bots off/on",
		"on worse",
	} {
		if !strings.Contains(near, want) {
			t.Errorf("no %q in\n%s", want, near)
		}
	}
	// The margin is the off half's own, scaled to the two halves' bot-hours.
	split, mixed := switchSplit(onlyBrain(mustParse(t, nearLog), brainNew), "near")
	off := onlyBrain(split, brainPresent)
	byBot := marginOf(botUnits(off), 200, rand.New(rand.NewPCG(1, 100))).scaled(halfScale(4, 2))
	row := lineWith(near, "deaths ")
	if mixed != 0 || !strings.Contains(row, "+100.00 %") || !strings.Contains(row, percent(byBot[deaths])) {
		t.Errorf("deaths row %q, want +100.00 %% beside the margin %s (mixed %d)", row, percent(byBot[deaths]), mixed)
	}
	// A switch every bot of a brain has: one plain line, for each brain.
	for _, brain := range []string{"present", "new"} {
		got := strings.TrimSpace(sectionOf(t, out, "rest", brain))
		if want := "every bot of the " + brain + " brain has it: nothing to compare"; got != want {
			t.Errorf("rest on %s: %q, want %q", brain, got, want)
		}
	}
	// A switch no bot of the brain has is not listed unless it is asked for.
	if strings.Contains(out, "== switch near on the present brain ==") {
		t.Errorf("near compared on the present brain, which has no bot with it:\n%s", out)
	}
}

func TestSwitchNamed(t *testing.T) {
	var b bytes.Buffer
	if err := run(&b, mustParse(t, nearLog), nil, config{Seed: 1, Reps: 200, Switch: "nera"}); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, brain := range []string{"present", "new"} {
		got := strings.TrimSpace(sectionOf(t, out, "nera", brain))
		if want := "no bot of the " + brain + " brain has it: nothing to compare"; got != want {
			t.Errorf("%s: %q, want %q", brain, got, want)
		}
	}
	if strings.Contains(out, "== switch rest ") {
		t.Errorf("another switch than the one asked for:\n%s", out)
	}
}

func TestSwitchOfANewBrainRun(t *testing.T) {
	log := switchLog(
		"f1 new farmer 3600 1 1000 100 -",
		"f2 new farmer 3600 1 1000 100 -",
		"f3 new farmer 3600 1 1000 100 -",
		"f4 new farmer 3600 1 1000 100 -",
		"s1 new farmer 3600 1 1000 100 near",
	)
	if _, err := runText(t, log, nil); err == nil {
		t.Error("a run with no present account and no switch named: no error")
	}
	var out bytes.Buffer
	if err := run(&out, mustParse(t, log), nil, config{Seed: 1, Reps: 200, Switch: "near"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sectionOf(t, out.String(), "near", "new"), "inside both") {
		t.Errorf("no verdict:\n%s", out.String())
	}
	if strings.Contains(out.String(), "on the present brain") {
		t.Errorf("a section of a brain the run has not:\n%s", out.String())
	}
	if err := run(&out, mustParse(t, ""), nil, config{Seed: 1, Reps: 200, Switch: "near"}); err == nil {
		t.Error("an empty log with a switch named: no error")
	}
}

func TestSwitchNothingToCompare(t *testing.T) {
	present := []string{
		"p1 present farmer 3600 1 1000 100 -",
		"p2 present farmer 3600 1 1000 100 -",
		"p3 present farmer 3600 1 1000 100 -",
		"p4 present farmer 3600 1 1000 100 -",
	}
	for _, tt := range []struct {
		name string
		rows []string
		want []string
	}{
		{
			"too few without it",
			[]string{
				"f1 new farmer 3600 1 1000 100 -",
				"s1 new farmer 3600 1 1000 100 near",
				"s2 new farmer 3600 1 1000 100 near",
			},
			[]string{"1 bots without it: too few to take a margin from (2 with it)"},
		},
		{
			"two runs' draws in one log",
			[]string{
				"f1 new farmer 3600 1 1000 100 near",
				"f1 new farmer 3600 1 1000 100 -",
			},
			[]string{
				"left out: 1 accounts with it in some of their sessions only",
				"no bot has it on in every session or off in every session: nothing to compare",
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runText(t, switchLog(append(tt.rows, present...)...), nil)
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Join(tt.want, "\n")
			if got := strings.TrimSpace(sectionOf(t, out, "near", "new")); got != want {
				t.Errorf("section %q, want %q", got, want)
			}
		})
	}
	out, err := runText(t, switchLog(present...), nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "no session line of this log carries switches=: every switch is off for every bot"; !strings.Contains(out, want) {
		t.Errorf("no line %q in\n%s", want, out)
	}
}

func TestAddSwitchesCountsSessions(t *testing.T) {
	l := mustParse(t, switchLog(
		"a new farmer 3600 1 1 1 near,near",
		"a new farmer 3600 1 1 1 near",
		"a new farmer 3600 1 1 1 -",
	))
	if got := l.Switches["a"]["near"]; got != 2 || len(l.Switches["a"]) != 1 {
		t.Errorf("switches of a: %v, want near in 2 sessions", l.Switches["a"])
	}
}

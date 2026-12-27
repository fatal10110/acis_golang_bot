package main

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"
)

// splitLog builds a made-up split run: lines of "name brain preset seconds
// deaths exp adena". A brain "-" writes no brain=; a preset "-" writes no
// start line. A line "start name preset" writes a start line alone.
func splitLog(rows ...string) string {
	var b strings.Builder
	for _, r := range rows {
		w := strings.Fields(r)
		if w[0] == "start" {
			fmt.Fprintf(&b, "time=T level=INFO msg=\"bot starts\" account=%s preset=%s\n", w[1], w[2])
			continue
		}
		if w[2] != "-" {
			fmt.Fprintf(&b, "time=T level=INFO msg=\"bot starts\" account=%s preset=%s\n", w[0], w[2])
		}
		brain := ""
		if w[1] != "-" {
			brain = " brain=" + w[1]
		}
		fmt.Fprintf(&b, "time=T level=INFO msg=\"session meter\" account=%s played_s=%s deaths=%s entry_deaths=0 exp=%s adena=%s%s switches=rest-with-party\n",
			w[0], w[3], w[4], w[5], w[6], brain)
	}
	return b.String()
}

// unevenLog: farmers and merchants, three farmers and a merchant on the
// present half, a farmer and three merchants on the new one. A farmer does
// the same on both halves (the new half's takes twice the hours, so the
// weights are not equal); a merchant earns 1,000 less adena on the new one.
// A pvp bot is on the new half only.
var unevenLog = splitLog(
	"p1 present farmer 3600 3 3000 300",
	"p2 present farmer 3600 3 3000 300",
	"p3 present farmer 3600 3 3000 300",
	"p4 present merchant 3600 0 100 9000",
	"n1 new farmer 7200 6 6000 600",
	"n2 new merchant 3600 0 100 8000",
	"n3 new merchant 3600 0 100 8000",
	"n4 new merchant 3600 0 100 8000",
	"n5 new pvp 3600 1 50 0",
)

func mustParse(t *testing.T, log string) *runLog {
	t.Helper()
	l, err := parseLog(strings.NewReader(log))
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestParseBrainAndPreset(t *testing.T) {
	log := splitLog(
		"a1 present farmer 3600 0 0 0",
		"a2 new merchant 3600 0 0 0",
		"a3 - pvp 3600 0 0 0",
		"a4 present - 3600 0 0 0",
		"start a2 pvp", // another preset: the first stays
		"start a5 town",
	)
	l := mustParse(t, log)
	wantBrain := map[string]string{"a1": brainPresent, "a2": brainNew, "a3": brainPresent, "a4": brainPresent}
	for a, w := range wantBrain {
		if l.Brain[a] != w {
			t.Errorf("brain of %s = %q, want %q", a, l.Brain[a], w)
		}
	}
	if l.Unlabelled != 1 {
		t.Errorf("unlabelled = %d, want 1", l.Unlabelled)
	}
	if l.Preset["a2"] != "merchant" || l.PresetChanges != 1 {
		t.Errorf("a2 preset %q, changes %d, want merchant and 1", l.Preset["a2"], l.PresetChanges)
	}
	if _, ok := l.Preset["a4"]; ok {
		t.Error("a4 has no start line but a preset")
	}
	h := groupByBrain(l)
	if h.NoMeter != 1 || h.NoStart != 1 {
		t.Errorf("no meter %d, no start %d, want 1 and 1", h.NoMeter, h.NoStart)
	}
	if h.Brain[brainPresent].Bots != 3 || h.Brain[brainNew].Bots != 1 {
		t.Errorf("bots present %d, new %d, want 3 and 1", h.Brain[brainPresent].Bots, h.Brain[brainNew].Bots)
	}
	if h.Preset[noPreset][brainPresent] == nil {
		t.Error("an account without a start line is not under noPreset")
	}
}

func TestParseBrainRefusals(t *testing.T) {
	tests := []struct {
		name string
		log  string
	}{
		{"an account on both brains", splitLog("acc1 present farmer 3600 0 0 0", "acc1 new farmer 3600 0 0 0")},
		{"present then the new brain without a label", splitLog("acc1 new farmer 3600 0 0 0", "acc1 - farmer 3600 0 0 0")},
		{"an unknown brain", splitLog("acc1 newest farmer 3600 0 0 0")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseLog(strings.NewReader(tt.log))
			if err == nil {
				t.Fatal("no error")
			}
			if strings.Contains(err.Error(), "acc1") || strings.Contains(err.Error(), "newest") {
				t.Fatalf("the error carries content: %v", err)
			}
			if !strings.Contains(err.Error(), "line ") {
				t.Fatalf("error = %v, want the line number", err)
			}
		})
	}
}

func TestPresetDiff(t *testing.T) {
	h := groupByBrain(mustParse(t, unevenLog))
	weighted, used, only := h.presetDiff()
	if got := strings.Join(used, ","); got != "farmer,merchant" {
		t.Errorf("used = %s", got)
	}
	if got := strings.Join(only, ","); got != "pvp" {
		t.Errorf("only = %s", got)
	}
	// farmer: 0 difference, 5 hours; merchant: -1000 adena an hour, 4 hours.
	want := [figures]float64{0, 0, -4000.0 / 9}
	for f := range figures {
		if math.Abs(weighted[f]-want[f]) > 1e-9 {
			t.Errorf("weighted %s = %v, want %v", figureNames[f], weighted[f], want[f])
		}
	}
}

func TestPresetDiffNoCommonPreset(t *testing.T) {
	h := groupByBrain(mustParse(t, splitLog("a present farmer 3600 1 1 1", "b new merchant 3600 1 1 1")))
	w, used, only := h.presetDiff()
	if len(used) != 0 || len(only) != 2 || !math.IsNaN(w[deaths]) {
		t.Errorf("weighted %v used %v only %v", w, used, only)
	}
}

func TestReading(t *testing.T) {
	tests := []struct {
		f      figure
		d      float64
		bot    float64
		party  float64
		expect string
	}{
		{deaths, 3, 5, 8, "inside both"},
		{deaths, -5, 5, 8, "inside both"},
		{deaths, 6, 5, 8, "beyond one, new worse"},
		{deaths, -6, 5, 8, "beyond one, new better"},
		{deaths, 9, 5, 8, "beyond both, new worse"},
		{exp, -9, 5, 8, "beyond both, new worse"},
		{exp, 9, 5, 8, "beyond both, new better"},
		{adena, -6, 8, 5, "beyond one, new worse"}, // the party margin is the smaller
		{adena, math.NaN(), 5, 8, "n/a"},
		{adena, 1, math.NaN(), 8, "n/a"},
	}
	for _, tt := range tests {
		if got := reading(tt.f, tt.d, tt.bot, tt.party, "new"); got != tt.expect {
			t.Errorf("reading(%s, %v, %v, %v) = %q, want %q", figureNames[tt.f], tt.d, tt.bot, tt.party, got, tt.expect)
		}
	}
}

func runText(t *testing.T, log string, prof *cpuProfile) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(&out, mustParse(t, log), prof, config{Seed: 1, Reps: 200})
	return out.String(), err
}

func lineWith(out, prefix string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, prefix) {
			return l
		}
	}
	return ""
}

func TestVerdictOfASplitRun(t *testing.T) {
	out, err := runText(t, unevenLog, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"split run: the margin below is of the present half",
		"== verdict: new half less present half, against the margin ==",
		"on one half only, left out of the weights: [pvp]",
		"run: 4 accounts, 4 sessions", // the margin run is the present half
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "carry no brain=") {
		t.Errorf("a labelled log reports unlabelled lines:\n%s", out)
	}
	adena := lineWith(out, "adena ")
	// Present half: 9,900 adena over 4 h = 2,475 an hour. New half: 24,600
	// over 6 h = 4,100, so +65.66 % raw; weighted by 5 h of farmers and 4 h
	// of merchants: (5 * 0 - 4 * 1,000) / 9 = -444.44 an hour, -17.96 %.
	for _, want := range []string{"+65.66 %", "-17.96 %"} {
		if !strings.Contains(adena, want) {
			t.Errorf("adena row lacks %s: %q", want, adena)
		}
	}
	deathsRow := lineWith(out, "deaths ")
	if !strings.Contains(deathsRow, "+0.00 %") { // weighted: no preset differs
		t.Errorf("deaths row lacks the zero weighted difference: %q", deathsRow)
	}
	if !strings.Contains(out, "bot-hours p/n") || !strings.Contains(out, "farmer") || !strings.Contains(out, "merchant") {
		t.Errorf("no per-preset table:\n%s", out)
	}
}

func TestVerdictMarginIsOfThePresentHalf(t *testing.T) {
	// Four identical present bots: the margin of two random halves of them
	// is 0. The new half differs a lot; were it in the sample the margin
	// would not be 0.
	out, err := runText(t, splitLog(
		"p1 present farmer 3600 2 100 100",
		"p2 present farmer 3600 2 100 100",
		"p3 present farmer 3600 2 100 100",
		"p4 present farmer 3600 2 100 100",
		"n1 new farmer 3600 9 900 900",
		"n2 new farmer 3600 1 10 10",
	), nil)
	if err != nil {
		t.Fatal(err)
	}
	row := lineWith(out, "deaths ")
	if !strings.Contains(row, " 0.00 %     0.00 %") {
		t.Errorf("margins not 0 in the deaths row: %q", row)
	}
	if !strings.Contains(row, "beyond both") {
		t.Errorf("a difference beyond a margin of 0 is not read as beyond: %q", row)
	}
}

func TestVerdictOneBrain(t *testing.T) {
	log := splitLog(
		"a1 - farmer 3600 1 10 10",
		"a2 - farmer 3600 2 20 20",
		"a3 - merchant 3600 3 30 30",
		"a4 - merchant 3600 4 40 40",
		"start a5 farmer",
	)
	out, err := runText(t, log, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"4 of 4 session lines carry no brain=: counted as present",
		"accounts started and without a meter line: 1",
		"no split in this log",
		"== split by bot (4 units) ==",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "== verdict") || strings.Contains(out, "split run:") {
		t.Errorf("a one-brain log gets a verdict:\n%s", out)
	}
}

func TestRunRefusals(t *testing.T) {
	tests := []struct {
		name string
		log  string
	}{
		{"no present half", splitLog("a new farmer 3600 1 1 1", "b new farmer 3600 1 1 1", "c new farmer 3600 1 1 1", "d new farmer 3600 1 1 1")},
		{"a present half too small for a margin", splitLog("a present farmer 3600 1 1 1", "b present farmer 3600 1 1 1", "c new farmer 3600 1 1 1")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := runText(t, tt.log, nil); err == nil {
				t.Fatal("no error")
			}
		})
	}
}

func TestOnlyBrainKeepsSessions(t *testing.T) {
	extra := `time=T level=INFO msg="session meter" account=p1 played_s=60 deaths=0 entry_deaths=0 exp=0 adena=0 brain=present` + "\n"
	l := mustParse(t, unevenLog+extra)
	p := onlyBrain(l, brainPresent)
	if len(p.Accounts) != 4 || p.Sessions != 5 {
		t.Errorf("present half: %d accounts, %d sessions, want 4 and 5", len(p.Accounts), p.Sessions)
	}
	if n := onlyBrain(l, brainNew); len(n.Accounts) != 5 || n.Sessions != 5 {
		t.Errorf("new half: %d accounts, %d sessions, want 5 and 5", len(n.Accounts), n.Sessions)
	}
}

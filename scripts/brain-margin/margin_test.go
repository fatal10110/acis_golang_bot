package main

import (
	"bytes"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

func newRNG(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 0)) }

func TestPercentile(t *testing.T) {
	ten := []float64{10, 9, 8, 7, 6, 5, 4, 3, 2, 1}
	tests := []struct {
		name string
		in   []float64
		q    float64
		want float64
	}{
		{"nearest rank of ten", ten, 0.9, 9},
		{"top", ten, 1, 10},
		{"bottom", ten, 0, 1},
		{"one value", []float64{7}, 0.9, 7},
		{"a NaN has no quantile", []float64{1, math.NaN()}, 0.9, math.NaN()},
		{"empty", nil, 0.9, math.NaN()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := percentile(tt.in, tt.q)
			if got != tt.want && !(math.IsNaN(got) && math.IsNaN(tt.want)) {
				t.Fatalf("percentile = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSweepExact(t *testing.T) {
	tests := []struct {
		name  string
		units []unit
		want  [figures]float64
	}{
		{
			name:  "two bots, one with every death: the halves differ by twice the rate",
			units: []unit{{Hours: 1, Deaths: 0, Exp: 5, Adena: 1}, {Hours: 1, Deaths: 2, Exp: 5, Adena: 1}},
			want:  [figures]float64{200, 0, 0},
		},
		{
			name:  "the half's rate is a ratio of sums: equal rates over unequal hours",
			units: []unit{{Hours: 1, Deaths: 1, Exp: 1, Adena: 1}, {Hours: 3, Deaths: 3, Exp: 3, Adena: 3}},
			want:  [figures]float64{0, 0, 0},
		},
		{
			name:  "identical bots",
			units: repeat(unit{Hours: 2, Deaths: 1, Exp: 10, Adena: 7}, 20),
			want:  [figures]float64{0, 0, 0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			points := sweep(tt.units, []float64{1}, 50, newRNG(1))
			if len(points) != 1 || points[0].Units != len(tt.units) {
				t.Fatalf("points = %+v", points)
			}
			if got := points[0].P90; got != tt.want {
				t.Fatalf("P90 = %v, want %v", got, tt.want)
			}
		})
	}
}

func repeat(u unit, n int) []unit {
	out := make([]unit, n)
	for i := range out {
		out[i] = u
	}
	return out
}

func TestSweepSpreadAndSize(t *testing.T) {
	spread := func(width float64) []unit {
		units := make([]unit, 200)
		for i := range units {
			d := 5 + width*float64(i%2*2-1)
			units[i] = unit{Hours: 1, Deaths: d, Exp: 1, Adena: 1}
		}
		return units
	}
	frac := []float64{0.1, 1}
	narrow := sweep(spread(1), frac, 400, newRNG(1))
	wide := sweep(spread(4), frac, 400, newRNG(1))
	for i := range narrow {
		if !(wide[i].P90[deaths] > narrow[i].P90[deaths]) {
			t.Errorf("sample %d: wide %v not above narrow %v", narrow[i].Units, wide[i].P90[deaths], narrow[i].P90[deaths])
		}
	}
	if !(narrow[0].P90[deaths] > narrow[1].P90[deaths]) {
		t.Errorf("a larger sample must have the smaller margin: %v then %v", narrow[0].P90[deaths], narrow[1].P90[deaths])
	}
	if narrow[0].Units != 20 || narrow[0].Hours != 20 || narrow[1].Hours != 200 {
		t.Errorf("sizes = %+v", narrow)
	}
}

func TestSweepSeed(t *testing.T) {
	units := make([]unit, 60)
	for i := range units {
		units[i] = unit{Hours: 1 + float64(i%3), Deaths: float64(i % 7), Exp: float64(i * 3), Adena: float64(i % 5)}
	}
	a := sweep(units, defaultFractions, 100, newRNG(7))
	b := sweep(units, defaultFractions, 100, newRNG(7))
	c := sweep(units, defaultFractions, 100, newRNG(8))
	if !reflect.DeepEqual(a, b) {
		t.Error("the same seed gave two results")
	}
	if reflect.DeepEqual(a, c) {
		t.Error("two seeds gave one result")
	}
	for i := 1; i < len(a); i++ {
		if a[i].Units <= a[i-1].Units {
			t.Errorf("sample sizes not increasing: %d then %d", a[i-1].Units, a[i].Units)
		}
	}
}

func TestLeastHours(t *testing.T) {
	// P90 = 400 / sqrt(hours) at 100, 400 and 1600 bot-hours.
	law := []point{
		{Units: 1, Hours: 100, P90: [figures]float64{40, 40, 40}},
		{Units: 2, Hours: 400, P90: [figures]float64{20, 20, 20}},
		{Units: 3, Hours: 1600, P90: [figures]float64{10, 10, 10}},
	}
	// A noisy grid: the margin dips under 15 at 400 and comes back over it.
	noisy := []point{
		{Units: 1, Hours: 100, P90: [figures]float64{40}},
		{Units: 2, Hours: 400, P90: [figures]float64{10}},
		{Units: 3, Hours: 1600, P90: [figures]float64{20}},
	}
	tests := []struct {
		name         string
		points       []point
		effect       float64
		wantMeasured float64
		wantFit      float64
	}{
		{"reached at the run's size", law, 15, 1600, 711.1},
		{"reached earlier", law, 30, 400, 177.8},
		{"every point under it", law, 50, 100, 64},
		{"not reached: the fit extends the law", law, 5, math.NaN(), 6400},
		{"a dip that does not hold is not the least size", noisy, 15, math.NaN(), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, fit := leastHours(tt.points, deaths, tt.effect)
			if m != tt.wantMeasured && !(math.IsNaN(m) && math.IsNaN(tt.wantMeasured)) {
				t.Errorf("measured = %v, want %v", m, tt.wantMeasured)
			}
			if tt.wantFit != 0 && math.Abs(fit-tt.wantFit) > 0.1 {
				t.Errorf("fit = %v, want %v", fit, tt.wantFit)
			}
		})
	}
}

// fakeRun is a made-up run of n bots, every fourth one led by the bot before.
func fakeRun(n int) *runLog {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "msg=\"bot: restart\" account=acc%d character=Char%d\n", i, i)
		fmt.Fprintf(&b, "msg=\"session meter\" account=acc%d played_s=%d deaths=%d entry_deaths=0 exp=%d adena=%d switches=x\n",
			i, 3600*(20+i%5), i%4, 1000*i, 300*(i%9))
		if i%4 == 0 {
			fmt.Fprintf(&b, "msg=\"party order\" account=acc%d order=\"join Char%d Char%d\"\n", i, i-1, i)
		}
	}
	l, err := parseLog(strings.NewReader(b.String()))
	if err != nil {
		panic(err)
	}
	return l
}

func TestReport(t *testing.T) {
	var out bytes.Buffer
	cfg := config{Seed: 3, Reps: 50, Effects: []float64{4, 13}}
	if err := report(&out, fakeRun(40), cfg); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		"run: 40 accounts, 40 sessions",
		"== split by bot (40 units) ==",
		"== split by whole party groups (",
		"groups of 2 or more bots",
		"not reached",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
	for _, name := range []string{"acc1", "acc2", "Char1", "Char2"} {
		if strings.Contains(got, name) {
			t.Errorf("output carries a name (%q):\n%s", name, got)
		}
	}
	var again bytes.Buffer
	if err := report(&again, fakeRun(40), cfg); err != nil || again.String() != got {
		t.Errorf("the same seed printed another report (err %v)", err)
	}
	if err := report(&out, fakeRun(3), cfg); err == nil {
		t.Error("three bots were split")
	}
}

func TestParseEffects(t *testing.T) {
	if got, err := parseEffects("4, 8.5,13"); err != nil || !reflect.DeepEqual(got, []float64{4, 8.5, 13}) {
		t.Errorf("parseEffects = %v, %v", got, err)
	}
	for _, bad := range []string{"", "x", "4,-1", "0"} {
		if _, err := parseEffects(bad); err == nil {
			t.Errorf("parseEffects(%q) passed", bad)
		}
	}
}

func TestThousands(t *testing.T) {
	for in, want := range map[float64]string{0: "0", 999: "999", 1000: "1,000", 1234567.4: "1,234,567", -1500: "-1,500", math.NaN(): "n/a"} {
		if got := thousands(in); got != want {
			t.Errorf("thousands(%v) = %q, want %q", in, got, want)
		}
	}
}

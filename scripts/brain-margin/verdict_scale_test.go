package main

import (
	"math"
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
)

func TestHalfScale(t *testing.T) {
	tests := []struct {
		name   string
		hp, hn float64
		want   float64
	}{
		{"equal halves", 10, 10, math.Sqrt(0.5)},
		{"new a third of present", 12, 4, 1},
		{"new a sixth of present", 12, 2, math.Sqrt(7.0 / 4)},
		{"new twice the present", 5, 10, math.Sqrt(1.5 / 4)},
		{"empty new half", 5, 0, math.NaN()},
		{"empty present half", 0, 5, math.NaN()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := halfScale(tt.hp, tt.hn)
			if math.IsNaN(tt.want) != math.IsNaN(got) || (!math.IsNaN(got) && math.Abs(got-tt.want) > 1e-12) {
				t.Errorf("halfScale(%g, %g) = %g, want %g", tt.hp, tt.hn, got, tt.want)
			}
		})
	}
}

// percentCells is the numbers of a row written as "x.xx %", in order.
func percentCells(row string) []string {
	return regexp.MustCompile(`-?\d+\.\d+ %`).FindAllString(row, -1)
}

// presentHalf is four present bots that differ in deaths.
const presentHalf = `p1 present farmer 3600 1 100 100
p2 present farmer 3600 2 100 100
p3 present farmer 3600 3 100 100
p4 present farmer 3600 6 100 100`

func TestVerdictMarginScalesToTheRealHalves(t *testing.T) {
	// The same present half, a new half of the same bot-hours and one a
	// sixth of them: the margin is the present half's, scaled to the sizes.
	equal := splitLog(append(strings.Split(presentHalf, "\n"),
		"n1 new farmer 3600 2 100 100", "n2 new farmer 3600 2 100 100", "n3 new farmer 3600 2 100 100", "n4 new farmer 3600 2 100 100")...)
	small := splitLog(append(strings.Split(presentHalf, "\n"), "n1 new farmer 2400 2 100 100")...)

	var got []float64
	for _, tt := range []struct {
		name   string
		log    string
		hn     float64
		factor float64
	}{
		{"equal halves", equal, 4, math.Sqrt(0.5)},
		{"new half a sixth", small, 2.0 / 3, math.Sqrt(7.0 / 4)},
	} {
		out, err := runText(t, tt.log, nil)
		if err != nil {
			t.Fatal(err)
		}
		l := mustParse(t, tt.log)
		raw := marginOf(botUnits(onlyBrain(l, brainPresent)), 200, rand.New(rand.NewPCG(1, 100)))
		want := percent(raw[deaths] * tt.factor)
		party := marginOf(partyUnits(onlyBrain(l, brainPresent)), 200, rand.New(rand.NewPCG(1, 101)))
		wantParty := percent(party[deaths] * tt.factor)
		cells := percentCells(lineWith(out, "deaths "))
		if len(cells) < 4 || cells[2] != want || cells[3] != wantParty {
			t.Errorf("%s: margins by bot and party %v, want %s and %s (unscaled %s, factor %.4f):\n%s",
				tt.name, cells, want, wantParty, percent(raw[deaths]), tt.factor, out)
		}
		if !strings.Contains(out, "1/sqrt(bot-hours) law") {
			t.Errorf("%s: the scaling is not named in the output", tt.name)
		}
		got = append(got, raw[deaths]*tt.factor)
	}
	// The smaller the new half, the wider the margin.
	if !(got[1] > got[0]) {
		t.Errorf("margins %v: the smaller new half is not read against the wider one", got)
	}
	if out, _ := runText(t, small, nil); !strings.Contains(out, "not independent") {
		t.Errorf("the limit is not named in the output:\n%s", out)
	}
}

var presetTableLog = splitLog(strings.Split(`p1 present farmer 3600 1 100 100
p2 present farmer 3600 2 100 100
p3 present farmer 3600 3 100 100
p4 present farmer 3600 2 100 100
n1 new farmer 3600 6 100 100
n2 new farmer 3600 6 100 100
m1 present merchant 3600 0 0 9000
m2 present merchant 3600 0 0 9000
m3 present merchant 3600 0 0 9000
m4 present merchant 3600 0 0 9000
m5 new merchant 3600 0 0 8000
s1 present support 3600 1 10 10
s2 present support 3600 1 10 10
s3 new support 3600 1 10 10
v1 new pvp 3600 1 50 0`, "\n")...)

// presetRow is the cells of the figure's row of the preset in the per-preset
// table: the first row of a preset carries its name and counts, the next two
// only the figure.
func presetRow(t *testing.T, out, preset, figure string) string {
	t.Helper()
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		f := strings.Fields(l)
		skip := len(strings.Fields(preset))
		if len(f) < skip || strings.Join(f[:skip], " ") != preset || i+2 >= len(lines) {
			continue
		}
		for j, name := range figureNames {
			if name == figure {
				row := strings.Fields(lines[i+j])
				if j == 0 {
					row = row[skip+2:] // name, bots p/n, bot-hours p/n
				}
				return strings.Join(row, " ")
			}
		}
	}
	t.Fatalf("no row of %s %s:\n%s", preset, figure, out)
	return ""
}

func TestVerdictPresetTableBesideTheMargin(t *testing.T) {
	out, err := runText(t, presetTableLog, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := mustParse(t, presetTableLog)
	present := onlyBrain(l, brainPresent)
	// Presets sort farmer, merchant, pvp, support: the margin of the
	// farmers draws from its own stream, scaled to their 4 and 2 bot-hours.
	farmers := marginOf(botUnits(onlyPreset(present, "farmer")), 200, rand.New(rand.NewPCG(1, 200)))
	factor := math.Sqrt((1 + 4.0/2) / 4)
	wantMargin := percent(farmers[deaths] * factor)
	if farmers[deaths] == 0 || wantMargin == "n/a" {
		t.Fatalf("the farmers' margin is %v: the log does not test it", farmers)
	}

	tests := []struct {
		preset, figure, want string
	}{
		// farmers: 8 deaths in 4 h against 12 in 2 h, a difference of
		// +200 % of the present 2.000, beyond their margin; exp and adena
		// are equal, inside a margin of 0.
		{"farmer", "deaths", "deaths 2.000 6.000 +200.00 % " + wantMargin + " beyond the margin, new worse"},
		{"farmer", "exp", "exp 100 100 +0.00 % 0.00 % inside the margin"},
		// merchants: adena -11.11 % beyond a margin of 0; no deaths on
		// the present half, so no difference to take.
		{"merchant", "adena", "adena 9,000 8,000 -11.11 % 0.00 % beyond the margin, new worse"},
		{"merchant", "deaths", "deaths 0.000 0.000 n/a n/a n/a"},
		// supports: two present bots, too few for a margin.
		{"support", "deaths", "deaths 1.000 1.000 +0.00 % n/a n/a"},
		// a preset on the new half only: its numbers, nothing to compare.
		{"pvp", "deaths", "deaths n/a 1.000 n/a n/a one half only"},
		{"pvp", "exp", "exp n/a 50 n/a n/a one half only"},
	}
	for _, tt := range tests {
		if got := presetRow(t, out, tt.preset, tt.figure); got != tt.want {
			t.Errorf("%s %s:\n got  %q\n want %q", tt.preset, tt.figure, got, tt.want)
		}
	}
	// A preset on the present half only is listed with its numbers too.
	out, err = runText(t, presetTableLog+splitLog("w1 present workshop 3600 0 0 500"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := presetRow(t, out, "workshop", "adena"), "adena 500 n/a n/a n/a one half only"; got != want {
		t.Errorf("workshop adena: got %q, want %q", got, want)
	}
}

func TestVerdictPresetTableOfAccountsWithoutStartLine(t *testing.T) {
	// Five accounts with a meter line and no start line: they form a preset
	// of their own, with a margin of its own.
	out, err := runText(t, splitLog(
		"a present - 3600 1 100 100", "b present - 3600 2 100 100",
		"c present - 3600 3 100 100", "d present - 3600 6 100 100",
		"e new - 3600 2 100 100",
	), nil)
	if err != nil {
		t.Fatal(err)
	}
	row := presetRow(t, out, noPreset, "deaths")
	if !strings.HasPrefix(row, "deaths 3.000 2.000 -33.33 % ") || strings.Contains(row, "n/a") {
		t.Errorf("row of the accounts without a start line: %q", row)
	}
}

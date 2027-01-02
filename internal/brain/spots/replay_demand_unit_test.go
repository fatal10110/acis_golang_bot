package spots

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestReadDemandStays: a refused route line is no claim in the demand join, quoted or not (#1750).
func TestReadDemandStays(t *testing.T) {
	cases := []struct {
		spot   string
		claims [][2]string // kind and answer of the route lines before the stay, in order
		want   bool
	}{
		{"kept", [][2]string{{"demand", "kept"}}, true},
		{"kept_quoted", [][2]string{{"demand", `"kept: out of refusals"`}}, true},
		{"refused", [][2]string{{"demand", "refused"}}, false},
		{"refused_quoted", [][2]string{{"demand", `"refused: crowd first"`}}, false},
		{"kept_then_refused", [][2]string{{"demand", "kept"}, {"pick", "refused"}}, true},
		{"kept_then_refused_quoted", [][2]string{{"demand", "kept"}, {"pick", `"refused: passes more"`}}, true},
	}
	var log, outcomes strings.Builder
	var want []string
	for _, c := range cases {
		for i, l := range c.claims {
			fmt.Fprintf(&log, `time=2026-12-30T21:0%d:00Z level=INFO msg="spots: route" account=a maker=%s kind=%s char_level=60 answer=%s`+"\n",
				i, c.spot, l[0], l[1])
		}
		fmt.Fprintf(&outcomes, `{"start":"2026-12-30T21:05:00Z","spot":%q,"class":52,"level":60,"brain":"new","minutes":10,`+
			`"margin":2,"model_kill_seconds":10,"model_die_seconds":60}`+"\n", c.spot)
		if c.want {
			want = append(want, c.spot)
		}
	}
	run := t.TempDir()
	for name, body := range map[string]string{
		"bots-final.json": `[{"account":"a","class":52}]`,
		"ui.log.final":    log.String(),
		"outcomes.jsonl":  outcomes.String(),
	} {
		if err := os.WriteFile(filepath.Join(run, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for _, s := range readDemandStays(t, run) {
		got = append(got, s.Spot)
	}
	if !slices.Equal(got, want) {
		t.Errorf("demand stays at %v, want %v", got, want)
	}
}

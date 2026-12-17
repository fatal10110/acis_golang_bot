package errand

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
)

// TestGiveUpNamesAreBotclients holds the tables to the one registry both
// brains count by: the same names in the same order, so a counter reads the
// same on either (19 errands, 9 steps, 16 reasons after "none").
func TestGiveUpNamesAreBotclients(t *testing.T) {
	got, want := GiveUpNames(), botclient.GiveUpNames()
	if !slices.Equal(got.Errands, want.Errands) || !slices.Equal(got.Steps, want.Steps) || !slices.Equal(got.Reasons, want.Reasons) {
		t.Errorf("names %+v, want botclient's %+v", got, want)
	}
	if len(got.Errands) != 19 || len(got.Steps) != 9 || len(got.Reasons) != 16 {
		t.Errorf("%d errands, %d steps, %d reasons, want 19, 9 and 16", len(got.Errands), len(got.Steps), len(got.Reasons))
	}
	for i, n := range idNames {
		if n == "" || ID(i).String() != n {
			t.Errorf("errand %d has the name %q", i, n)
		}
	}
	if ID(200).String() != "other" || Step(200).String() != "other" || Reason(200).String() != "other" {
		t.Error("a value outside the tables is not named other")
	}
}

// TestGiveUpRecord checks ER1's line and counter: the line's message and
// fields are the present brain's (TestSpecErrandGiveUpRecord), one counter
// for each give-up, and a nil recorder records nothing.
func TestGiveUpRecord(t *testing.T) {
	tests := []struct {
		name  string
		calls [][3]any
		want  []string
	}{
		{name: "none"},
		{name: "one", calls: [][3]any{{Shop, StepTalk, ReasonUnreachable}}, want: []string{"shop/talk/unreachable"}},
		{name: "two kinds and a repeat", calls: [][3]any{
			{Market, StepTalk, ReasonLost}, {Supply, StepWalk, ReasonNoPath}, {Market, StepTalk, ReasonLost},
		}, want: []string{"market/talk/lost", "supply/walk/no_route", "market/talk/lost"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, nil, Point{}, nil)
			r.world.Self.Name, r.world.Self.Level = "bot7", 42
			var logs bytes.Buffer
			reg := botmetrics.NewRegistryWithNames(botmetrics.Names{GiveUps: GiveUpNames()})
			rec := NewRecorder(r.world, slog.New(slog.NewJSONHandler(&logs, nil)), reg.NewBot())
			for _, c := range tt.calls {
				rec.GiveUp(c[0].(ID), c[1].(Step), c[2].(Reason))
			}
			var got []string
			for line := range strings.Lines(logs.String()) {
				var rec map[string]any
				if err := json.Unmarshal([]byte(line), &rec); err != nil {
					t.Fatal(err)
				}
				if rec["msg"] != "errand: gave up" || rec["character"] != "bot7" || rec["char_level"] != float64(42) {
					t.Errorf("record %v, want the give-up line of bot7 at level 42", rec)
				}
				keys := slices.Sorted(maps.Keys(rec))
				for _, k := range []string{"time", "msg"} {
					keys = slices.DeleteFunc(keys, func(s string) bool { return s == k })
				}
				if want := []string{"char_level", "character", "errand", "level", "reason", "step"}; !slices.Equal(keys, want) {
					t.Errorf("record keys %v, want %v", keys, want)
				}
				got = append(got, strings.Join([]string{rec["errand"].(string), rec["step"].(string), rec["reason"].(string)}, "/"))
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("give-up records %q, want %q", got, tt.want)
			}
			counts := map[string]uint64{}
			for _, k := range tt.want {
				counts[k]++
			}
			if got := reg.Collect(t0).ErrandGiveUps; !maps.Equal(got, counts) {
				t.Errorf("give-up counters %v, want %v", got, counts)
			}
		})
	}
	t.Run("nil recorder and nil log and metrics", func(t *testing.T) {
		var rec *Recorder
		rec.GiveUp(Trip, StepStart, ReasonNone)
		NewRecorder(nil, nil, nil).GiveUp(Trip, StepStart, ReasonNone)
	})
}

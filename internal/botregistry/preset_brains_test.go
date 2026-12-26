package botregistry

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

func TestParsePresetBrains(t *testing.T) {
	for _, tt := range []struct {
		text, want string
		refused    bool
	}{
		{text: "", want: ""},
		{text: " , ", want: ""},
		{text: "hunter=new", want: "hunter=new"},
		{text: "Town=Present,  farmer=new", want: "farmer=new town=present"},
		{text: "wizard=new", refused: true},
		{text: "hunter=old", refused: true},
		{text: "hunter", refused: true},
		{text: "hunter=new hunter=present", refused: true},
	} {
		got, err := ParsePresetBrains(tt.text)
		if (err != nil) != tt.refused || (err == nil && got.String() != tt.want) {
			t.Errorf("ParsePresetBrains(%q) = %q, %v; want %q, refused %v", tt.text, got, err, tt.want, tt.refused)
		}
		if err := (Settings{PresetBrains: &tt.text}).Validate(); errors.Is(err, ErrSetting) != tt.refused {
			t.Errorf("Validate(%q) = %v, want refused %v", tt.text, err, tt.refused)
		}
	}
}

// TestSavedEmptyPresetBrainsWinsOverFlag: clearing the setting in the panel
// undoes a -preset-brains flag at every later start.
func TestSavedEmptyPresetBrainsWinsOverFlag(t *testing.T) {
	reg := openPanel(t, t.TempDir())
	flags := Settings{PresetBrains: new("hunter=new")}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	start := func() string {
		return *reg.StartSettings(flags, func(string) bool { return true }, quiet).PresetBrains
	}
	if got := start(); got != "hunter=new" {
		t.Fatalf("never saved: %q, want the flag's", got)
	}
	if err := reg.SetSettings(Settings{PresetBrains: new("")}); err != nil {
		t.Fatal(err)
	}
	if got := start(); got != "" {
		t.Fatalf("saved empty: %q, want none", got)
	}
}

// TestRunKeepsItsBrain: a run keeps the brain Config's hooks answered when it
// started, in Run.Brain, the bot list and the party organizer's candidates,
// whatever they answer later; the bot's next run takes the new answer.
func TestRunKeepsItsBrain(t *testing.T) {
	var now atomic.Bool
	name := func() string {
		if now.Load() {
			return BrainNew
		}
		return BrainPresent
	}
	reg := openPanel(t, t.TempDir())
	b := farmerBot("Farm")
	b.Preset, b.Online = botparty.PresetSupport, true
	if _, err := reg.NewBot(b); err != nil {
		t.Fatal(err)
	}
	h := startSupervisor(t, reg, newClock(), 2, withParty, func(c *Config) {
		c.BrainName = func(string, string) string { return name() }
		c.NewBrain = func(string, string) bool { return now.Load() }
		c.OnNewBrain = c.NewBrain
	})
	check := func(when string, run *fakeRun, wantNew bool) {
		t.Helper()
		want := BrainPresent
		if wantNew {
			want = BrainNew
		}
		if run.Brain != want {
			t.Errorf("%s: Run.Brain %q, want %q", when, run.Brain, want)
		}
		list, err := h.sup.List(context.Background())
		if err != nil || len(list) != 1 || list[0].Brain != want {
			t.Errorf("%s: list %+v, %v; want brain %q", when, list, err, want)
		}
		var cands []botparty.Candidate
		if err := h.sup.do(context.Background(), func() { cands = h.sup.candidates() }); err != nil {
			t.Fatal(err)
		}
		if len(cands) != 1 || cands[0].NewBrain != wantNew || cands[0].DriveBrain != wantNew {
			t.Errorf("%s: candidates %+v, want new brain %v", when, cands, wantNew)
		}
	}
	first := h.next(t)
	h.handOver(t, first.Account, townBot("Farm", 0))
	check("started", first, false)
	now.Store(true)
	check("changed while it runs", first, false)
	ctx := context.Background()
	if err := h.sup.Despawn(ctx, first.Account); err != nil {
		t.Fatal(err)
	}
	first.end <- nil
	if err := h.sup.Spawn(ctx, first.Account); err != nil {
		t.Fatal(err)
	}
	second := h.next(t)
	h.handOver(t, second.Account, townBot("Farm", 0))
	check("next run", second, true)
}

package botregistry

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

// hasAttr reports whether r carries the attribute key.
func hasAttr(r slog.Record, key string) bool {
	found := false
	r.Attrs(func(a slog.Attr) bool {
		found = found || a.Key == key
		return !found
	})
	return found
}

// TestBotStartsNamesTheBrain: the "bot starts" line carries the brain Config.BrainName names for the
// bot's preset and account, whether or not the run is split (Config.NewBrain, which only a share
// strictly between 0 and 1 sets), and names none without the hook.
func TestBotStartsNamesTheBrain(t *testing.T) {
	byAccount := func(preset, account string) string {
		if preset != "town" {
			t.Errorf("hook asked about preset %q, want town", preset)
		}
		if account == "hz1" {
			return "new"
		}
		return "present"
	}
	for _, tt := range []struct {
		name      string
		brainName func(preset, account string) string
		split     func(preset, account string) bool
		want      []string
		wantAttr  bool
	}{
		{"no hook", nil, nil, []string{"", ""}, false},
		{"not split: the organizer's hook is nil", byAccount, nil, []string{"new", "present"}, true},
		{"split: the organizer's hook is set", byAccount, func(string, string) bool { return true }, []string{"new", "present"}, true},
		{"no hook beside a split", nil, func(string, string) bool { return true }, []string{"", ""}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var l records
			h := startSupervisor(t, openPanel(t, t.TempDir()), newClock(), 5, withLog(&l), func(c *Config) {
				c.BrainName, c.NewBrain = tt.brainName, tt.split
			})
			for range 2 {
				h.create(t, "town", nil)
			}
			recs := l.find("bot starts")
			if len(recs) != 2 {
				t.Fatalf("%d bot starts lines, want 2", len(recs))
			}
			for i, r := range recs {
				if got := attr(r, "brain"); got != tt.want[i] || hasAttr(r, "brain") != tt.wantAttr {
					t.Errorf("line %d (%s): brain %q (present %v), want %q (present %v)", i, attr(r, "account"), got, hasAttr(r, "brain"), tt.want[i], tt.wantAttr)
				}
				if got := attr(r, "preset"); got != "town" {
					t.Errorf("line %d: preset %q, want town", i, got)
				}
			}
		})
	}
}

// TestListNamesTheBrain: the bot list carries each bot's brain, running or not, from a registry file
// of a version that never held one: the brain is the account's draw, not a saved field.
func TestListNamesTheBrain(t *testing.T) {
	dir := t.TempDir()
	old := `{"version": 2, "prefixes": [{"name": "hz", "marker": {"text": "Bot", "placement": "suffix"}}],
		"bots": [{"account": "hz1", "prefix": "hz", "preset": "town"}, {"account": "hz2", "prefix": "hz", "preset": "support"}]}`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	reg, err := Open(dir)
	if err != nil {
		t.Fatalf("Open of a list without the field: %v", err)
	}
	t.Cleanup(func() { _ = reg.Close() })
	h := startSupervisor(t, reg, newClock(), 5, func(c *Config) {
		c.BrainName = func(preset, account string) string { return preset + "@" + account }
	})
	l := h.list(t)
	if len(l) != 2 || l["hz1"].Brain != "town@hz1" || l["hz2"].Brain != "support@hz2" {
		t.Errorf("brains = %q and %q of %d bots, want town@hz1 and support@hz2", l["hz1"].Brain, l["hz2"].Brain, len(l))
	}
	// The registry keeps no brain: what a bot of the list saves reads back unchanged.
	raw, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(raw); got != old {
		t.Errorf("the registry file changed on a list:\n%s", got)
	}
}

// TestListWithoutBrainHook: a supervisor with no BrainName names no brain.
func TestListWithoutBrainHook(t *testing.T) {
	h := startSupervisor(t, openPanel(t, t.TempDir()), newClock(), 5)
	h.create(t, "town", nil)
	for account, s := range h.list(t) {
		if s.Brain != "" {
			t.Errorf("%s: brain %q, want none", account, s.Brain)
		}
	}
}

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestBrainNameOf: the name the supervisor logs and lists (brainChoice.nameOf, the hook of
// botregistry.Config.BrainName) is the brain of the constructor the panel's bot config sets, for
// every kind of run, split or not: the shares 0 and 1 and -brain leave the organizer's hook nil
// (halves) and still name their brain.
func TestBrainNameOf(t *testing.T) {
	shr := shared{claims: botclient.NewPartyClaims(), nav: &botclient.Nav{}}
	for _, tt := range []struct {
		name   string
		c      brainChoice
		split  bool
		allNew bool
	}{
		{"default", brainChoice{}, false, true},
		{"share 0", brainChoice{shareGiven: true}, false, false},
		{"share 1", brainChoice{share: 1}, false, true},
		{"-brain new", brainChoice{flag: brainNew}, false, true},
		{"-brain present", brainChoice{flag: brainPresent}, false, false},
		{"half", brainChoice{share: 0.5}, true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if (tt.c.halves() != nil) != tt.split {
				t.Fatalf("organizer hook set %v, want %v", tt.c.halves() != nil, tt.split)
			}
			u := uiRunner{brains: tt.c, datapack: "dp", shared: shr}
			names := map[string]int{}
			for i := 1; i <= 40; i++ {
				account := fmt.Sprintf("hz%d", i)
				_, bot, err := u.botConfig(botregistry.Run{Account: account, Preset: "hunter"})
				if err != nil {
					t.Fatalf("%s: %v", account, err)
				}
				want := brainPresent
				if bot.NewSession != nil {
					want = brainNew
				}
				if got := tt.c.nameOf("hunter", account); got != want {
					t.Errorf("%s: named %q, its constructor is the %s brain's", account, got, want)
				}
				names[want]++
			}
			switch {
			case tt.split && (names[brainNew] == 0 || names[brainPresent] == 0):
				t.Errorf("a split run drew %v, want both halves", names)
			case !tt.split && tt.allNew && names[brainNew] != 40:
				t.Errorf("drew %v, want all on the new brain", names)
			case !tt.split && !tt.allNew && names[brainPresent] != 40:
				t.Errorf("drew %v, want all on the present brain", names)
			}
		})
	}
	if got := (brainChoice{share: 1}).nameOf("no such preset", "hz1"); got != "" {
		t.Errorf("a preset the catalog lacks named %q, want none", got)
	}
	// A preset's own present brain is named: swap the catalog's hunter for one.
	saved := presets
	own := slices.Clone(presets)
	i := slices.IndexFunc(own, func(p preset) bool { return p.name == "hunter" })
	own[i].brainName = ""
	presets = own
	t.Cleanup(func() { presets = saved })
	if got := (brainChoice{}).nameOf("hunter", "hz1"); got != brainPresent {
		t.Errorf("a preset's own present brain named %q, want %q", got, brainPresent)
	}
}

// TestBrainAttrs: the run's brain setting as a swarm's and a panel's start line log it.
func TestBrainAttrs(t *testing.T) {
	for _, tt := range []struct {
		name string
		c    brainChoice
		want []any
	}{
		{"default", brainChoice{}, []any{"brain", "preset's own", "brain_new_share", "none"}},
		{"-brain new", brainChoice{flag: brainNew}, []any{"brain", "new", "brain_new_share", "none"}},
		{"share 0", brainChoice{shareGiven: true}, []any{"brain", "preset's own", "brain_new_share", 0.0}},
		{"share", brainChoice{share: 0.25}, []any{"brain", "preset's own", "brain_new_share", 0.25}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.c.attrs(); !slices.Equal(got, tt.want) {
				t.Errorf("attrs = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestPanelStartAttrs: the "panel starts" line names the brain setting of the run beside the rest,
// as the "swarm starts" line does.
func TestPanelStartAttrs(t *testing.T) {
	o := uiOptions{maxOnline: 7, allowlisted: true, brainShare: 0.5}
	got := panelStartAttrs("http://host/", "data", o, maxProcs{})
	want := []any{"url", "http://host/", "data_dir", "data", "max_online", 7, "allowlisted", true, "brain", "preset's own", "brain_new_share", 0.5}
	if len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Errorf("attrs = %v, want them to start with %v", got, want)
	}
	o.brain, o.brainShare = brainNew, 0
	if got := panelStartAttrs("u", "d", o, maxProcs{}); got[9] != "new" {
		t.Errorf("under -brain new: attrs = %v, want brain new", got)
	}
}

// TestPanelNamesTheBrainOfItsBots: `bots ui` wires the brain's name into the supervisor
// (BrainName: o.brains().nameOf), so "bot starts" carries it at the shares where the organizer's
// hook is nil, and "panel starts" the run's setting. The data dir holds one online bot; the
// context is cancelled, so the run dials nothing and stops after the start lines.
func TestPanelNamesTheBrainOfItsBots(t *testing.T) {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte(hex.EncodeToString(key)), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		share string
		brain string
	}{{"1", brainNew}, {"0", brainPresent}} {
		t.Run("share "+tt.share, func(t *testing.T) {
			dir := t.TempDir()
			reg, err := botregistry.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := reg.SetPanel("home", botnames.DefaultMarker); err != nil {
				t.Fatal(err)
			}
			class := botclient.StartingClasses()[0].ID
			if _, err := reg.NewBot(botregistry.Bot{Preset: "hunter", Class: &class, Online: true}); err != nil {
				t.Fatal(err)
			}
			if err := reg.Close(); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			var stderr bytes.Buffer
			args := []string{"-secret-file", secret, "-data-dir", dir, "-listen", "127.0.0.1:0", "-login", "127.0.0.1:1", "-brain-new-share", tt.share}
			if code := runUI(ctx, args, &stderr); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr.String())
			}
			var bot, panel string
			for line := range strings.SplitSeq(stderr.String(), "\n") {
				switch {
				case strings.Contains(line, `msg="bot starts"`):
					bot = line
				case strings.Contains(line, `msg="panel starts"`):
					panel = line
				}
			}
			if !strings.Contains(bot, "preset=hunter brain="+tt.brain) {
				t.Errorf("bot starts = %q, want brain=%s", bot, tt.brain)
			}
			if !strings.Contains(panel, "brain_new_share="+tt.share) {
				t.Errorf("panel starts = %q, want brain_new_share=%s", panel, tt.share)
			}
		})
	}
}

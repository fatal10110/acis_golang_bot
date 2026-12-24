package main

import (
	"fmt"
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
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
		{"default", brainChoice{}, false, false},
		{"share 0", brainChoice{share: 0}, false, false},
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
	// A preset's own new brain is named whatever the share.
	n, _ := findPreset("hunter")
	n.brainName = brainNew
	if got := newBrainOf(t, brainChoice{}, n, "hz1"); !got {
		t.Fatal("setup: the preset's own new brain is not built")
	}
}

// TestBrainAttrs: the run's brain setting as a swarm's and a panel's start line log it.
func TestBrainAttrs(t *testing.T) {
	for _, tt := range []struct {
		name string
		c    brainChoice
		want []any
	}{
		{"default", brainChoice{}, []any{"brain", "preset's own", "brain_new_share", 0.0}},
		{"-brain new", brainChoice{flag: brainNew}, []any{"brain", "new", "brain_new_share", 0.0}},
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

package main

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// demandOn is which demand switches p has on.
func demandOn(p botclient.Persona) [2]bool {
	return [2]bool{p.DemandWornGrade, p.DemandNearLevel}
}

// TestDemandSwitchFlag checks -demand-worn-grade-share and
// -demand-near-level-share of swarm and ui: 0 by default, each its own, a
// share outside 0 to 1 refused, and a share above 0 refused at start when no
// bot can play the new brain (the present brain does not read the switches).
func TestDemandSwitchFlag(t *testing.T) {
	swarm := []string{"-secret-file", "s", "-prefix", "hz", "-bots", "3"}
	ui := []string{"-secret-file", "s"}
	for _, tt := range []struct {
		name    string
		args    []string
		want    restShares
		wantErr string
	}{
		{name: "off by default", want: restShares{withParty: 1}},
		{name: "zero with the present brain", args: []string{"-demand-worn-grade-share", "0", "-brain", "present"}, want: restShares{withParty: 1}},
		{name: "worn grade, new brain", args: []string{"-demand-worn-grade-share", "0.5", "-brain", "new"}, want: restShares{withParty: 1, wornGrade: 0.5}},
		{name: "near level, new share", args: []string{"-demand-near-level-share", "1", "-brain-new-share", "0.5"}, want: restShares{withParty: 1, nearLevel: 1}},
		{name: "worn grade, no brain flag", args: []string{"-demand-worn-grade-share", "0.5"}, want: restShares{withParty: 1, wornGrade: 0.5}},
		{name: "worn grade, present brain", args: []string{"-demand-worn-grade-share", "0.5", "-brain", "present"}, wantErr: "-demand-worn-grade-share above 0 needs bots on the new brain"},
		{name: "near level, present brain", args: []string{"-demand-near-level-share", "0.5", "-brain", "present"}, wantErr: "-demand-near-level-share above 0 needs bots on the new brain"},
		{name: "near level, zero new share", args: []string{"-demand-near-level-share", "0.5", "-brain-new-share", "0"}, wantErr: "-demand-near-level-share above 0 needs bots on the new brain"},
		{name: "over 1", args: []string{"-demand-worn-grade-share", "1.5", "-brain", "new"}, wantErr: "-demand-worn-grade-share"},
		{name: "not a number", args: []string{"-demand-near-level-share", "NaN", "-brain", "new"}, wantErr: "-demand-near-level-share"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			so, swarmErr := parseSwarmFlags(append(swarm, tt.args...), io.Discard)
			uo, uiErr := parseUIFlags(append(ui, tt.args...), io.Discard)
			// The panel checks at start, after its saved settings, which may
			// name a preset's brain (TestPanelDemandSwitchNeedsTheNewBrain).
			if uiErr == nil {
				uiErr = uo.rest.checkBrains(uo.brains())
			}
			for cmd, got := range map[string]struct {
				rest restShares
				err  error
			}{"swarm": {so.rest, swarmErr}, "ui": {uo.rest, uiErr}} {
				switch {
				case tt.wantErr != "":
					if got.err == nil || !strings.Contains(got.err.Error(), tt.wantErr) {
						t.Errorf("%s: err = %v, want one naming %s", cmd, got.err, tt.wantErr)
					}
				case got.err != nil || got.rest != tt.want:
					t.Errorf("%s: shares, err = %+v, %v; want %+v, nil", cmd, got.rest, got.err, tt.want)
				}
			}
		})
	}
}

// TestDemandSwitchGroups pins accounts' groups for the demand switches at a
// share of 0.5: their salt is their own (a change moves bots between groups
// across a restart) and not the old four's (under it hz1 and hz4 would
// differ).
func TestDemandSwitchGroups(t *testing.T) {
	half := restShares{wornGrade: 0.5, nearLevel: 0.5}
	for _, tt := range []struct {
		account string
		want    [2]bool
	}{
		{"hz1", [2]bool{true, false}},
		{"hz2", [2]bool{false, false}},
		{"hz3", [2]bool{true, true}},
		{"hz4", [2]bool{false, true}},
	} {
		var p botclient.Persona
		half.applyNewBrain(&p, tt.account)
		if got := demandOn(p); got != tt.want {
			t.Errorf("%s: demand switches %v, want %v", tt.account, got, tt.want)
		}
		// apply gives every brain the others only.
		var q botclient.Persona
		half.apply(&q, tt.account)
		if got := demandOn(q); got != [2]bool{} {
			t.Errorf("%s: apply turned on %v", tt.account, got)
		}
	}
}

// TestDemandSwitchesOffByDefault: with no share no bot of any preset has a
// demand switch on, whichever brain it plays, in both commands; and a share
// above 0 does not reach a bot of the present brain.
func TestDemandSwitchesOffByDefault(t *testing.T) {
	full := restShares{wornGrade: 1, nearLevel: 1}
	for _, c := range []brainChoice{{}, {share: 0.5}, {flag: brainPresent}, {flag: brainNew}} {
		for _, p := range presets {
			for i := 1; i <= 6; i++ {
				account := fmt.Sprintf("hz%d", i)
				brainCfg := p.brain(shared{claims: botclient.NewPartyClaims()})
				own := c.forAccount(p, account)

				got := swarmBotConfig(p, brainCfg, restShares{withParty: 1}, c, account).Brain.Persona
				if demandOn(got) != [2]bool{} {
					t.Fatalf("swarm %+v %s %s: demand switches %v with no share", c, p.name, account, demandOn(got))
				}
				u := uiRunner{shared: shared{claims: botclient.NewPartyClaims()}, rest: restShares{withParty: 1}}
				if got := u.brain(own, botregistry.Run{Account: account, Preset: p.name}).Persona; demandOn(got) != [2]bool{} {
					t.Fatalf("ui %+v %s %s: demand switches %v with no share", c, p.name, account, demandOn(got))
				}

				want := [2]bool{own.newBrain(), own.newBrain()}
				got = swarmBotConfig(p, brainCfg, full, c, account).Brain.Persona
				if demandOn(got) != want {
					t.Fatalf("swarm %+v %s %s: demand switches %v at full shares, want %v", c, p.name, account, demandOn(got), want)
				}
				u.rest = full
				if got := u.brain(own, botregistry.Run{Account: account, Preset: p.name}).Persona; demandOn(got) != want {
					t.Fatalf("ui %+v %s %s: demand switches %v at full shares, want %v", c, p.name, account, demandOn(got), want)
				}
			}
		}
	}
}

// TestDemandSwitchesNewBrainOnly: under -brain-new-share 0.5 only the accounts
// that play the new brain (hz3, hz5, TestBotConfigsDrawTheBrainByAccount) have
// the switches, in the swarm's config and in the panel's alike, and the old
// four are drawn the same for both halves.
func TestDemandSwitchesNewBrainOnly(t *testing.T) {
	h, _ := findPreset("hunter")
	shr := shared{claims: botclient.NewPartyClaims(), nav: &botclient.Nav{}}
	brainCfg := h.brain(shr)
	rest := restShares{wornGrade: 1, nearLevel: 1, withParty: 1}
	c := brainChoice{share: 0.5}
	u := uiRunner{brains: c, datapack: "dp", shared: shr, rest: rest}
	for account, want := range map[string]bool{"hz1": false, "hz2": false, "hz3": true, "hz4": false, "hz5": true, "hz6": false} {
		swarm := swarmBotConfig(h, brainCfg, rest, c, account)
		_, ui, err := u.botConfig(botregistry.Run{Account: account, Preset: "hunter"})
		if err != nil {
			t.Fatalf("panel %s: %v", account, err)
		}
		for cmd, cfg := range map[string]botclient.BotConfig{"swarm": swarm, "panel": ui} {
			if got := demandOn(cfg.Brain.Persona); got != [2]bool{want, want} {
				t.Errorf("%s %s: demand switches %v, want both %v", cmd, account, got, want)
			}
			if !cfg.Brain.Persona.RestWithParty {
				t.Errorf("%s %s: rest-with-party off", cmd, account)
			}
		}
	}
}

package main

import (
	"fmt"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/botregistry"
)

// TestRestShareFlag checks the -rest-*-share flags of swarm and ui: with no
// flag only rest-with-party on, for every bot; each flag its own; and a share
// outside 0 to 1 refused.
func TestRestShareFlag(t *testing.T) {
	swarm := []string{"-secret-file", "s", "-prefix", "hz", "-bots", "3"}
	ui := []string{"-secret-file", "s"}
	for _, tt := range []struct {
		name    string
		args    []string
		want    restShares
		wantErr string
	}{
		{name: "with party by default", want: restShares{withParty: 1}},
		{name: "on need", args: []string{"-rest-on-need-share", "0.5"}, want: restShares{onNeed: 0.5, withParty: 1}},
		{name: "plain hit", args: []string{"-rest-plain-hit-share", "0.25"}, want: restShares{plainHit: 0.25, withParty: 1}},
		{name: "with party on part", args: []string{"-rest-with-party-share", "0.5"}, want: restShares{withParty: 0.5}},
		{name: "with party off", args: []string{"-rest-with-party-share", "0"}},
		{name: "for rebuff", args: []string{"-rest-for-rebuff-share", "0.1"}, want: restShares{forRebuff: 0.1, withParty: 1}},
		{name: "over 1", args: []string{"-rest-on-need-share", "1.1"}, wantErr: "-rest-on-need-share"},
		{name: "percent", args: []string{"-rest-plain-hit-share", "50"}, wantErr: "-rest-plain-hit-share"},
		{name: "negative", args: []string{"-rest-with-party-share", "-0.1"}, wantErr: "-rest-with-party-share"},
		{name: "not a number", args: []string{"-rest-for-rebuff-share", "NaN"}, wantErr: "-rest-for-rebuff-share"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			so, swarmErr := parseSwarmFlags(append(swarm, tt.args...), io.Discard)
			uo, uiErr := parseUIFlags(append(ui, tt.args...), io.Discard)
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

// restOn is which switches p has on.
func restOn(p botclient.Persona) [4]bool {
	return [4]bool{p.RestOnNeed, p.RestPlainHit, p.RestWithParty, p.RestForRebuff}
}

// TestRestShareSplit checks the split over a swarm's accounts: each switch on
// for about its share and no other switch, drawn apart from the other
// switches, and the same group for an account every time.
func TestRestShareSplit(t *testing.T) {
	const n = 4000
	shares := restShares{onNeed: 0.5, plainHit: 0.25, withParty: 1}
	var count [4]int
	both := 0
	for i := 1; i <= n; i++ {
		account := fmt.Sprintf("hz%d", i)
		var p, again botclient.Persona
		shares.apply(&p, account)
		shares.apply(&again, account)
		if restOn(p) != restOn(again) {
			t.Fatalf("%s: groups %v then %v", account, restOn(p), restOn(again))
		}
		for j, on := range restOn(p) {
			if on {
				count[j]++
			}
		}
		if p.RestOnNeed && p.RestPlainHit {
			both++
		}
	}
	for j, want := range []float64{0.5, 0.25, 1, 0} {
		if got := float64(count[j]) / n; math.Abs(got-want) > 0.03 {
			t.Errorf("switch %d: on for %.3f of the accounts, want about %g", j, got, want)
		}
	}
	// Independent draws: on need and the plain hit meet on 0.5 × 0.25.
	if got := float64(both) / n; math.Abs(got-0.125) > 0.03 {
		t.Errorf("on need and plain hit both on for %.3f of the accounts, want about 0.125", got)
	}
}

// TestRestShareGroups pins accounts' groups: a change of the draw would move
// bots between groups across a restart onto a newer binary, and mix a run's
// figures.
func TestRestShareGroups(t *testing.T) {
	half := restShares{onNeed: 0.5, plainHit: 0.5, withParty: 0.5, forRebuff: 0.5}
	for _, tt := range []struct {
		account string
		want    [4]bool
	}{
		{"hz1", [4]bool{false, true, true, true}},
		{"hz3", [4]bool{true, false, true, false}},
		{"hz4", [4]bool{false, true, false, false}},
	} {
		var p botclient.Persona
		half.apply(&p, tt.account)
		if got := restOn(p); got != tt.want {
			t.Errorf("%s: switches %v, want %v", tt.account, got, tt.want)
		}
	}
}

// TestRestShareBrains checks the brains both commands build: with no share no
// preset's bot has a switch on, and with full shares every one has all four.
func TestRestShareBrains(t *testing.T) {
	full := restShares{onNeed: 1, plainHit: 1, withParty: 1, forRebuff: 1}
	for _, tt := range []struct {
		name string
		rest restShares
		want [4]bool
	}{
		{"no share", restShares{}, [4]bool{}},
		{"full shares", full, [4]bool{true, true, true, true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			u := uiRunner{shared: shared{claims: botclient.NewPartyClaims()}, rest: tt.rest}
			for _, p := range presets {
				for i := 1; i <= 20; i++ {
					r := botregistry.Run{Account: fmt.Sprintf("hz%d", i), Preset: p.name}
					if got := restOn(u.brain(p, r).Persona); got != tt.want {
						t.Fatalf("%s %s: switches %v, want %v", p.name, r.Account, got, tt.want)
					}
				}
			}
		})
	}
	// The swarm's per-account brain copies leave the preset's own alone.
	brain := presets[0].brain(shared{claims: botclient.NewPartyClaims()})
	if _, err := newBots(botclient.SessionConfig{Clock: botclient.SystemClock{}}, presets[0], brain, full, brainChoice{}, botnames.DefaultMarker, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := restOn(brain.Persona); got != [4]bool{} {
		t.Errorf("shared brain after newBots: switches %v, want none", got)
	}
}

// TestAttackOrderSwitch checks -attack-order-share (#1605): off by default,
// refused at start when no bot plays the new brain, given to a bot of the new
// brain only, and drawn under the demand salt by its own name, so it moves no
// account between the demand groups.
func TestAttackOrderSwitch(t *testing.T) {
	swarm := []string{"-secret-file", "s", "-prefix", "hz", "-bots", "3"}
	o, err := parseSwarmFlags(swarm, io.Discard)
	if err != nil || o.rest.attackOrder != 0 {
		t.Fatalf("share with no flag = %v, %v; want 0", o.rest.attackOrder, err)
	}
	o, err = parseSwarmFlags(append(swarm, "-attack-order-share", "0.5", "-brain", "new"), io.Discard)
	if want := (restShares{withParty: 1, attackOrder: 0.5}); err != nil || o.rest != want {
		t.Fatalf("shares = %+v, %v; want %+v", o.rest, err, want)
	}
	_, err = parseSwarmFlags(append(swarm, "-attack-order-share", "0.5", "-brain", "present"), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "-attack-order-share above 0 needs bots on the new brain") {
		t.Errorf("no bot on the new brain: err = %v", err)
	}
	half := restShares{attackOrder: 0.5}
	for account, want := range map[string]bool{"hz1": false, "hz2": true, "hz3": true, "hz4": false} {
		var p, q botclient.Persona
		half.applyNewBrain(&p, account)
		half.apply(&q, account)
		if p.AttackOrder != want || q.AttackOrder || p.DemandWornGrade || p.DemandNearLevel {
			t.Errorf("%s: new brain %+v, present %v; want attack order %v on the new brain only", account, p.AttackOrder, q.AttackOrder, want)
		}
	}
}

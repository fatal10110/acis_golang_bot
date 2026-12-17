package kit

import (
	"bytes"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func TestSitStand(t *testing.T) {
	want := botwire.EncodeRequestActionUse(botwire.ActionSitStand)
	tests := []struct {
		name string
		sent bool // a toggle went out at t0 and was not settled
		clr  bool // ChangeWaitType settled it
		now  time.Duration
		sits bool
	}{
		{name: "nothing in flight", now: 0, sits: true},
		{name: "in flight", sent: true, now: ToggleSettle - time.Nanosecond},
		{name: "in flight at the same time", sent: true, now: 0},
		{name: "settled by the window", sent: true, now: ToggleSettle, sits: true},
		{name: "settled after the window", sent: true, now: ToggleSettle + time.Second, sits: true},
		{name: "settled by the server", sent: true, clr: true, now: time.Millisecond, sits: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var s SitStand
			if tt.sent {
				s.Sent(t0)
			}
			if tt.clr {
				s.Settled()
			}
			a := s.Action(at(tt.now))
			if !tt.sits {
				if a.Kind() != 0 || a.Payload() != nil {
					t.Errorf("Action = kind %v payload %v, want none", a.Kind(), a.Payload())
				}
				return
			}
			if a.Kind() != botclient.ActSitStand || !bytes.Equal(a.Payload(), want) {
				t.Errorf("Action = kind %v payload %v, want ActSitStand %v", a.Kind(), a.Payload(), want)
			}
		})
	}
}

func TestSkillToggles(t *testing.T) {
	var tg SkillToggles
	if tg.Settling(7, t0) {
		t.Error("a nil SkillToggles settles")
	}
	tg.Sent(7, t0)
	tests := []struct {
		name  string
		skill int32
		now   time.Duration
		want  bool
	}{
		{name: "just cast", skill: 7, now: 0, want: true},
		{name: "before the window", skill: 7, now: ToggleSettle - time.Nanosecond, want: true},
		{name: "at the window", skill: 7, now: ToggleSettle},
		{name: "another skill", skill: 8, now: 0},
	}
	for _, tt := range tests {
		if got := tg.Settling(tt.skill, at(tt.now)); got != tt.want {
			t.Errorf("%s: Settling = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestIsToggle(t *testing.T) {
	k := botclient.ClassKit{Relax: 9, Toggles: []botclient.Toggle{{Skill: 7}}}
	tests := []struct {
		name  string
		k     botclient.ClassKit
		skill int32
		want  bool
	}{
		{name: "a combat toggle", k: k, skill: 7, want: true},
		{name: "relax", k: k, skill: 9, want: true},
		{name: "another skill", k: k, skill: 5},
		{name: "no relax is not skill 0", k: botclient.ClassKit{Toggles: []botclient.Toggle{{Skill: 7}}}, skill: 0},
	}
	for _, tt := range tests {
		if got := IsToggle(tt.k, tt.skill); got != tt.want {
			t.Errorf("%s: IsToggle = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestToggleOn(t *testing.T) {
	w := &botclient.World{Buffs: map[int32]time.Time{7: {}, 8: at(time.Minute)}}
	for _, tt := range []struct {
		skill int32
		want  bool
	}{{7, true}, {8, false}, {9, false}} {
		if got := ToggleOn(w, tt.skill); got != tt.want {
			t.Errorf("ToggleOn(%d) = %v, want %v", tt.skill, got, tt.want)
		}
	}
}

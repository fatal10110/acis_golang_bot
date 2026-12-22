package spots

import (
	"math"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestPackFit checks the model bound of a human fighter (margin 2) on the
// packs of #294: the werewolves pass over a level 14 squire with its death
// penalty before any death there, and the one without it once its potions
// spread over the pack do not carry it; the orcs fit while its potions last; a
// level 6 one keeps the toad spots without a potion, and its death penalty
// loses them. kill and die are PackFight's seconds: the same numbers
// botclient's TestPackFit holds, from the same inputs.
func TestPackFit(t *testing.T) {
	with := func(s squire, f func(*squire)) squire { f(&s); return s }
	tests := []struct {
		name      string
		self      squire
		potions   int32
		spot      datapack.Spot
		kill, die float64
		fit       bool
	}{
		{"level 14 at the werewolves, 13 potions", squire14, 13, tiWolves, 38.1, 83.9, true},
		{"level 14 at the werewolves, 3 potions", squire14, 3, tiWolves, 38.1, 60.4, false},
		{"level 14 at the werewolves, no potion", squire14, 0, tiWolves, 38.1, 53.5, false},
		{"level 14 with its death penalty at the werewolves, 13 potions", hurt14, 13, tiWolves, 38.1, 60.8, false},
		{"level 14 at the werewolves in better armour", with(squire14, func(s *squire) { s.pDef = 160 }), 0, tiWolves, 38.1, 86.4, true},
		{"level 14 with its death penalty at the orcs, 13 potions", hurt14, 13, tiOrcs01, 36.5, 82.9, true},
		{"level 14 with its death penalty at the orcs, potions run out", hurt14, 0, tiOrcs01, 36.5, 45.1, false},
		{"level 14 at the orcs, 3 potions", squire14, 3, tiOrcs01, 36.5, 80.2, true},
		{"level 6 at five toads, no potion", squire6, 0, tiToads27, 16.0, 36.3, true},
		{"level 6 with its death penalty at five toads, 12 potions", weak6, 12, tiToads27, 360.9, 38.4, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.self, tt.potions, nil)
			s, bd := r.spots(), r.built()
			kill, die, ok := s.PackFight(&tt.spot, &bd, bd.Kit.SpotMargin, Crew{})
			if !ok || math.Abs(kill-tt.kill) > 0.1 || math.Abs(die-tt.die) > 0.1 {
				t.Errorf("PackFight = %.2f s, %.2f s, %v; want %.1f, %.1f", kill, die, ok, tt.kill, tt.die)
			}
			if got := s.PackFits(&tt.spot, at(0)); got != tt.fit {
				t.Errorf("PackFits = %v, want %v", got, tt.fit)
			}
		})
	}
	for _, tt := range []struct {
		name string
		self squire
		spot datapack.Spot
		set  func(r *rig)
		fit  bool
	}{
		{"stats not in yet", with(squire14, func(s *squire) { s.atkSpd = 0 }), tiWolves, nil, true},
		{"no monster with stats", squire14, datapack.Spot{MinLevel: 11, MaxLevel: 13}, nil, true},
		{"a mystic row's glass cannon margin passes over it", squire14, tiWolves, func(r *rig) { r.w.Self.ClassID = 10 }, false},
		{"SpotPolicy.Margin below 0 turns it off", squire14, tiWolves, func(r *rig) { r.p.Spots.Margin = -1 }, true},
		{"SpotPolicy.Margin replaces the row's", squire14, tiWolves, func(r *rig) { r.p.Spots.Margin = 1.25 }, true},
		{"SpotPolicy.Margin replaces a mystic row's", squire14, tiWolves, func(r *rig) { r.w.Self.ClassID, r.p.Spots.Margin = 10, 1.25 }, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, tt.self, 0, nil)
			if tt.set != nil {
				tt.set(r)
			}
			if got := r.spots().PackFits(&tt.spot, at(0)); got != tt.fit {
				t.Fatalf("PackFits = %v, want %v", got, tt.fit)
			}
		})
	}
}

// TestPackFitHooks holds what the features above give a fit: a leader's crew
// adds its attacks (Hooks.Crew), a servitor out widens the row's margin to its
// own (Hooks.Servitor, SpotMargin), and a feature that is off leaves the bot's
// own fight and its row's margin.
func TestPackFitHooks(t *testing.T) {
	r := newRig(t, squire14, 0, nil)
	s, bd := r.spots(), r.built()
	alone, _, _ := s.PackFight(&tiWolves, &bd, 2, Crew{})
	if in := s.SpotInput(&tiWolves, &bd, 2, Crew{}); in.Servitor != nil || len(in.Attackers) != 0 {
		t.Fatalf("a brain with no servitor or crew has input %+v", in)
	}
	bd.Kit.ServitorSpotMargin = 5
	if m := s.SpotMargin(&bd); m != bd.Kit.SpotMargin {
		t.Errorf("SpotMargin = %v with no servitor, want the row's %v", m, bd.Kit.SpotMargin)
	}

	on := newRig(t, squire14, 0, nil)
	on.hooks.Servitor = func() (charmodel.Profile, bool) { return on.spotsProfile(), true }
	s = on.spots()
	if m := s.SpotMargin(&bd); m != 5 {
		t.Errorf("SpotMargin = %v with a servitor, want its row's 5", m)
	}
	crew := Crew{Attackers: []charmodel.CrewAttacker{{Profile: on.spotsProfile()}}}
	if with, _, _ := s.PackFight(&tiWolves, &bd, 2, crew); with >= alone {
		t.Errorf("kill = %v with an attacker in the crew, want under the bot's alone %v", with, alone)
	}
}

// TestPackOddsCrew holds the crew's attacks in the odds a leader asks of a spot
// (Hooks.Crew, set through Hooks after the value is built): the kill takes less
// than the bot's alone, and the odds are the same without the hook.
func TestPackOddsCrew(t *testing.T) {
	r := newRig(t, squire14, 13, nil)
	s := r.spots()
	_, alone, _, ok := s.PackOdds(&tiWolves, at(0))
	if !ok {
		t.Fatal("no odds for the squire at the werewolves")
	}
	crew := Crew{Attackers: []charmodel.CrewAttacker{{Profile: r.spotsProfile()}}}
	s.Hooks().Crew = func(time.Time) Crew { return crew }
	if _, with, _, ok := s.PackOdds(&tiWolves, at(time.Second)); !ok || with >= alone {
		t.Errorf("kill = %v, %v with an attacker in the crew, want under the bot's alone %v", with, ok, alone)
	}
	s.Hooks().Crew = nil
	if _, again, _, _ := s.PackOdds(&tiWolves, at(2*time.Second)); again != alone {
		t.Errorf("kill = %v with the crew gone, want the bot's alone %v", again, alone)
	}
}

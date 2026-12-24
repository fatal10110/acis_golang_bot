package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestReact: the reaction is due PvPReactMin to PvPReactMax after the event, and none on a nil Pvp.
func TestReact(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	for range 20 {
		got := r.p.React(t0)
		if got.Before(t0.Add(200*time.Millisecond)) || got.After(t0.Add(600*time.Millisecond)) {
			t.Fatalf("React = %v after the event, want 200 to 600 ms", got.Sub(t0))
		}
	}
	var off *Pvp
	if !off.React(t0).IsZero() {
		t.Error("a nil Pvp reacts")
	}
}

// TestInReach: a hit of reach rng reaches a player within it and both collision radii, in 3D.
func TestInReach(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, zones{}, Hooks{})
	r.player(foeID, foeName, Point{X: 118}, 0, 0) // collision radius 9
	for _, tt := range []struct {
		rng  float64
		want bool
	}{{118 - 9 - r.w.Self.CollisionRadius, true}, {118 - 9 - r.w.Self.CollisionRadius - 1, false}, {50, false}} {
		if got := r.p.InReach(foeID, tt.rng, t0); got != tt.want {
			t.Errorf("InReach(%v) = %v, want %v", tt.rng, got, tt.want)
		}
	}
	if r.p.InReach(thirdID, 1e6, t0) {
		t.Error("a player out of sight is reached")
	}
	var off *Pvp
	if off.InReach(foeID, 1e6, t0) {
		t.Error("a nil Pvp reaches")
	}
}

// TestControlDueExport: a control step goes on a fresh opponent and not on one a skill the bot landed
// still holds; a nil Pvp casts none.
func TestControlDueExport(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{})
	r.player(foeID, foeName, Point{X: 100}, 1, 0)
	if !r.p.ControlDue(foeID, stunSkill, charmodel.Fighter{}, charmodel.Fighter{}, false, t0) {
		t.Error("a fresh opponent is held off a stun")
	}
	var off *Pvp
	if off.ControlDue(foeID, stunSkill, charmodel.Fighter{}, charmodel.Fighter{}, false, t0) {
		t.Error("a nil Pvp casts a control step")
	}
}

// TestStepsAndLands: the PvP row's steps come first and the rotation's skills the row does not
// name follow; a skill lands a type or an effect.
func TestStepsAndLands(t *testing.T) {
	got := Steps([]botclient.Step{{Skill: 1}}, []botclient.Step{{Skill: 1}, {Skill: 2}, {Skill: 3, Undead: true}})
	if len(got) != 2 || got[0].Skill != 1 || got[1].Skill != 2 {
		t.Errorf("Steps = %v, want the row's step then the rotation's other skill", got)
	}
	sleep := datapack.Skill{Type: "SLEEP"}
	effect := datapack.Skill{Type: "DEBUFF", Effects: []datapack.Effect{{Name: "Sleep"}}}
	if !Lands(sleep, "SLEEP", "Sleep") || !Lands(effect, "SLEEP", "Sleep") || Lands(datapack.Skill{Type: "MDAM"}, "SLEEP", "Sleep") {
		t.Error("Lands does not tell a sleep by its type or its effect")
	}
}

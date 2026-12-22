package pvp

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// TestSightedBuff: the knights' out-of-combat buff goes up when an archer the
// bot may fight comes within twice a bow's reach, once, through combat's cast
// path.
func TestSightedBuff(t *testing.T) {
	step := botclient.Step{Skill: deflect, Target: botclient.TargetSelf, Sighted: true, Vs: []charmodel.Archetype{charmodel.Archer}}
	const archerClass = 7
	tests := []struct {
		name   string
		steps  []botclient.Step
		hooks  Hooks
		player botclient.CharInfo
		want   bool
	}{
		{"an archer within reach", []botclient.Step{step}, Hooks{}, botclient.CharInfo{PvPFlag: 1, ClassID: archerClass, RHand: bowItem, Pos: Point{X: 900}}, true},
		{"an archer beyond twice a bow's reach", []botclient.Step{step}, Hooks{}, botclient.CharInfo{PvPFlag: 1, ClassID: archerClass, RHand: bowItem, Pos: Point{X: 1100}}, false},
		{"an archer the bot may not fight", []botclient.Step{step}, Hooks{}, botclient.CharInfo{ClassID: archerClass, RHand: bowItem, Pos: Point{X: 900}}, false},
		{"another archetype", []botclient.Step{step}, Hooks{}, botclient.CharInfo{PvPFlag: 1, ClassID: 0, Pos: Point{X: 900}}, false},
		{"a step that is not sighted", []botclient.Step{{Skill: deflect, Target: botclient.TargetSelf, Vs: step.Vs}}, Hooks{}, botclient.CharInfo{PvPFlag: 1, ClassID: archerClass, RHand: bowItem, Pos: Point{X: 900}}, false},
		{"a step on another target", []botclient.Step{{Skill: deflect, Target: botclient.TargetEnemy, Sighted: true, Vs: step.Vs}}, Hooks{}, botclient.CharInfo{PvPFlag: 1, ClassID: archerClass, RHand: bowItem, Pos: Point{X: 900}}, false},
		{"a step of no archetype", []botclient.Step{{Skill: deflect, Target: botclient.TargetSelf, Sighted: true}}, Hooks{}, botclient.CharInfo{PvPFlag: 1, ClassID: archerClass, RHand: bowItem, Pos: Point{X: 900}}, false},
		{"cast a moment ago", []botclient.Step{step}, Hooks{BuffedAt: func(int32, int32) time.Time { return t0.Add(-10 * time.Second) }}, botclient.CharInfo{PvPFlag: 1, ClassID: archerClass, RHand: bowItem, Pos: Point{X: 900}}, false},
		{"cast long ago", []botclient.Step{step}, Hooks{BuffedAt: func(int32, int32) time.Time { return t0.Add(-2 * time.Minute) }}, botclient.CharInfo{PvPFlag: 1, ClassID: archerClass, RHand: bowItem, Pos: Point{X: 900}}, true},
		{"never cast", []botclient.Step{step}, Hooks{BuffedAt: func(int32, int32) time.Time { return time.Time{} }}, botclient.CharInfo{PvPFlag: 1, ClassID: archerClass, RHand: bowItem, Pos: Point{X: 900}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, tt.hooks)
			tt.player.ObjectID, tt.player.Name = foeID, foeName
			r.feed(tt.player, t0)
			a, ok := r.p.SightedBuff(tt.steps, t0)
			if ok != tt.want {
				t.Fatalf("SightedBuff = %v, want %v", ok, tt.want)
			}
			if ok && (a.Kind() != botclient.ActCast || a.Skill() != deflect || a.Object() != selfID) {
				t.Errorf("action %v of skill %d on %d, want a cast of %d on the bot", a.Kind(), a.Skill(), a.Object(), deflect)
			}
			if r.p.Opponent(foeID).Kind != FightNone {
				t.Errorf("seeing the archer recorded the kind %d", r.p.Opponent(foeID).Kind)
			}
		})
	}
}

// TestSightedBuffUnknownSkill: a skill the bot does not know is not cast.
func TestSightedBuffUnknownSkill(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{})
	r.w.Apply(botclient.SkillList{}, t0)
	r.feed(botclient.CharInfo{ObjectID: foeID, Name: foeName, PvPFlag: 1, ClassID: 7, RHand: bowItem, Pos: Point{X: 900}}, t0)
	step := botclient.Step{Skill: deflect, Target: botclient.TargetSelf, Sighted: true, Vs: []charmodel.Archetype{charmodel.Archer}}
	if _, ok := r.p.SightedBuff([]botclient.Step{step}, t0); ok {
		t.Error("a skill the bot does not know is cast")
	}
}

// TestSightedFoe: seeing a player the bot may fight is not a fight: a dead
// player, a blacklisted one and one the rules refuse are not foes, and none
// of them is recorded.
func TestSightedFoe(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{FightFlagged: true}, zones{}, Hooks{})
	r.player(foeID, foeName, Point{X: 30}, 1, 0)
	r.player(thirdID, "third", Point{X: 30}, 0, 0)
	r.player(thirdID+1, "fourth", Point{X: 30}, 1, 0)
	r.player(thirdID+2, "fifth", Point{X: 30}, 1, 0)
	r.w.Object(thirdID + 1).Dead = true
	if !r.p.SightedFoe(foeID, t0) || r.p.SightedFoe(thirdID, t0) || r.p.SightedFoe(thirdID+1, t0) || r.p.SightedFoe(99, t0) {
		t.Error("SightedFoe is not the flagged, living player alone")
	}
	r.mob(mobID, Point{X: 30})
	if r.p.SightedFoe(mobID, t0) {
		t.Error("a monster is a sighted foe")
	}
	if r.p.Opponent(foeID).Kind != FightNone {
		t.Errorf("the sighted check recorded the kind %d", r.p.Opponent(foeID).Kind)
	}
}

package combat

import (
	"reflect"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestNilReceivers calls each exported method of Combat on a nil receiver, with
// the zero value of every argument: none panics. The answers a caller reads are
// the off answers of docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var c *Combat
	v := reflect.ValueOf(c)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s on a nil Combat panicked: %v", name, r)
				}
			}()
			if m.Type().IsVariadic() {
				m.CallSlice(args)
				return
			}
			m.Call(args)
		}()
	}

	if c.CastPending(t0) || c.KnowsAttackSkill() || c.Blacklisted(mobID, t0) || c.MayFight(mobID, t0) ||
		c.CastReady(windStrike, t0) || c.UnderRestraint() || c.Restrained(mobID) || c.Sustaining(t0) ||
		c.BuffDue(selfID, windStrike, t0) || c.BuffDueWithin(selfID, windStrike, 0, t0) || c.Own(botclient.MagicSkillUse{}) {
		t.Error("a nil Combat answers as a combat that is on")
	}
	if r, ok := c.CastReach(windStrike); ok || r != (Reach{}) {
		t.Errorf("CastReach = %+v %v, want none", r, ok)
	}
	if a, walks := c.EngageWalk(mobID, Reach{}, t0); walks || a.Kind() != botclient.ActHold {
		t.Errorf("EngageWalk = %v %v, want the bot free to act", a.Kind(), walks)
	}
	if got := c.AttackReach(); got != (Reach{}) {
		t.Errorf("AttackReach = %+v, want a melee attack's", got)
	}
	if c.EngageTarget() != 0 || c.EngageStand() != (Point{}) || c.EngagedOn() != 0 || c.OpenedOn() != 0 || c.Attackers(t0) != nil || c.UndeadSpots(nil, nil) != nil {
		t.Error("a nil Combat holds an engagement")
	}
	if a := c.CastOn(mobID, windStrike, true, t0); a.Kind() != botclient.ActHold {
		t.Errorf("CastOn = %v, want nothing", a.Kind())
	}
	if a := c.SitDown(t0); a.Kind() != botclient.ActHold {
		t.Errorf("SitDown = %v, want nothing", a.Kind())
	}
	if c.Hooks() != nil {
		t.Error("a nil Combat has hooks")
	}
	if s, o, at := c.LastCast(); s != 0 || o != 0 || !at.IsZero() {
		t.Error("a nil Combat has a cast")
	}
	for name, rule := range map[string]func(time.Time) (Action, bool){
		"critical": c.RuleCritical, "heal": c.RuleHeal, "outnumbered": c.RuleOutnumbered, "attacked": c.RuleAttacked,
	} {
		if a, ok := rule(t0); ok || a.Kind() != botclient.ActHold {
			t.Errorf("the row %s of a nil Combat matched: %v %v", name, a.Kind(), ok)
		}
	}
	if a, ok := c.Heal(selfID, t0); ok || a.Kind() != botclient.ActHold {
		t.Error("a nil Combat heals")
	}
	if c.Fight(mobID, t0).Kind() != botclient.ActHold || c.Flee(mobID, t0).Kind() != botclient.ActHold ||
		c.TurnAround(0, t0).Kind() != botclient.ActHold || c.CheckedStep(40, t0, 0).Kind() != botclient.ActHold {
		t.Error("a nil Combat acts")
	}
	if c.Patients(t0) != nil || c.RefusesCast(msgNotEnoughMP, t0) {
		t.Error("a nil Combat has patients or a cast to refuse")
	}
	if at, ok := c.UsedAt(1061); ok || !at.IsZero() {
		t.Error("a nil Combat remembers an item used")
	}
}

// TestRanksMatchBotclient holds the pass ranks to the Step.Rank of the kept code.
func TestRanksMatchBotclient(t *testing.T) {
	for _, tt := range []struct {
		step botclient.Step
		want int
	}{
		{botclient.Step{Target: botclient.TargetSelf}, rankSelf},
		{botclient.Step{Target: botclient.TargetEnemy, SelfHPBelow: 50}, rankSustain},
		{botclient.Step{Target: botclient.TargetEnemy}, rankAttack},
		{botclient.Step{Target: botclient.TargetLeaderTarget}, rankAttack},
		{botclient.Step{Target: botclient.TargetSelf, Filler: true}, rankFiller},
	} {
		if got := tt.step.Rank(); got != tt.want {
			t.Errorf("Rank of %+v = %d, want %d", tt.step, got, tt.want)
		}
	}
}

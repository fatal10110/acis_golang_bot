package training

import (
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
)

// heldAt is a decision at now that must send no frame and hold the rule: the
// visit waits for an answer.
func (r *rig) heldAt(now time.Time) {
	r.t.Helper()
	if a, ok := r.rule(now); !ok || a.Kind() != 0 && a.Kind() != botclient.ActHold {
		r.t.Fatalf("at %v: frame = %v %v, want the rule held", now.Sub(t0), a.Kind(), ok)
	}
}

// gaveUp holds that the errand's give-up line names step.
func (r *rig) gaveUp(step errand.Step) {
	r.t.Helper()
	if want := "step=" + step.String() + " reason=timeout"; !strings.Contains(r.log.String(), want) {
		r.t.Errorf("log %q lacks %q", r.log.String(), want)
	}
}

// TestSkillAnswers holds the visit's answers the server may send out of turn or
// that end it: a cost above the SP skips the skill and the visit ends due at
// that SP, another type of list, another skill's cost and a done answer.
func TestSkillAnswers(t *testing.T) {
	t.Run("a cost above the SP", func(t *testing.T) {
		r, now := atList(t, 200, heal1, might1)
		r.want(now, botclient.ActSkillInfo)
		r.event(botclient.AcquireSkillInfo{ID: skillHeal, Level: 1, Cost: 300}, now)
		// Might costs more than the SP too: the visit ends, due again at the
		// cheapest of the two.
		r.none(now)
		if r.tr.Active() || r.tr.doneLevel != 15 || r.tr.needSP != 300 {
			t.Errorf("after the visit: active %v doneLevel %d needSP %d, want over, 15 and 300", r.tr.Active(), r.tr.doneLevel, r.tr.needSP)
		}
	})
	t.Run("a list of another type", func(t *testing.T) {
		r, now := atList(t, 500, heal1)
		// Not the visit's list (another type's, as the fishing and clan skills
		// come): the offer stays Heal.
		r.event(botclient.AcquireSkillList{Type: 1, Skills: []botclient.AcquirableSkill{might1}}, now)
		if a := r.want(now, botclient.ActSkillInfo); string(a.Payload()) != string(infoReq(skillHeal, 1)) {
			t.Errorf("cost request % x, want Heal 1", a.Payload())
		}
	})
	t.Run("the cost of another skill", func(t *testing.T) {
		r, now := atList(t, 500, heal1, might1)
		r.want(now, botclient.ActSkillInfo)
		r.event(botclient.AcquireSkillInfo{ID: skillMight, Level: 1, Cost: 470}, now)
		r.heldAt(now.Add(time.Second))
		r.event(botclient.AcquireSkillInfo{ID: skillHeal, Level: 1, Cost: 160}, now.Add(time.Second))
		if a := r.want(now.Add(time.Second), botclient.ActLearnSkill); string(a.Payload()) != string(learnReq(skillHeal, 1)) {
			t.Errorf("learn request % x, want Heal 1", a.Payload())
		}
	})
	t.Run("the end of the list", func(t *testing.T) {
		r, now := atList(t, 500, heal1)
		r.want(now, botclient.ActSkillInfo)
		r.event(botclient.AcquireSkillInfo{ID: skillHeal, Level: 1, Cost: 160}, now)
		r.want(now, botclient.ActLearnSkill)
		r.event(botclient.AcquireSkillDone{}, now)
		r.none(now)
		if r.tr.Active() || r.tr.doneLevel != 15 {
			t.Errorf("after the done answer: active %v doneLevel %d, want over at level 15", r.tr.Active(), r.tr.doneLevel)
		}
	})
}

// TestGiveUpSteps holds that an errand that runs errandFor short of its list
// gives up recording the step it stalled at: the page, the skill list link, the
// list's first answer, the learn's answer.
func TestGiveUpSteps(t *testing.T) {
	tests := []struct {
		name string
		to   func(t *testing.T) (*rig, time.Time)
		step errand.Step
	}{
		{"the page never opens", func(t *testing.T) (*rig, time.Time) {
			r := newRig(t, 200)
			r.want(t0, botclient.ActSelect)
			return r, t0
		}, errand.StepTalk},
		{"the skill list never comes", func(t *testing.T) (*rig, time.Time) {
			r := newRig(t, 200)
			r.want(t0, botclient.ActSelect)
			r.world.Apply(botclient.MyTargetSelected{ObjectID: trainerObj}, t0)
			r.want(t0, botclient.ActTalk)
			r.page(t0)
			r.want(t0, botclient.ActBypass)
			return r, t0
		}, errand.StepLink},
		{"the cost never comes", func(t *testing.T) (*rig, time.Time) {
			r, now := atList(t, 500, heal1)
			r.want(now, botclient.ActSkillInfo)
			return r, now
		}, errand.StepList},
		{"the learn is never answered", func(t *testing.T) (*rig, time.Time) {
			r, now := atList(t, 500, heal1)
			r.want(now, botclient.ActSkillInfo)
			r.event(botclient.AcquireSkillInfo{ID: skillHeal, Level: 1, Cost: 160}, now)
			r.want(now, botclient.ActLearnSkill)
			return r, now
		}, errand.StepRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, now := tt.to(t)
			r.none(now.Add(errandFor))
			if r.tr.Active() || r.tr.doneLevel != 15 || !r.tr.since.IsZero() {
				t.Errorf("after the bound: active %v doneLevel %d since %v, want over for this level", r.tr.Active(), r.tr.doneLevel, r.tr.since)
			}
			r.gaveUp(tt.step)
		})
	}
}

// spawnRig is a level 15 mystic with no trainer in sight and its spawn 5000 away
// on the travel map, on the split navigation, the bot and the spawn on one side
// of its wall.
func spawnRig(t testing.TB) *rig {
	t.Helper()
	r := newRig(t, 200)
	delete(r.world.Objects, trainerObj)
	r.cfg.Travel = spawnMap(trainerNPC, Point{X: 5000})
	n := splitNav(t)
	r.world.SetGround(n.Engine)
	r.rebuild(n, nil)
	return r
}

// TestWalkGivesUp holds that a walk that never gets to the spawn gives up at the
// errand's bound, recording the walk.
func TestWalkGivesUp(t *testing.T) {
	r := spawnRig(t)
	r.want(t0, botclient.ActMove)
	if !r.tr.walk.Active() {
		t.Fatal("no walk to the spawn")
	}
	r.none(t0.Add(errandFor))
	if r.tr.walk.Active() || r.tr.doneLevel != 15 {
		t.Errorf("after the bound: walk %v doneLevel %d, want over for this level", r.tr.walk.Active(), r.tr.doneLevel)
	}
	r.gaveUp(errand.StepWalk)
}

// TestPenned holds that a bot told to follow, and a member of a player's party
// off its leader's town, walks to no trainer out of sight; one in no party does.
func TestPenned(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *rig)
		walk  bool
	}{
		{"free", nil, true},
		{"told to follow", func(r *rig) { r.following = true }, false},
		{"a member of a player's party", func(r *rig) {
			r.world.Party = botclient.Party{LeaderID: pcID, Members: map[int32]*botclient.PartyMate{pcID: {}}}
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := spawnRig(t)
			if tt.setup != nil {
				tt.setup(r)
			}
			a, ok := r.rule(t0)
			if got := ok && a.Kind() == botclient.ActMove; got != tt.walk || r.tr.walk.Active() != tt.walk {
				t.Errorf("rule = %v %v, walk %v, want a walk: %v", a.Kind(), ok, r.tr.walk.Active(), tt.walk)
			}
		})
	}
}

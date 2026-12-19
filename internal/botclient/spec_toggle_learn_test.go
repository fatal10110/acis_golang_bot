package botclient_test

// The trainer does not teach a combat toggle no level of the class's row
// covers (#1325): the bot would never turn it on, so its SP and the adena of
// the visit are not spent on it. A toggle covered from a later level is
// learned from the start (Accuracy of a warrior, from 31; a gladiator's row
// covers it from its first level), and so is every other skill of the kit.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/opcode"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// toggleTrainerConfig is the trainer of the fighters' toggle specs: the fixture's
// trainer 30022 teaches the class under test too.
func toggleTrainerConfig(class int32) botclient.BrainConfig {
	cfg := trainerConfig()
	botclient.AddTrainer(cfg.Travel, class, botclient.TrainerNPC)
	return cfg
}

// Features: training.
//
// A visit learns the toggles the class's regeneration covers from some level
// and leaves the ones it covers at none; with every toggle covered, it learns
// them all in the kit's order.
func TestSpecToggleLearn(t *testing.T) {
	const accuracy, vicious, frenzy = botclient.SkillAccuracy, botclient.SkillViciousStance, botclient.SkillWarFrenzy
	row := func(id int32) botclient.AcquirableSkill {
		return botclient.AcquirableSkill{ID: id, Level: 1, Cost: 100}
	}
	for _, tc := range []struct {
		name     string
		class    int32
		level    int32
		covered  bool // NoToggleCover: the table is empty
		offered  []int32
		learns   []int32
		leftOver []int32 // asked for no more once these are all the list offers
	}{
		{
			"a gladiator learns Accuracy, covered from the first level, and neither stance nor frenzy",
			botclient.ClassGladiator, 40, false,
			[]int32{vicious, frenzy, accuracy},
			[]int32{accuracy},
			[]int32{vicious, frenzy},
		},
		{
			"a warrior learns Accuracy at level 20, covered from 31",
			botclient.ClassWarrior, 20, false,
			[]int32{vicious, accuracy},
			[]int32{accuracy},
			[]int32{vicious},
		},
		{
			"with every toggle covered a gladiator learns them in the kit's order",
			botclient.ClassGladiator, 40, true,
			[]int32{frenzy, vicious, accuracy},
			[]int32{accuracy, vicious, frenzy},
			nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.covered {
				botclient.NoToggleCover(t)
			}
			s := newSpec(t, toggleTrainerConfig(tc.class))
			s.enter(me(tc.class, tc.level, 5000), trainerInSight)
			s.selectsTrainer()
			s.talksToTrainer()
			s.feed(trainerPage)
			s.want(10*time.Second, "train", botwire.ClientRequestBypassToServer{Command: skillList})
			left := make([]botclient.AcquirableSkill, 0, len(tc.offered))
			for _, id := range tc.offered {
				left = append(left, row(id))
			}
			s.feed(botclient.AcquireSkillList{Skills: left})
			for _, id := range tc.learns {
				s.want(10*time.Second, "train", botwire.ClientSkillRequest{Op: opcode.GameClientRequestAcquireSkillInfo, ID: id, Level: 1})
				s.feed(botclient.AcquireSkillInfo{ID: id, Level: 1, Cost: 100})
				s.want(10*time.Second, "train", botwire.ClientSkillRequest{Op: opcode.GameClientRequestAcquireSkill, ID: id, Level: 1})
				// The server answers a learn with the list of what is left.
				left = offerWithout(left, id)
				s.feed(botclient.AcquireSkillList{Skills: left})
			}
			for _, p := range s.framesFor(30 * time.Second) {
				if p, ok := p.(botwire.ClientSkillRequest); ok {
					t.Errorf("asked for skill %d (op %d) with only %v left", p.ID, p.Op, tc.leftOver)
				}
			}
		})
	}
}

// offerWithout is skills but the one of id.
func offerWithout(skills []botclient.AcquirableSkill, id int32) []botclient.AcquirableSkill {
	var rest []botclient.AcquirableSkill
	for _, s := range skills {
		if s.ID != id {
			rest = append(rest, s)
		}
	}
	return rest
}

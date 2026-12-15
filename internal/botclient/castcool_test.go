package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestCastTimes checks the predicted hit and cool time of a cast
// (cast/controller.go buildPlan): both scaled by cast or attack speed, cut by
// a spiritshot for a magic skill, the cool time with no floor; a static hit
// time, a fusion channel and a timed signet unscaled and uncut at any speed.
func TestCastTimes(t *testing.T) {
	const skillID = int32(9302)
	tests := []struct {
		name           string
		skill          datapack.Skill
		castSpd, atkSp int32
		shot           bool
		hit, cool      time.Duration
	}{
		{"physical at attack speed 666", datapack.Skill{Type: "PDAM", HitTime: 3 * time.Second, CoolTime: 1 * time.Second}, 333, 666, false, 1500 * time.Millisecond, 500 * time.Millisecond},
		{"magic at cast speed 500 with a spiritshot", datapack.Skill{Type: "MDAM", Magic: true, HitTime: 3 * time.Second, CoolTime: time.Second}, 500, 300, true, 1398 * time.Millisecond, 466 * time.Millisecond},
		{"cool time has no floor", datapack.Skill{Type: "PDAM", HitTime: 2 * time.Second, CoolTime: 800 * time.Millisecond}, 333, 3330, false, 500 * time.Millisecond, 80 * time.Millisecond},
		{"a hit of 410 ms has no cool time", datapack.Skill{Type: "PDAM", HitTime: 410 * time.Millisecond, CoolTime: time.Second}, 333, 333, false, 410 * time.Millisecond, time.Second},
		{"a hit of 411 ms has", datapack.Skill{Type: "PDAM", HitTime: 411 * time.Millisecond, CoolTime: time.Second}, 333, 333, false, 411 * time.Millisecond, time.Second},
		{"static hit time stays at any speed", datapack.Skill{Type: "PDAM", HitTime: 2 * time.Second, CoolTime: time.Second, StaticHitTime: true}, 999, 999, true, 2 * time.Second, time.Second},
		{"static magic takes no spiritshot", datapack.Skill{Type: "MDAM", Magic: true, HitTime: 2 * time.Second, StaticHitTime: true}, 999, 999, true, 2 * time.Second, 0},
		{"static hit time under 500 ms is not floored", datapack.Skill{Type: "PDAM", HitTime: 450 * time.Millisecond, StaticHitTime: true}, 333, 333, false, 450 * time.Millisecond, 0},
		{"a fusion channel stays", datapack.Skill{Type: "FUSION", HitTime: 2 * time.Second, CoolTime: time.Second}, 999, 999, false, 2 * time.Second, time.Second},
		{"a timed signet stays", datapack.Skill{Type: "SIGNET_CASTTIME", Magic: true, HitTime: 3 * time.Second}, 999, 999, true, 3 * time.Second, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := guardBrain(t, false, 1, 0, Step{Skill: skillID})
			b.cfg.Travel.skills[datapack.SkillRef{ID: skillID, Level: 1}] = tc.skill
			b.world.Self.CastSpd, b.world.Self.PAtkSpd = tc.castSpd, tc.atkSp
			if tc.shot {
				carryBlessed(b)
			}
			if got := b.hitTime(skillID); got != tc.hit {
				t.Errorf("hit time %v, want %v", got, tc.hit)
			}
			if _, got := b.castTimes(tc.skill); got != tc.cool {
				t.Errorf("cool time %v, want %v", got, tc.cool)
			}
		})
	}
}

// TestCastCoolStaleSpeed checks that the hit time the packet carries gates the
// cool time, not the predicted one: a speed the bot knows stale and fast
// predicts a hit of 410 ms or less (225 ms, cool 500 ms), while the server planned a longer one and
// holds the cool time.
func TestCastCoolStaleSpeed(t *testing.T) {
	const skillID = int32(9302)
	b := guardBrain(t, false, 1, 0, Step{Skill: skillID})
	b.cfg.Travel.skills[datapack.SkillRef{ID: skillID, Level: 1}] = datapack.Skill{Type: "PDAM", HitTime: 450 * time.Millisecond, CoolTime: time.Second}
	b.world.Self.CastSpd, b.world.Self.PAtkSpd = 666, 666
	if got := b.hitTime(skillID); got > launchSplitMin {
		t.Fatalf("predicted hit %v, want 410 ms or less", got)
	}
	b.handleOne(t, selfCast(skillID, 450*time.Millisecond), t0)
	s := &b.world.Self
	if !s.Casting(at(450*time.Millisecond)) || s.Landing(at(450*time.Millisecond)) {
		t.Error("the cool time after the planned hit was not held")
	}
	if s.Casting(at(950 * time.Millisecond)) {
		t.Error("the bot kept casting past the cool time")
	}
}

// TestCastCoolEnd checks what a cast of the bot's own sets: casting through
// the hit time and the cool time while the landing, which the PvP guards time
// by, ends at the hit; and an Esc that stops the cast ends both.
func TestCastCoolEnd(t *testing.T) {
	const skillID = int32(9302)
	b := guardBrain(t, false, 1, 0, Step{Skill: skillID})
	b.cfg.Travel.skills[datapack.SkillRef{ID: skillID, Level: 1}] = datapack.Skill{Type: "PDAM", HitTime: 2 * time.Second, CoolTime: 3 * time.Second}
	b.world.Self.CastSpd, b.world.Self.PAtkSpd = 333, 333
	b.handleOne(t, selfCast(skillID, 2*time.Second), t0)
	s := &b.world.Self
	for _, tc := range []struct {
		at               time.Duration
		casting, landing bool
	}{
		{time.Second, true, true},
		{2*time.Second - time.Millisecond, true, true},
		{2 * time.Second, true, false},
		{5*time.Second - time.Millisecond, true, false},
		{5 * time.Second, false, false},
	} {
		if got := s.Casting(at(tc.at)); got != tc.casting {
			t.Errorf("Casting at %v = %v, want %v", tc.at, got, tc.casting)
		}
		if got := s.Landing(at(tc.at)); got != tc.landing {
			t.Errorf("Landing at %v = %v, want %v", tc.at, got, tc.landing)
		}
	}
	b.handleOne(t, MagicSkillCanceled{CasterID: selfID}, at(500*time.Millisecond))
	if s.Casting(at(time.Second)) || s.Landing(at(time.Second)) {
		t.Error("an Esc left the bot casting")
	}
}

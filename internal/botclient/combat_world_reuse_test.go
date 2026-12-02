package botclient

import (
	"testing"
	"time"
)

// TestOwnCastReuseFromCastStart checks the bot's own MagicSkillUse: the
// cast lasts its hit time, and the skill is ready again its reuse after the
// cast starts, not hit time plus reuse (server cast/controller.go
// chargeStart disables the skill at the cast's start; #975).
func TestOwnCastReuseFromCastStart(t *testing.T) {
	const skill = int32(1177)
	start := at(time.Second)
	for _, tt := range []struct {
		name           string
		after          time.Duration
		ready, casting bool
	}{
		{"cast start", 0, false, true},
		{"just before the hit time", 3999 * time.Millisecond, false, true},
		{"at the hit time", 4 * time.Second, false, false},
		{"just before the reuse", 5900 * time.Millisecond, false, false},
		{"at the reuse", 6 * time.Second, true, false},
		{"past the old hit time plus reuse", 10 * time.Second, true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := newTestWorld(t)
			w.Apply(SkillList{Skills: []KnownSkill{{ID: skill, Level: 1}}}, t0)
			w.Apply(MagicSkillUse{CasterID: selfID, TargetID: npcID, SkillID: skill, Level: 1, HitTime: 4 * time.Second, Reuse: 6 * time.Second}, start)
			now := start.Add(tt.after)
			if got := w.SkillReady(skill, now); got != tt.ready {
				t.Errorf("SkillReady at +%v = %v, want %v", tt.after, got, tt.ready)
			}
			if got := w.Self.Casting(now); got != tt.casting {
				t.Errorf("Casting at +%v = %v, want %v", tt.after, got, tt.casting)
			}
		})
	}
}

package botclient

import (
	"testing"
	"time"
)

// TestBrainGearWaitsSwingAndCast pins #911: the bot's own swing or cast in
// flight holds the gear errand until it ends. The server defers a UseItem
// asked during either as the next intention (use_item_intention.go
// tryToUseItem), and the bot's next click replaces it there
// (live_player.go clearNextIntentionLocked), so the piece was never worn
// and the errand refused it for good. A swing starts before the hit that
// sends AutoAttackStart, so the combat stance alone does not cover it: the
// live run saw the bot use the Saber in that gap after a walk to its target.
func TestBrainGearWaitsSwingAndCast(t *testing.T) {
	start := at(time.Second)
	tests := []struct {
		name string
		ev   Event
		// end is how long after start the swing or cast lasts.
		end time.Duration
	}{
		{
			name: "swing",
			ev:   Attack{AttackerID: selfID, Hits: []AttackHit{{TargetID: npcID}}},
			end:  swingTime(0),
		},
		{
			name: "cast",
			ev:   MagicSkillUse{CasterID: selfID, TargetID: npcID, SkillID: 3, Level: 1, HitTime: 1080 * time.Millisecond, Reuse: 13 * time.Second},
			end:  1080 * time.Millisecond,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newGearBrain(t, 0, wornSword, newSword)
			b.world.Apply(tt.ev, start)
			if b.world.Self.InCombat {
				t.Fatal("in combat before the hit")
			}
			for _, d := range []time.Duration{0, tt.end / 2, tt.end - time.Millisecond} {
				if a, ok := b.ruleGear(start.Add(d)); ok {
					t.Fatalf("%v into the %s: ruleGear = %+v, want no match", d, tt.name, a)
				}
			}
			if a, ok := b.ruleGear(start.Add(tt.end)); !ok || a.kind != actUseItem || a.object != newSword.ObjectID {
				t.Fatalf("after the %s: ruleGear = %+v, %v, want the long sword", tt.name, a, ok)
			}
		})
	}
}

package botclient

import (
	"testing"
	"time"
)

// TestBrainGearWaitsPosture pins #918: the bot's own sit-down or stand-up
// holds the gear errand until the server's 2.5 s transition ends
// (player/character_state.go sitStandDelay). The server defers a UseItem
// asked during it as the next intention (use_item_intention.go
// tryToUseItem, item_skill_cast.go inPostureTransition), and the bot's next
// click, the farm attack after "rest" stands it up, replaces it there
// (live_player.go deferAction, clearNextIntentionLocked), so the piece was
// never worn and the errand refused it for good. ChangeWaitType starts the
// transition; no packet ends it.
func TestBrainGearWaitsPosture(t *testing.T) {
	start := at(time.Second)
	for _, typ := range []WaitType{WaitStanding, WaitSitting} {
		b := newGearBrain(t, 0, wornSword, newSword)
		b.world.Apply(ChangeWaitType{ObjectID: selfID, Type: typ}, start)
		for _, d := range []time.Duration{0, postureTransition / 2, postureTransition - time.Millisecond} {
			if a, ok := b.ruleGear(start.Add(d)); ok {
				t.Fatalf("wait type %d, %v into the transition: ruleGear = %+v, want no match", typ, d, a)
			}
		}
		if a, ok := b.ruleGear(start.Add(postureTransition)); !ok || a.kind != actUseItem || a.object != newSword.ObjectID {
			t.Fatalf("wait type %d, after the transition: ruleGear = %+v, %v, want the long sword", typ, a, ok)
		}
	}
}

// TestWorldPostureTransition: only the bot's own sit or stand starts its
// transition; another player's, or a fake death, does not.
func TestWorldPostureTransition(t *testing.T) {
	now := at(time.Second)
	tests := []struct {
		name string
		ev   ChangeWaitType
		want bool
	}{
		{name: "own stand-up", ev: ChangeWaitType{ObjectID: selfID, Type: WaitStanding}, want: true},
		{name: "own sit-down", ev: ChangeWaitType{ObjectID: selfID, Type: WaitSitting}, want: true},
		{name: "own fake death", ev: ChangeWaitType{ObjectID: selfID, Type: WaitFakeDeathStart}},
		{name: "another's stand-up", ev: ChangeWaitType{ObjectID: npcID, Type: WaitStanding}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newGearBrain(t, 0, wornSword, newSword)
			b.world.Apply(tt.ev, now)
			if got := b.world.Self.InTransition(now); got != tt.want {
				t.Errorf("InTransition = %v, want %v", got, tt.want)
			}
			if b.world.Self.InTransition(now.Add(postureTransition)) {
				t.Error("InTransition after the transition, want false")
			}
		})
	}
}

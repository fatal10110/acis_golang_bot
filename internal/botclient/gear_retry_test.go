package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestBrainGearRetry pins #928: the first silent gearTimeout of a template
// uses it once more after the bot's swing, cast or posture transition ends,
// and only the second refuses it. The server defers a UseItem that reaches
// it during a swing it started before its Attack reached the bot
// (targeting.go startLiveAutoAttack, use_item_intention.go tryToUseItem),
// and the bot's next click replaces it (live_player.go
// clearNextIntentionLocked). The retry is one extra UseItem per template
// per session.
func TestBrainGearRetry(t *testing.T) {
	use := func(name string, d time.Duration, obj int32, ev ...Event) trainerStep {
		return trainerStep{name: name, at: d, events: ev, wantRule: "gear", wantKind: actUseItem, wantPayload: botwire.EncodeUseItem(obj)}
	}
	modified := func(it Item) Event {
		return InventoryUpdate{Changes: []ItemChange{{State: ItemModified, Item: it}}}
	}
	sword := func(t *testing.T) *Brain { return newGearBrain(t, 0, wornSword, newSword) }
	worn := newSword
	worn.Equipped = true
	unworn := wornSword
	unworn.Equipped = false
	low, high := wornAt(208, magicRing, partLRFinger), wornAt(209, ringOfAnguish, partLRFinger)
	off := wornArtisan
	off.Equipped = false
	const t1 = time.Second + gearTimeout // the first timeout
	// held starts at the first timeout's last millisecond and lasts until
	// end: the retry waits for it, and its own wait starts then.
	held := func(name string, ev Event, end time.Duration) []trainerStep {
		start := t1 - time.Millisecond
		return []trainerStep{
			use("wear", time.Second, newSword.ObjectID),
			{name: name, at: start, events: []Event{ev}},
			{name: "timed out during the " + name, at: t1},
			{name: "still in the " + name, at: start + end - time.Millisecond},
			use("retry after the "+name, start+end, newSword.ObjectID),
			{name: "waiting again", at: start + end + gearTimeout - time.Millisecond},
			{name: "refused", at: start + end + gearTimeout},
		}
	}
	tests := []struct {
		name    string
		brain   func(t *testing.T) *Brain
		retried map[int32]bool // spent earlier in the session
		steps   []trainerStep
		tpl     int32 // the template timed out
		refused bool
	}{
		{
			name:  "worn after the retry",
			brain: sword,
			steps: []trainerStep{
				use("wear", time.Second, newSword.ObjectID),
				{name: "waiting", at: t1 - time.Millisecond},
				use("retry", t1, newSword.ObjectID),
				{name: "worn", at: t1 + time.Second, events: []Event{modified(unworn), modified(worn)}},
				{name: "done", at: time.Minute},
			},
			tpl: longSword,
		},
		{
			name:  "silent twice",
			brain: sword,
			steps: []trainerStep{
				use("wear", time.Second, newSword.ObjectID),
				use("retry", t1, newSword.ObjectID),
				{name: "waiting again", at: t1 + gearTimeout - time.Millisecond},
				{name: "refused", at: t1 + gearTimeout},
				{name: "not again", at: time.Minute},
			},
			tpl:     longSword,
			refused: true,
		},
		{
			name:    "swing holds the retry",
			brain:   sword,
			steps:   held("swing", Attack{AttackerID: selfID, Hits: []AttackHit{{TargetID: npcID}}}, swingTime(0)),
			tpl:     longSword,
			refused: true,
		},
		{
			name:    "cast holds the retry",
			brain:   sword,
			steps:   held("cast", MagicSkillUse{CasterID: selfID, TargetID: npcID, SkillID: 3, Level: 1, HitTime: 1080 * time.Millisecond, Reuse: 13 * time.Second}, 1080*time.Millisecond),
			tpl:     longSword,
			refused: true,
		},
		{
			name:    "stand-up holds the retry",
			brain:   sword,
			steps:   held("stand-up", ChangeWaitType{ObjectID: selfID, Type: WaitStanding}, postureTransition),
			tpl:     longSword,
			refused: true,
		},
		{
			name: "pair take-off retried",
			brain: func(t *testing.T) *Brain {
				return newSlotsBrain(t, classMysticHuman, high, low, carried(210, ringOfKnowledge, partLRFinger))
			},
			steps: []trainerStep{
				use("take off", time.Second, low.ObjectID),
				use("retry", t1, low.ObjectID),
				use("wear in the freed side", t1+time.Second, 210, modified(carried(208, magicRing, partLRFinger))),
			},
			tpl: ringOfKnowledge,
		},
		{
			name:  "grade-penalty take-off retried",
			brain: func(t *testing.T) *Brain { return newPenaltyBrain(t, 0, true, wornArtisan, spareSword) },
			steps: []trainerStep{
				use("take off", time.Second, wornArtisan.ObjectID),
				use("retry", t1, wornArtisan.ObjectID),
				use("wear the short sword", t1+time.Second, spareSword.ObjectID, modified(off)),
			},
			tpl: artisansSword,
		},
		{
			name:    "retry spent earlier in the session",
			brain:   sword,
			retried: map[int32]bool{longSword: true},
			steps: []trainerStep{
				use("wear", time.Second, newSword.ObjectID),
				{name: "refused", at: t1},
				{name: "not again", at: time.Minute},
			},
			tpl:     longSword,
			refused: true,
		},
		{
			name:    "another template's retry spent",
			brain:   sword,
			retried: map[int32]bool{falchion: true},
			steps: []trainerStep{
				use("wear", time.Second, newSword.ObjectID),
				use("retry", t1, newSword.ObjectID),
			},
			tpl: longSword,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := tt.brain(t)
			b.gear.retried = tt.retried
			runTrainerSteps(t, b, tt.steps)
			if !b.gear.retried[tt.tpl] {
				t.Errorf("retried = %v, want template %d", b.gear.retried, tt.tpl)
			}
			if b.gear.refused[tt.tpl] != tt.refused || len(b.gear.refused) > 1 {
				t.Errorf("refused = %v, want template %d refused %v and no other", b.gear.refused, tt.tpl, tt.refused)
			}
		})
	}
}

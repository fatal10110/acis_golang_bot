package combat

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestCastRefusal: a refusal message ends the cast in flight at once and holds
// its skill for castRefusedHold; only the five messages count, and only while a
// cast is in flight.
func TestCastRefusal(t *testing.T) {
	for _, tt := range []struct {
		name    string
		msg     int32
		refuses bool
	}{
		{"HP", msgNotEnoughHP, true},
		{"MP", msgNotEnoughMP, true},
		{"target", msgInvalidTarget, true},
		{"cannot be used", msgCannotBeUsed, true},
		{"cannot see", msgCantSeeTarget, true},
		{"unrelated", 212, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := fought(t, Hooks{}, windStrike)
			now := at(time.Second)
			if r.c.RefusesCast(tt.msg, now) {
				t.Fatal("a refusal with no cast in flight")
			}
			r.send(castAction(windStrike, mobID, false, false), now)
			if got := r.c.RefusesCast(tt.msg, now.Add(100*time.Millisecond)); got != tt.refuses {
				t.Fatalf("RefusesCast = %v, want %v", got, tt.refuses)
			}
			if !tt.refuses {
				return
			}
			at1 := now.Add(200 * time.Millisecond)
			r.c.CastRefused(tt.msg, at1)
			if r.c.CastPending(at1) {
				t.Error("the cast is still in flight after its refusal")
			}
			if r.w.SkillReady(windStrike, at1.Add(castRefusedHold-time.Millisecond)) || !r.w.SkillReady(windStrike, at1.Add(castRefusedHold)) {
				t.Error("the skill is not held for exactly castRefusedHold")
			}
			if (r.c.unseen.id != 0) != (tt.msg == msgCantSeeTarget) {
				t.Errorf("unseen = %+v after %d", r.c.unseen, tt.msg)
			}
		})
	}
	t.Run("a refusal with no cast in flight changes nothing", func(t *testing.T) {
		r := fought(t, Hooks{}, windStrike)
		r.c.CastRefused(msgNotEnoughMP, at(time.Second))
		if !r.w.SkillReady(windStrike, at(time.Second)) {
			t.Error("a skill held with no cast in flight")
		}
	})
}

// TestChargesRefused: a cast refused with 113 corrects the charges its step
// gates on.
func TestChargesRefused(t *testing.T) {
	const charged = int32(1005)
	r := fought(t, Hooks{}, charged)
	r.build = kitWith(botclient.ClassKit{Rotation: []botclient.Step{{Skill: charged, Target: botclient.TargetEnemy, Charges: 3}}})
	r.w.Self.Charges = 5
	now := at(time.Second)
	r.send(castAction(charged, mobID, false, false), now)
	r.c.CastRefused(msgCannotBeUsed, now)
	if r.w.Self.Charges != 2 {
		t.Errorf("charges = %d, want 2 (under the step's 3)", r.w.Self.Charges)
	}
}

// TestUsedAt: a UseItem sent is recorded for the potions' reuse.
func TestUsedAt(t *testing.T) {
	r := newRig(t, nil, Point{}, nil, nil, Hooks{})
	if _, ok := r.c.UsedAt(1061); ok {
		t.Error("an item used before any was sent")
	}
	var a botclient.Action
	a.SetKind(botclient.ActUseItem)
	a.SetItem(1061)
	r.c.ItemSent(a, at(time.Second))
	if got, ok := r.c.UsedAt(1061); !ok || !got.Equal(at(time.Second)) {
		t.Errorf("UsedAt = %v %v, want the send time", got, ok)
	}
}

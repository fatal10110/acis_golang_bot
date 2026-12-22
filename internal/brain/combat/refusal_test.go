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
// gates on: a Charges step to under its count, a ChargeToMax step to the
// skill's maximum, which the travel map knows by the skill and its level.
func TestChargesRefused(t *testing.T) {
	const unmapped = int32(1099)
	for _, tt := range []struct {
		name    string
		skill   int32
		step    botclient.Step
		charges int32
		want    int32
	}{
		{"a Charges step: under its count", chargedSkill, botclient.Step{Target: botclient.TargetEnemy, Charges: 3}, 5, 2},
		{"a ChargeToMax step: the skill's maximum", chargedSkill, botclient.Step{Target: botclient.TargetEnemy, ChargeToMax: true}, 2, 7},
		{"a ChargeToMax step of a skill the map lacks: left as is", unmapped, botclient.Step{Target: botclient.TargetEnemy, ChargeToMax: true}, 2, 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := fought(t, Hooks{}, tt.skill)
			tt.step.Skill = tt.skill
			r.build = kitWith(botclient.ClassKit{Rotation: []botclient.Step{tt.step}})
			r.w.Self.Charges = tt.charges
			now := at(time.Second)
			r.send(castAction(tt.skill, mobID, false, false), now)
			r.c.CastRefused(msgCannotBeUsed, now)
			if r.w.Self.Charges != tt.want {
				t.Errorf("charges = %d, want %d", r.w.Self.Charges, tt.want)
			}
		})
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

package botclient

import "testing"

// While the bot plans a grade ahead (gearGrade), the gear model wears that
// grade's gear without the grade penalty it would pay now: a D weapon
// below Expertise D costs 20 accuracy today and nothing in the plan.
func TestGearModelGradeAhead(t *testing.T) {
	b := shippedBrain(t, 1, 19, RoleDamage, false, 0)
	m := b.cfg.Travel
	var weapon int32
	for id, g := range m.gear {
		if g.grade == 1 && g.part == partRHand && (weapon == 0 || id < weapon) {
			weapon = id
		}
	}
	if weapon == 0 {
		t.Fatal("no D one-handed weapon")
	}
	var w worn
	w[slotWeapon] = Item{ObjectID: 220, TemplateID: weapon, Count: 1, Equipped: true, BodySlot: partRHand}
	accuracy := func() float64 {
		t.Helper()
		v := b.valuer()
		if v == nil {
			t.Fatal("no gear model")
		}
		return v.profile(m, &w, true, v.build.Dyes).Accuracy
	}
	now := accuracy()
	b.gear.ahead = true
	ahead := accuracy()
	b.gear.ahead = false
	if ahead != now+20 {
		t.Errorf("accuracy with D weapon %d = %v ahead, %v now; want 20 more ahead", weapon, ahead, now)
	}
	if again := accuracy(); again != now {
		t.Errorf("accuracy after the plan = %v, want %v", again, now)
	}
}

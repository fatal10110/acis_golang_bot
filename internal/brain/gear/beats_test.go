package gear

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestBeats holds what a carried piece must be to beat what the bot wears: of the worn
// piece's armor kind, of a grade it wears, not refused, and of a higher score. The model
// scores a fighter's armor by what its P. Def does against the reference monster.
func TestBeats(t *testing.T) {
	worn := []botclient.Item{wear(301, lightTop), wear(302, lightBottom)}
	tests := []struct {
		name   string
		carry  int32
		mod    func(r *rig)
		beats  bool
		wears  bool
		wantID int32
	}{
		{"a higher P. Def of the kind", strongTop, nil, true, true, strongTop},
		{"a lower P. Def", weakTop, nil, false, false, weakTop},
		{"another kind", heavyTop, nil, false, false, heavyTop},
		{"refused", strongTop, func(r *rig) { r.g.Refuse(strongTop) }, false, false, strongTop},
		// Beats ignores GearPolicy.Equip; what the errand wears (Upgrade) does not.
		{"equip off", strongTop, func(r *rig) { r.p.Gear.Equip = false }, true, false, strongTop},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighter, fighterClass, append(worn, carry(311, tt.carry))...)
			if tt.mod != nil {
				tt.mod(r)
			}
			w := r.g.Worn()
			it := r.w.Inventory.Items[311]
			if got := r.g.Beats(tt.wantID); got != tt.beats {
				t.Errorf("Beats = %v, want %v", got, tt.beats)
			}
			if got := r.g.Upgrade(it, &w); got != tt.wears {
				t.Errorf("Upgrade = %v, want %v", got, tt.wears)
			}
			if got := r.g.WearsNext(it); got != tt.wears {
				t.Errorf("WearsNext = %v, want %v", got, tt.wears)
			}
			if got := r.g.WearsKept(it); got != tt.wears {
				t.Errorf("WearsKept = %v, want %v", got, tt.wears)
			}
		})
	}
}

// TestBeatsWithoutTheModel holds the StatWeights score to answer where the model cannot
// value gear: no class template, so the P. Def alone decides.
func TestBeatsWithoutTheModel(t *testing.T) {
	r := newRig(t, 99, fighterClass, wear(301, lightTop), wear(302, lightBottom), carry(311, strongTop), carry(312, weakTop))
	if r.g.valuer() != nil {
		t.Fatal("a class with no template has a model")
	}
	if !r.g.Beats(strongTop) || r.g.Beats(weakTop) {
		t.Errorf("Beats(strong) = %v, Beats(weak) = %v, want true, false", r.g.Beats(strongTop), r.g.Beats(weakTop))
	}
}

// TestWeaponGrade holds the grade a weapon needs: a grade D weapon waits for the
// Expertise skill, and the weapon next is the best that beats the wielded one.
func TestWeaponGrade(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, swordA), carry(311, swordB), carry(312, swordD), carry(313, swordC))
	if got := r.g.NextWeapon(); got.TemplateID != swordB {
		t.Errorf("NextWeapon = %d, want the grade-free %d", got.TemplateID, swordB)
	}
	r.know(botclient.ExpertiseSkill, 1)
	if got := r.g.NextWeapon(); got.TemplateID != swordD {
		t.Errorf("NextWeapon with Expertise D = %d, want %d", got.TemplateID, swordD)
	}
	if r.g.Grade() != 1 {
		t.Errorf("Grade = %d, want 1", r.g.Grade())
	}
	r.p.Gear.MaxGrade = 0
	if r.g.Grade() != 0 || r.g.NextWeapon().TemplateID != swordB {
		t.Errorf("MaxGrade 0: Grade = %d, NextWeapon = %d", r.g.Grade(), r.g.NextWeapon().TemplateID)
	}
}

// TestBeatsWorn holds the ground fit: a piece on the ground beats what the bot wears
// only while its jewelry slot is not filled by the bag already.
func TestBeatsWorn(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, lightTop), wear(302, lightBottom))
	if !r.g.BeatsWorn(strongTop) || r.g.BeatsWorn(weakTop) {
		t.Errorf("BeatsWorn(strong) = %v, BeatsWorn(weak) = %v, want true, false", r.g.BeatsWorn(strongTop), r.g.BeatsWorn(weakTop))
	}
	if r.g.BeatsWorn(0) {
		t.Error("BeatsWorn of no template")
	}
}

// TestJewelryCap holds the cap of the pieces a slot takes: bagFills counts the upgrades
// the bag carries, and the spare ones are what past the cap sells.
func TestJewelryCap(t *testing.T) {
	for s, want := range map[gearSlot]int{slotNeck: 1, slotEar: 2, slotFinger: 2, slotBody: 0, slotWeapon: 0} {
		if got := jewelryCap(s); got != want {
			t.Errorf("jewelryCap(%d) = %d, want %d", s, got, want)
		}
	}
	r := newRig(t, fighter, fighterClass)
	w := r.g.Worn()
	if r.g.bagFills(lightTop, &w) || r.g.bagFills(0, &w) {
		t.Error("an armor piece or an unknown template fills a jewelry slot")
	}
	if got := r.g.spareJewelry(&w); got != nil {
		t.Errorf("spareJewelry of nothing = %v", got)
	}
}

// TestKeptWeapon holds the permanent weapon a worn shadow weapon replaced: the best
// carried weapon the bot would wear in an empty weapon slot; the zero Item for none.
func TestKeptWeapon(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, swordA), carry(311, swordB))
	w := r.g.Worn()
	if got := r.g.KeptWeapon(&w); got.ObjectID != 311 {
		t.Errorf("KeptWeapon = %d, want object 311", got.ObjectID)
	}
	r = newRig(t, fighter, fighterClass, wear(301, swordA))
	w = r.g.Worn()
	if got := r.g.KeptWeapon(&w); got.ObjectID != 0 {
		t.Errorf("KeptWeapon with none carried = %d", got.ObjectID)
	}
}

// TestFallsBack holds the weapon kept to switch back to: with no shadow weapon worn and
// no shots the wielded weapon relies on, none is kept.
func TestFallsBack(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, swordA), carry(311, swordB))
	if r.g.FallsBack(r.w.Inventory.Items[311]) {
		t.Error("a weapon falls back with no shot source to run out")
	}
}

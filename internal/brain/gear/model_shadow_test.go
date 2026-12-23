package gear

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// TestShadowWeaponValued holds the model's build to a shadow weapon worn (a mana
// Duration, kept out of the gear index): it is valued as the sword it is, above a weaker
// permanent sword (P. Atk 80 against 60) and the bare hands, not as bare hands.
func TestShadowWeaponValued(t *testing.T) {
	r := newRig(t, fighter, fighterClass, wear(301, lightTop), wear(302, lightBottom), carry(303, swordB))
	m, v := r.cfg.Travel, r.g.valuer()
	if v == nil {
		t.Fatal("no model")
	}
	w := r.g.Worn()
	value := func(id int32) float64 {
		gi, ok := m.Gear()[id]
		if !ok {
			gi, ok = m.ShadowWeapons()[id]
		}
		if !ok {
			t.Fatalf("template %d is no weapon the class wields", id)
		}
		with := wearing(&w, botclient.Item{ObjectID: 400, TemplateID: id, Count: 1, Equipped: true}, &gi)
		return v.value(m, v.dressed(&with, true, charmodel.NoShot))
	}
	bare := v.value(m, v.dressed(&w, true, charmodel.NoShot))
	permanent, shadow := value(swordB), value(shadowSword)
	if !(permanent > bare) || !(shadow > permanent) {
		t.Errorf("value of bare hands %v, of the sword 60 %v, of the shadow sword 80 %v: want them in that order", bare, permanent, shadow)
	}
}

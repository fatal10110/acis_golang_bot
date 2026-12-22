package botclient

import (
	"testing"
	"time"
)

// TestWeaponAccessors holds the accessors to the fields indexWeapons fills, read
// through the value of TravelMap.Weapons.
func TestWeaponAccessors(t *testing.T) {
	m := &TravelMap{weapons: map[int32]weapon{
		7: {grade: 3, soulshots: 2, spiritshots: 1, atkSpd: 330, swing: SwingBow, reuse: 1500 * time.Millisecond},
	}}
	got, ok := m.Weapons()[7]
	if !ok {
		t.Fatal("no weapon 7")
	}
	if got.Grade() != 3 || got.Soulshots() != 2 || got.Spiritshots() != 1 || got.AtkSpd() != 330 ||
		got.Swing() != SwingBow || got.Reuse() != 1500*time.Millisecond {
		t.Errorf("accessors read %d %d %d %d %v %v", got.Grade(), got.Soulshots(), got.Spiritshots(), got.AtkSpd(), got.Swing(), got.Reuse())
	}
}

package botclient

import "time"

// What the new brain's shots package takes from kept code that stays
// unexported here (docs/new-brain.md section 6): what a weapon template
// charges. The type stays unexported, as the use meter's hand-off asks; a
// caller reads a value of TravelMap.Weapons through these accessors and keeps
// its own copy. Accessors, no logic.

// Grade returns the crystal grade of the weapon template: the grade of the
// shots it charges.
func (w weapon) Grade() int32 { return w.grade }

// Soulshots returns how many soulshots an attack of the weapon spends, 0 for
// none.
func (w weapon) Soulshots() int { return w.soulshots }

// Spiritshots returns how many spiritshots a cast with the weapon spends, 0
// for none.
func (w weapon) Spiritshots() int { return w.spiritshots }

// AtkSpd returns the template's attack speed, 0 for none.
func (w weapon) AtkSpd() int { return w.atkSpd }

// Swing returns how the weapon swings.
func (w weapon) Swing() SwingKind { return w.swing }

// Reuse returns what a bow waits after each shot, 0 for any other weapon.
func (w weapon) Reuse() time.Duration { return w.reuse }

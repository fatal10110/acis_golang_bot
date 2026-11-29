package botwire

import "testing"

// A UserInfo sent in water carries the swim speed over the land base of the
// run mode as its multiplier (acis_golang character_attack.go
// MovementSpeedMultiplier); wetSpeeds reads the effective speeds back from
// it. The human mystic's bases are 120 run, 78 walk, 50 swim
// (humanMystic.xml): on the home run its land reading showed run speed 50
// (#809).
func TestWetSpeeds(t *testing.T) {
	mystic := Speeds{Run: 120, Walk: 78, Swim: 50}
	for _, tt := range []struct {
		name    string
		base    Speeds
		mult    float32
		running bool
		want    Speeds
	}{
		{"running, no malus", mystic, float32(50) / float32(120), true, mystic},
		{"walking, no malus", mystic, float32(50) / float32(78), false, mystic},
		{"running, half speed", mystic, float32(25) / float32(120), true, Speeds{Run: 60, Walk: 39, Swim: 25}},
		{"running, a speed buff", mystic, float32(65) / float32(120), true, Speeds{Run: 156, Walk: 101, Swim: 65}},
		{"no swim base", Speeds{Run: 120, Walk: 78}, 1, true, Speeds{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := wetSpeeds(tt.base, float64(tt.mult), tt.running); got != tt.want {
				t.Fatalf("wetSpeeds = %+v, want %+v", got, tt.want)
			}
		})
	}
}

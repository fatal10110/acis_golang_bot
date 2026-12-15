package charmodel

import (
	"testing"
	"time"
)

// TestCastTime checks how long a cast keeps its caster: the hit time and,
// after a scaled hit over 410 ms, the cool time, both scaled by the speed
// (cast/controller.go buildPlan); the reuse runs from the start of the
// cast.
func TestCastTime(t *testing.T) {
	ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
	p := Profile{PAtkSpd: 333, MAtkSpd: 333}
	fast := Profile{PAtkSpd: 666, MAtkSpd: 666}
	tests := []struct {
		name         string
		p            Profile
		a            Attack
		cast, period time.Duration
	}{
		{
			name: "Power Strike", p: p,
			a:    Attack{Power: 1, HitTime: ms(1080), CoolTime: ms(720), Reuse: ms(13000)},
			cast: ms(1800), period: ms(13000),
		},
		{
			name: "speed scales the cool time", p: fast,
			a:    Attack{Power: 1, HitTime: ms(1080), CoolTime: ms(720), Reuse: ms(2000)},
			cast: ms(900), period: ms(1000),
		},
		{
			name: "a cool time outlasts the reuse", p: p,
			a:    Attack{Power: 1, HitTime: ms(1620), CoolTime: ms(1080), Reuse: ms(2000)},
			cast: ms(2700), period: ms(2700),
		},
		{
			name: "a spiritshot cuts both", p: p,
			a:    Attack{Magic: true, Power: 1, HitTime: ms(4000), CoolTime: ms(1000), Shot: Soulshot},
			cast: ms(3500), period: ms(3500),
		},
		{
			name: "a hit at 410 ms has no cool time", p: p,
			a:    Attack{Power: 1, HitTime: ms(410), CoolTime: ms(720)},
			cast: ms(410), period: ms(410),
		},
		{
			name: "a hit over 410 ms has one", p: p,
			a:    Attack{Power: 1, HitTime: ms(411), CoolTime: ms(720)},
			cast: ms(1131), period: ms(1131),
		},
	}
	for _, tt := range tests {
		if got := castTime(tt.p, tt.a); got != tt.cast {
			t.Errorf("%s: castTime = %v, want %v", tt.name, got, tt.cast)
		}
		if got := castPeriod(tt.p, tt.a); got != tt.period {
			t.Errorf("%s: castPeriod = %v, want %v", tt.name, got, tt.period)
		}
	}
}

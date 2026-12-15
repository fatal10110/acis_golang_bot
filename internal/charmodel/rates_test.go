package charmodel

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestBackstabLandRate checks Backstab (skill 30) lands 30 per mille from
// the front whatever the caster (formulas.BlowLandRate), and no other blow
// does.
func TestBackstabLandRate(t *testing.T) {
	p := Profile{DEX: 35, BlowRate: 1.6}
	blow := func(id int32) Attack {
		return Attack{Blow: true, LandRate: 300}.Timed(datapack.Skill{ID: id, Type: "BLOW"})
	}
	if got := BlowLandRate(p, blow(30)); got != 30 {
		t.Errorf("Backstab lands %v per mille, want 30", got)
	}
	if got := BlowLandRate(p, blow(263)); got != 800 {
		t.Errorf("Deadly Blow lands %v per mille, want 800", got)
	}
}

// TestRateStats checks a build's pReuse, mReuse and blowRate functions
// scale its reuses and blows, and a static reuse none.
func TestRateStats(t *testing.T) {
	mul := func(stat string, v float64) datapack.StatFunc {
		return datapack.StatFunc{Op: "mul", Stat: stat, Value: v}
	}
	class := datapack.Class{STR: 40, CON: 30, DEX: 30, INT: 20, WIT: 20, MEN: 20}
	plain := Model(Build{Class: class, Level: 20})
	if plain.ReuseRate != 0 || plain.MagicReuseRate != 0 || plain.BlowRate != 0 {
		t.Errorf("unmodified rates %v %v %v, want 0", plain.ReuseRate, plain.MagicReuseRate, plain.BlowRate)
	}
	funcs := []datapack.StatFunc{mul("pReuse", 0.7), mul("mReuse", 0.8), mul("blowRate", 1.2)}
	rated := Model(Build{Class: class, Level: 20, Funcs: funcs})
	// Reuses long past the cast time, so the period is the reuse.
	physical := Attack{Power: 1, Reuse: time.Minute}
	magic := Attack{Magic: true, Power: 1, Reuse: time.Minute}
	static := Attack{Power: 1, Reuse: time.Minute, StaticReuse: true}
	for _, tt := range []struct {
		name string
		a    Attack
		mul  float64
	}{{"physical", physical, 0.7}, {"magic", magic, 0.8}, {"static", static, 1}} {
		got := castPeriod(rated, tt.a).Seconds() / castPeriod(plain, tt.a).Seconds()
		if got < tt.mul-0.001 || got > tt.mul+0.001 {
			t.Errorf("%s: period scaled by %v, want %v", tt.name, got, tt.mul)
		}
	}
	blow := Attack{Blow: true, LandRate: 100}
	if got := BlowLandRate(rated, blow) / BlowLandRate(plain, blow); got < 1.199 || got > 1.201 {
		t.Errorf("blow rate scaled by %v, want 1.2", got)
	}
	reported := WithUnreported(Profile{PAtk: 7}, Build{Class: class, Level: 20, Funcs: funcs})
	if reported.PAtk != 7 || reported.ReuseRate != 0.7 || reported.MagicReuseRate != 0.8 || reported.BlowRate != 1.2 {
		t.Errorf("WithUnreported = %+v", reported)
	}
	for name, want := range map[string]bool{"pReuse": true, "mReuse": true, "blowRate": true, "pAtk": false} {
		if got := Unreported(name); got != want {
			t.Errorf("Unreported(%q) = %v, want %v", name, got, want)
		}
	}
}

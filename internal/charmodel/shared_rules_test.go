package charmodel

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/skill/formulas"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSharedTiming checks the cuts to whole milliseconds the server makes in
// a swing and a reuse (formulas.SwingTiming, formulas.SkillReuse), by hand.
func TestSharedTiming(t *testing.T) {
	// 500000/333 = 1501 ms: a single swing is 2 x 750, a dual one 3 x 375.
	single := Profile{PAtkSpd: 333}
	dual := Profile{PAtkSpd: 333, Dual: true}
	// A reuse of 1001 ms at cast speed 500: 1001 x 0.666 = 666.666, cut to
	// 666; the speed counts in whole points, so 499.6 reads as 500.
	nuke := Attack{Magic: true, HitTime: 400 * time.Millisecond, Reuse: 1001 * time.Millisecond}
	for _, tt := range []struct {
		name      string
		got, want time.Duration
	}{
		{"single swing", swingInterval(single), 1500 * time.Millisecond},
		{"dual swing", swingInterval(dual), 1125 * time.Millisecond},
		{"reuse", castPeriod(Profile{MAtkSpd: 500}, nuke), 666 * time.Millisecond},
		{"reuse at a calibrated speed", castPeriod(Profile{MAtkSpd: 499.6}, nuke), 666 * time.Millisecond},
	} {
		if tt.got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, tt.got, tt.want)
		}
	}
}

// TestSharedLandingTerms checks the bot feeds the shared landing terms the
// right side of the fight: the target's level and M.Def, the caster's M.Atk.
func TestSharedLandingTerms(t *testing.T) {
	caster := Fighter{Profile: Profile{MAtk: 100}, Level: 40, Shot: BlessedSpiritshot}
	target := Fighter{Profile: Profile{MDef: 200}, Level: 50, CON: 40, MEN: 40}
	// matk: sqrt(100 x 4) / 200 x 11 = 1.1; level: 40 + 2 - 50 = -8, so
	// 1 - 8 x 0.01 = 0.92.
	s := datapack.Skill{Type: "PARALYZE", Magic: true, Power: 50, LevelDepend: 2}
	want := 50 * statModifier(target, "PARALYZE", true) * 1.1 * 0.92
	if got := LandRate(s, caster, target); got < want-1e-9 || got > want+1e-9 {
		t.Errorf("LandRate = %v, want %v", got, want)
	}
}

// TestVulnerabilityStats checks every vulnerability stat the server resists a
// landing with is one a Fighter carries: a name Mul never holds reads as 1.
func TestVulnerabilityStats(t *testing.T) {
	for _, typ := range []string{
		"BLEED", "POISON", "STUN", "PARALYZE", "ROOT", "SLEEP", "MUTE", "FEAR", "BETRAY",
		"AGGDEBUFF", "AGGREDUCE_CHAR", "ERASE", "CONFUSION", "DEBUFF", "WEAKNESS", "CANCEL",
	} {
		st, ok := formulas.SkillVulnerabilityStat(typ)
		if !ok || !slices.Contains(mulStats, st.Name()) {
			t.Errorf("%s: vulnerability stat %v (ok %v) is not in mulStats", typ, st.Name(), ok)
		}
		f := Fighter{Mul: map[string]float64{st.Name(): 0.5}}
		if got := vulnerability(f, typ); got != 0.5 {
			t.Errorf("%s: vulnerability = %v, want 0.5", typ, got)
		}
	}
}

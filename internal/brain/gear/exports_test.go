package gear

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestDyeGain holds what the dyes' draw reads: the gain of a symbol raising a stat the fighter
// pays for is positive and one lowering it negative, the model's dyes are the symbols worn, and
// a bot the model cannot value answers false.
func TestDyeGain(t *testing.T) {
	const wornSymbol = int32(7)
	dp := datapackOf()
	dp.Hennas = map[int32]datapack.Henna{wornSymbol: {SymbolID: int(wornSymbol), STR: 2, CON: -1}}
	r := newRigDP(t, dp, fighter, fighterClass, wear(1, lightTop), wear(2, swordB), adena(1000))
	up, down := datapack.Henna{STR: 3}, datapack.Henna{STR: -3}
	if gain, ok := r.g.DyeGain(charmodel.Attrs{}, up); !ok || gain <= 0 {
		t.Errorf("DyeGain of +3 STR = %v %v, want a positive gain", gain, ok)
	}
	if gain, ok := r.g.DyeGain(charmodel.Attrs{}, down); !ok || gain >= 0 {
		t.Errorf("DyeGain of -3 STR = %v %v, want a negative gain", gain, ok)
	}
	if got, ok := r.g.ModelDyes(); !ok || got != (charmodel.Attrs{}) {
		t.Errorf("ModelDyes with no symbol worn = %+v %v, want none, valued", got, ok)
	}
	r.w.Symbols.Worn = []botclient.WornSymbol{{SymbolID: wornSymbol, Active: 1}}
	r.rebuild()
	if got, ok := r.g.ModelDyes(); !ok || got.STR != 2 || got.CON != -1 {
		t.Errorf("ModelDyes with the symbol worn = %+v %v, want its +2 STR and -1 CON", got, ok)
	}

	r.cfg.Travel = nil
	r.rebuild()
	if _, ok := r.g.DyeGain(charmodel.Attrs{}, up); ok {
		t.Error("DyeGain valued a bot with no travel map")
	}
	if _, ok := r.g.ModelDyes(); ok {
		t.Error("ModelDyes valued a bot with no travel map")
	}
}

// TestBeatsAs holds the weighing multisell uses for a shadow weapon: for a plain weapon it
// agrees with Beats, a stronger sword beating the worn one, a weaker one not.
func TestBeatsAs(t *testing.T) {
	for _, tt := range []struct {
		name       string
		worn, item int32
		want       bool
	}{{"a stronger sword", swordA, swordB, true}, {"a weaker sword", swordB, swordA, false}} {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t, fighter, fighterClass, wear(1, lightTop), wear(2, tt.worn), adena(1000))
			w := r.g.Worn()
			gi := r.cfg.Travel.Gear()[tt.item]
			if got, beats := r.g.BeatsAs(Item{TemplateID: tt.item}, gi, &w, true), r.g.Beats(tt.item); got != tt.want || beats != tt.want {
				t.Errorf("BeatsAs = %v, Beats = %v, want both %v", got, beats, tt.want)
			}
		})
	}
}

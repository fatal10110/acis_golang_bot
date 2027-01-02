package spots

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestNilSpots calls every exported method of a nil *Spots, which is the
// feature off (docs/new-brain.md section 1): none may panic, and each answers
// as a brain with no spot registry does. A method added later is called too:
// its arguments are zero values, a func argument returns zeros.
func TestNilSpots(t *testing.T) {
	var s *Spots
	v := reflect.ValueOf(s)
	for i := range v.NumMethod() {
		m := v.Type().Method(i)
		t.Run(m.Name, func(t *testing.T) {
			fn := v.Method(i)
			args := make([]reflect.Value, fn.Type().NumIn())
			for j := range args {
				in := fn.Type().In(j)
				if in.Kind() == reflect.Func {
					args[j] = reflect.MakeFunc(in, func([]reflect.Value) []reflect.Value {
						out := make([]reflect.Value, in.NumOut())
						for k := range out {
							out[k] = reflect.Zero(in.Out(k))
						}
						return out
					})
					continue
				}
				args[j] = reflect.Zero(in)
			}
			fn.Call(args)
		})
	}
	if v.NumMethod() == 0 {
		t.Fatal("no exported method")
	}
}

// TestNilSpotsAnswers holds the off answers: nothing farmed, nothing hunted,
// no point, no order.
func TestNilSpotsAnswers(t *testing.T) {
	var s *Spots
	if f := s.Farm(); f != (Farm{}) {
		t.Errorf("Farm = %+v", f)
	}
	if rich, low := s.EarnOrder([]Cand{{I: 1}}, t0); rich != nil || low != nil {
		t.Errorf("EarnOrder = %v %v", rich, low)
	}
	if s.HuntScrolls() != nil || s.HuntShortfall() != nil {
		t.Error("a nil Spots hunts scrolls or lacks materials")
	}
	if s.LowestFirst([]Cand{{I: 1}}) != nil || s.HuntWants(t0) != nil || s.HuntValues([]Cand{{I: 1}}, t0) != nil {
		t.Error("a feature that is off orders or hunts")
	}
	if ids, spoils := s.HuntTargets(t0); ids != nil || spoils {
		t.Errorf("HuntTargets = %v %v", ids, spoils)
	}
	if _, ok := s.SpotPoint(0, walk.NavPoint{}); ok {
		t.Error("a point for a feature that is off")
	}
	if s.StarterMode() || s.SpotOpen(nil, t0) || s.EarnFits(nil, t0) || s.StarterFits(nil, t0) {
		t.Error("a feature that is off starts or fits")
	}
	if _, _, _, ok := s.PackOdds(nil, t0); ok {
		t.Error("odds for a feature that is off")
	}
	if !s.PackFits(nil, t0) {
		t.Error("PackFits is false with nothing to judge by")
	}
	var bd Build
	bd.Kit.SpotMargin = 2
	if s.SpotMargin(&bd) != 2 || s.FitMargin(&bd, nil) != 0 {
		t.Error("the margin of a feature that is off is its row's / none")
	}
	if s.Spot(0) != nil {
		t.Error("a spot of a feature that is off")
	}
	if s.Hooks() != nil {
		t.Error("hooks to set on a feature that is off")
	}
	// The claim and the rule: no frame, nothing held, no reason, no point.
	if a, ok := s.Rule(t0); ok || a.Kind() != botclient.ActHold {
		t.Errorf("Rule = %v %v, want no match", a.Kind(), ok)
	}
	if s.Why() != "" || s.Stuck() || s.Fits(&datapack.Spot{}, t0) || s.FitsBand(&datapack.Spot{}, 1, 1, t0) {
		t.Error("a feature that is off has a reason, is stuck or fits")
	}
	if lo, hi, band := s.FitBand(); lo != 0 || hi != 0 || band {
		t.Errorf("FitBand = %d %d %v", lo, hi, band)
	}
	if s.SpotDest(0, t0) != (Point{}) {
		t.Error("a destination for a feature that is off")
	}
	// None of these may panic: the handlers of a feature that is off are absent
	// from the lists, but a feature above may still call them.
	s.Leave()
	s.Died(t0)
	s.Reweigh()
	s.Warped(facts.OwnWarp{})
	s.Dry()
	s.Earn(botclient.Die{}, t0)
	s.SetWalker(nil)
	s.SetCombat(nil)
}

// TestInactiveSpots holds a value built without what it judges by to the same
// answers: no panic and nothing fits.
func TestInactiveSpots(t *testing.T) {
	s := New(Deps{})
	if s.StarterMode() || s.Spot(0) != nil || s.Farm() != (Farm{}) {
		t.Error("a value built with no world answers")
	}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, t0)
	p := botclient.DefaultPersona()
	s = New(Deps{World: w, Persona: &p, Cfg: &botclient.BrainConfig{}})
	if s.Spot(0) != nil {
		t.Error("a value with no registry has a spot")
	}
	if rich, low := s.EarnOrder([]Cand{{I: 0}}, t0); rich != nil || low != nil {
		t.Errorf("EarnOrder with no registry = %v %v", rich, low)
	}
}

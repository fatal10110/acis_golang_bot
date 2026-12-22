package farming

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
)

// spotsOff is the spots of a brain whose set lacks them, as the entry hands it
// over: a nil *spots.Spots.
func spotsOff() Place { return (*spots.Spots)(nil) }

// TestNilReceivers calls each exported method of Farming on a nil receiver,
// with the zero value of every argument: none panics. The answers a caller
// reads are the off answers of docs/new-brain.md section 1 ("A feature that is
// off").
func TestNilReceivers(t *testing.T) {
	var f *Farming
	v := reflect.ValueOf(f)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s on a nil Farming panicked: %v", name, r)
				}
			}()
			m.Call(args)
		}()
	}
	if f.Hooks() != nil {
		t.Error("a nil Farming hands out hooks to set")
	}
	if a, ok := f.Rule(t0); ok || a.Kind() != botclient.ActHold {
		t.Errorf("Rule = %v %v, want no match", a.Kind(), ok)
	}
	if got := f.Target(t0); got != 0 {
		t.Errorf("Target = %#x, want none", got)
	}
}

// TestHooksOff: with no hook set the answers are the feature's off: no party
// waits (Gathering), so a bot at its spot picks its target.
func TestHooksOff(t *testing.T) {
	r := newRig(t)
	r.f = New(Deps{World: r.w, Persona: r.persona, Place: r.place, Stand: r.stand, Combat: r.c})
	if got := r.f.Target(at(0)); got != mobA {
		t.Errorf("Target with no hook = %#x, want %#x", got, mobA)
	}
	if h := r.f.Hooks(); h == nil || h.Gathering != nil {
		t.Errorf("Hooks = %+v, want an empty set to fill", h)
	}
	// The spots a brain without them hands over answer as a feature that is off.
	off := New(Deps{World: r.w, Persona: r.persona, Place: spotsOff(), Stand: r.stand, Combat: r.c})
	if a, ok := off.Rule(at(0)); ok || a.Kind() != botclient.ActHold {
		t.Errorf("Rule with no spots = %v %v, want no match", a.Kind(), ok)
	}
	if got := off.Target(at(0)); got != 0 {
		t.Errorf("Target with no spots = %#x, want none", got)
	}
}

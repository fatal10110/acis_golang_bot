package playerhunting

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestNilReceivers calls each exported method of PlayerHunting on a nil receiver, with the zero
// value of every argument: none panics, and the answers a caller reads are the off answers of
// docs/new-brain.md section 1 ("A feature that is off").
func TestNilReceivers(t *testing.T) {
	var h *PlayerHunting
	v := reflect.ValueOf(h)
	for i := range v.NumMethod() {
		m, name := v.Method(i), v.Type().Method(i).Name
		args := make([]reflect.Value, m.Type().NumIn())
		for j := range args {
			args[j] = reflect.Zero(m.Type().In(j))
		}
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("%s on a nil PlayerHunting panicked: %v", name, p)
				}
			}()
			m.Call(args)
		}()
	}
	for name, rule := range map[string]func() (kind int, ok bool){
		"HuntRule":      func() (int, bool) { a, ok := h.HuntRule(t0); return int(a.Kind()), ok },
		"ChallengeRule": func() (int, bool) { a, ok := h.ChallengeRule(t0); return int(a.Kind()), ok },
		"AnswerDuel":    func() (int, bool) { a, ok := h.AnswerDuel(t0); return int(a.Kind()), ok },
	} {
		if kind, ok := rule(); ok || kind != 0 {
			t.Errorf("%s of a nil PlayerHunting = %d %v, want no match", name, kind, ok)
		}
	}
	if hunted, engaged := h.Hunted(); hunted != 0 || engaged != 0 {
		t.Errorf("Hunted of a nil PlayerHunting = %d %d, want none", hunted, engaged)
	}
}

// TestBuiltWithNothing: a PlayerHunting built over no world, persona or pvp, as a set that names
// none of them builds it, matches no rule.
func TestBuiltWithNothing(t *testing.T) {
	h := New(Deps{})
	if _, ok := h.HuntRule(t0); ok {
		t.Error("the hunt matches with no world")
	}
	if _, ok := h.ChallengeRule(t0); ok {
		t.Error("the challenge matches with no world")
	}
	if _, ok := h.AnswerDuel(t0); ok {
		t.Error("the answer matches with no world")
	}
}

// TestReactWithoutChance: a hunt with no random source draws the shortest reaction delay.
func TestReactWithoutChance(t *testing.T) {
	r := newRig(t, botclient.PvPPolicy{}, datapack.Zones{}, nil)
	r.h.rng = nil
	if got, want := r.h.react(t0), t0.Add(r.cfg.PvPReactMin); !got.Equal(want) {
		t.Errorf("react = %v, want %v", got, want)
	}
}

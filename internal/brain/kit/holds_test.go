package kit

import (
	"maps"
	"testing"
	"time"
)

func TestHoldsHeld(t *testing.T) {
	tests := []struct {
		name string
		at   time.Duration
		want bool
	}{
		{name: "before the time", at: time.Minute - time.Nanosecond, want: true},
		{name: "at the time", at: time.Minute, want: false},
		{name: "after the time", at: time.Minute + time.Second, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := make(Holds[int32])
			h.Set(7, at(time.Minute))
			if got := h.Held(7, at(tt.at)); got != tt.want {
				t.Errorf("Held = %v, want %v", got, tt.want)
			}
			if h.Held(8, t0) {
				t.Error("a key never set is held")
			}
		})
	}
}

func TestHoldsSetExtend(t *testing.T) {
	tests := []struct {
		name  string
		have  time.Duration // 0: the key is not set
		apply func(h Holds[string], k string, until time.Time)
		until time.Duration
		want  time.Duration
	}{
		{name: "set a new key", apply: Holds[string].Set, until: time.Minute, want: time.Minute},
		{name: "set shortens", have: time.Hour, apply: Holds[string].Set, until: time.Minute, want: time.Minute},
		{name: "extend a new key", apply: Holds[string].Extend, until: time.Minute, want: time.Minute},
		{name: "extend to a later time", have: time.Minute, apply: Holds[string].Extend, until: time.Hour, want: time.Hour},
		{name: "extend never shortens", have: time.Hour, apply: Holds[string].Extend, until: time.Minute, want: time.Hour},
		{name: "extend to the same time", have: time.Hour, apply: Holds[string].Extend, until: time.Hour, want: time.Hour},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := make(Holds[string])
			if tt.have > 0 {
				h.Set("a", at(tt.have))
			}
			tt.apply(h, "a", at(tt.until))
			if got := h["a"]; !got.Equal(at(tt.want)) {
				t.Errorf("until = %v, want %v", got, at(tt.want))
			}
			if len(h) != 1 {
				t.Errorf("holds = %v, want only a", h)
			}
		})
	}
}

func TestHoldsPrune(t *testing.T) {
	h := Holds[int]{1: at(-time.Second), 2: t0, 3: at(time.Nanosecond), 4: at(time.Hour)}
	h.Prune(t0)
	if want := (Holds[int]{3: at(time.Nanosecond), 4: at(time.Hour)}); !maps.Equal(h, want) {
		t.Errorf("pruned = %v, want %v", h, want)
	}
}

func TestHoldsNil(t *testing.T) {
	var h Holds[int32]
	if h.Held(1, t0) {
		t.Error("nil holds holds a key")
	}
	h.Prune(t0) // must not panic
	if h != nil {
		t.Errorf("Prune made a nil holds %v", h)
	}
}

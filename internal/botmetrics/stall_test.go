package botmetrics

import (
	"encoding/json"
	"testing"
	"time"
)

// TestMetricsWakeStalls: Snapshot.WakeStalls tells the minutes of a run apart
// where the histogram, a total since start, cannot.
func TestMetricsWakeStalls(t *testing.T) {
	r := NewRegistry()
	a, b := r.NewBot(), r.NewBot()

	// A wakeup under the threshold is no stall.
	a.WakeLag(StallThreshold - time.Microsecond)
	if s := r.Collect(t0); len(s.WakeStalls) != 0 || s.WakeStalls == nil {
		t.Fatalf("stalls %v after a wake just under the threshold, want an empty list", s.WakeStalls)
	}

	// Two bots stall in one minute, in two collections: they add up. A window
	// is taken once: the next collection of a quiet minute adds nothing.
	a.WakeLag(3 * time.Second)
	b.WakeLag(2 * time.Second)
	r.Collect(t0.Add(10 * time.Second))
	b.WakeLag(90 * time.Second)
	r.Collect(t0.Add(20 * time.Second))
	r.Collect(t0.Add(30 * time.Second))
	// A bot removed before it was collected keeps its window.
	a.WakeLag(4 * time.Second)
	r.Remove(a)
	s := r.Collect(t0.Add(2 * time.Minute))
	want := []WakeStall{
		{Minute: t0, Late: 3, MaxMicros: (90 * time.Second).Microseconds()},
		{Minute: t0.Add(2 * time.Minute), Late: 1, MaxMicros: (4 * time.Second).Microseconds()},
	}
	if len(s.WakeStalls) != len(want) {
		t.Fatalf("stalls %+v, want %+v", s.WakeStalls, want)
	}
	for i, w := range want {
		if g := s.WakeStalls[i]; !g.Minute.Equal(w.Minute) || g.Late != w.Late || g.MaxMicros != w.MaxMicros {
			t.Errorf("stall %d = %+v, want %+v", i, g, w)
		}
	}
	// The histogram keeps counting every wakeup, stalled or not.
	if n := s.WakeLagMicros.Count; n != 5 {
		t.Errorf("wake lag counts %d wakeups, want 5", n)
	}

	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Stalls []map[string]any `json:"wake_stalls"`
	}
	if err := json.Unmarshal(raw, &got); err != nil || len(got.Stalls) != 2 || got.Stalls[0]["late"] != float64(3) {
		t.Errorf("wake_stalls in the JSON = %v, %v, want two minutes, the first with 3 late", got.Stalls, err)
	}
}

// TestMetricsWakeStallsBounded: the list keeps the last StallMinutes minutes.
func TestMetricsWakeStallsBounded(t *testing.T) {
	r := NewRegistry()
	b := r.NewBot()
	for i := range StallMinutes + 5 {
		b.WakeLag(time.Second)
		r.Collect(t0.Add(time.Duration(i) * time.Minute))
	}
	s := r.Last()
	if len(s.WakeStalls) != StallMinutes {
		t.Fatalf("%d stalls kept, want %d", len(s.WakeStalls), StallMinutes)
	}
	if first := s.WakeStalls[0].Minute; !first.Equal(t0.Add(5 * time.Minute)) {
		t.Errorf("oldest stall at %v, want the sixth minute", first)
	}
	// A reader's copy is not the registry's list.
	s.WakeStalls[0].Late = 99
	if r.Collect(t0.Add(time.Hour * 24)).WakeStalls[0].Late == 99 {
		t.Error("a snapshot shares the registry's list")
	}
}

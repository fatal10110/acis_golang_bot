package botmetrics

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// fakeRuntime is a sampler that counts its calls.
type fakeRuntime struct {
	calls int
	rt    Runtime
}

func (f *fakeRuntime) sample() Runtime {
	f.calls++
	return f.rt
}

var sampled = Runtime{
	HeapInuseBytes: 123456789, HeapObjects: 4242, NumGC: 77, LastPauseNs: 1500000, PauseTotalNs: 90000000,
	GCCPUFraction: 0.015, Goroutines: 3017, WorkingSetBytes: 987654321,
}

// TestMetricsRuntimeSampled: a collection carries the sampler's numbers into
// the snapshot and its JSON, calls the sampler once, and a wake never does.
func TestMetricsRuntimeSampled(t *testing.T) {
	r := NewRegistry()
	f := &fakeRuntime{rt: sampled}
	r.SetRuntime(f.sample)
	b := r.NewBot()
	for range 1000 {
		b.WakeLag(10 * time.Second)
	}
	if f.calls != 0 {
		t.Fatalf("sampler called %d times by wakes, want 0", f.calls)
	}
	s := r.Collect(t0)
	if f.calls != 1 {
		t.Errorf("sampler called %d times by one collection, want 1", f.calls)
	}
	if s.Runtime != sampled {
		t.Errorf("runtime = %+v, want %+v", s.Runtime, sampled)
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Runtime map[string]float64 `json:"runtime"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]float64{
		"heap_inuse_bytes": 123456789, "heap_objects": 4242, "num_gc": 77, "last_gc_pause_ns": 1500000,
		"gc_pause_total_ns": 90000000, "gc_cpu_fraction": 0.015, "goroutines": 3017, "working_set_bytes": 987654321,
	}
	for k, v := range want {
		if got.Runtime[k] != v {
			t.Errorf("runtime.%s = %v in %s, want %v", k, got.Runtime[k], raw, v)
		}
	}
	if r.Last().Runtime != sampled {
		t.Errorf("Last runtime = %+v, want the collection's", r.Last().Runtime)
	}

	// Without a sampler the block is zero and its key is there.
	var empty Runtime
	if got := NewRegistry().Last().Runtime; got != empty {
		t.Errorf("empty registry runtime = %+v, want zero", got)
	}
}

// TestMetricsWakeWarn is the WARN's rule: more than 5 s late, once a minute.
func TestMetricsWakeWarn(t *testing.T) {
	over := int64(WakeWarnThreshold/time.Microsecond) + 1
	tests := []struct {
		name string
		late int64
		last time.Time
		want bool
	}{
		{"exactly the threshold", int64(WakeWarnThreshold / time.Microsecond), time.Time{}, false},
		{"just over, none before", over, time.Time{}, true},
		{"late a little", 1500000, time.Time{}, false},
		{"none late", 0, time.Time{}, false},
		{"over, 59 s after the last", over, t0.Add(-59 * time.Second), false},
		{"over, a minute after the last", over, t0.Add(-time.Minute), true},
		{"under, a day after the last", 2000000, t0.Add(-24 * time.Hour), false},
	}
	for _, tt := range tests {
		if got := wakeWarn(t0, tt.last, tt.late); got != tt.want {
			t.Errorf("%s: wakeWarn = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestMetricsTickWakeWarn: a tick logs one WARN with the runtime for a wake
// over 5 s late, none for a second within a minute or for a wake of 5 s, and
// one again after a minute; the sampler runs once per tick.
func TestMetricsTickWakeWarn(t *testing.T) {
	r := NewRegistry()
	f := &fakeRuntime{rt: sampled}
	r.SetRuntime(f.sample)
	b := r.NewBot()
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))

	steps := []struct {
		name string
		at   time.Duration // seconds after t0
		late time.Duration
		warn bool
	}{
		{"over the threshold", 0, 6 * time.Second, true},
		{"over, within the minute", 10, 7 * time.Second, false},
		{"exactly the threshold", 20, 5 * time.Second, false},
		{"59 s after the last WARN", 59, 9 * time.Second, false},
		{"a minute after the last WARN", 60, 12 * time.Second, true},
		{"quiet", 70, 0, false},
		{"over, within the minute of the second", 80, 30 * time.Second, false},
		{"under the threshold after a minute", 130, 4 * time.Second, false},
		{"over, a minute on", 150, 8 * time.Second, true},
	}
	var warned time.Time
	var lines []string
	for i, s := range steps {
		if s.late > 0 {
			b.WakeLag(s.late)
		}
		buf.Reset()
		warned = r.tick(t0.Add(s.at*time.Second), warned, log)
		out := strings.TrimSpace(buf.String())
		if (out != "") != s.warn {
			t.Fatalf("%s: logged %q, want a WARN: %v", s.name, out, s.warn)
		}
		if out != "" {
			lines = append(lines, out)
		}
		if f.calls != i+1 {
			t.Fatalf("%s: sampler called %d times after %d ticks", s.name, f.calls, i+1)
		}
	}
	if len(lines) != 3 {
		t.Fatalf("%d WARN lines, want 3", len(lines))
	}
	for _, want := range []string{
		"level=WARN", "late=6s", "heap_inuse_bytes=123456789", "heap_objects=4242", "num_gc=77",
		"last_gc_pause=1.5ms", "gc_pause_total=90ms", "goroutines=3017", "working_set_bytes=987654321",
	} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("first line lacks %q: %s", want, lines[0])
		}
	}
	if !strings.Contains(lines[1], "late=12s") || !strings.Contains(lines[2], "late=8s") {
		t.Errorf("lines = %q, want the wakes of 12s and 8s", lines[1:])
	}

	// No logger: the tick still collects.
	if got := r.tick(t0.Add(time.Hour), time.Time{}, nil); !got.IsZero() {
		t.Errorf("tick without a logger returned %v, want the zero time", got)
	}
}

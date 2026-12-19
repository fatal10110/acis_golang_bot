package botmetrics

import (
	"runtime"
	"time"
)

const (
	// WakeWarnThreshold is how late a timed wakeup must run, in a collection
	// window, for the WARN of Registry.Run.
	WakeWarnThreshold = 5 * time.Second
	// WakeWarnEvery is the least time between two of those WARN lines.
	WakeWarnEvery = time.Minute
)

// Runtime is the Go process at one collection: what tells a late wakeup
// (Snapshot.WakeStalls) caused by the garbage collector or memory pressure
// from one caused by the process not running (docs/home.md, "Late wakeups
// (#1287)"). The zero Runtime means no sample.
type Runtime struct {
	// HeapInuseBytes and HeapObjects are the live heap's spans in use and its
	// allocated objects (runtime.MemStats.HeapInuse, HeapObjects).
	HeapInuseBytes uint64 `json:"heap_inuse_bytes"`
	HeapObjects    uint64 `json:"heap_objects"`
	// NumGC is the completed collections since the start, LastPauseNs the
	// stop-the-world pause of the latest and PauseTotalNs the sum of all,
	// GCCPUFraction the share of the process's CPU time the collector has
	// used since the start.
	NumGC         uint32  `json:"num_gc"`
	LastPauseNs   uint64  `json:"last_gc_pause_ns"`
	PauseTotalNs  uint64  `json:"gc_pause_total_ns"`
	GCCPUFraction float64 `json:"gc_cpu_fraction"`
	Goroutines    int     `json:"goroutines"`
	// WorkingSetBytes is the process's resident memory as the operating system
	// counts it; 0 where the platform gives none.
	WorkingSetBytes uint64 `json:"working_set_bytes,omitempty"`
}

// ReadRuntime samples the process. workingSet gives the resident memory, nil
// or 0 for none. It calls runtime.ReadMemStats, which stops the world: the
// collection period (Registry.Run) is the only caller, never a wake.
func ReadRuntime(workingSet func() uint64) Runtime {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	r := Runtime{
		HeapInuseBytes: m.HeapInuse,
		HeapObjects:    m.HeapObjects,
		NumGC:          m.NumGC,
		PauseTotalNs:   m.PauseTotalNs,
		GCCPUFraction:  m.GCCPUFraction,
		Goroutines:     runtime.NumGoroutine(),
	}
	if m.NumGC > 0 {
		r.LastPauseNs = m.PauseNs[(m.NumGC+255)%256]
	}
	if workingSet != nil {
		r.WorkingSetBytes = workingSet()
	}
	return r
}

// SetRuntime sets how each collection samples the runtime (ReadRuntime in the
// process, a fake in tests); nil leaves the zero Runtime. Collect calls it
// once, so its cost is that of the collection period, not of a wake.
func (r *Registry) SetRuntime(f func() Runtime) {
	if f == nil {
		r.runtime.Store(nil)
		return
	}
	r.runtime.Store(&f)
}

// sampleRuntime is the sampler's Runtime, the zero one without a sampler.
func (r *Registry) sampleRuntime() Runtime {
	if f := r.runtime.Load(); f != nil {
		return (*f)()
	}
	return Runtime{}
}

// wakeWarn reports whether the collection at at, which saw its latest late
// wakeup lateMicros microseconds late, logs the WARN: the wakeup was more
// than WakeWarnThreshold late and the last WARN (the zero time for none) was
// WakeWarnEvery or more before. A late wakeup is only seen by the collection
// after it, so the line comes up to one collection period after the wake,
// with that collection's runtime.
func wakeWarn(at, last time.Time, lateMicros int64) bool {
	if time.Duration(lateMicros)*time.Microsecond <= WakeWarnThreshold {
		return false
	}
	return last.IsZero() || at.Sub(last) >= WakeWarnEvery
}

// wakeWarnAttrs are the log attributes of the WARN: the late wakeup and the
// collection's runtime.
func wakeWarnAttrs(s *Snapshot, lateMicros int64) []any {
	rt := s.Runtime
	return []any{
		"late", time.Duration(lateMicros) * time.Microsecond,
		"heap_inuse_bytes", rt.HeapInuseBytes,
		"heap_objects", rt.HeapObjects,
		"num_gc", rt.NumGC,
		"last_gc_pause", time.Duration(rt.LastPauseNs),
		"gc_pause_total", time.Duration(rt.PauseTotalNs),
		"gc_cpu_fraction", rt.GCCPUFraction,
		"goroutines", rt.Goroutines,
		"working_set_bytes", rt.WorkingSetBytes,
	}
}

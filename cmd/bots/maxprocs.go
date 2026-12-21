package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"strconv"
)

// cpuShareDivisor sets the default CPU cap: the logical CPUs divided by
// it, rounded down, at least 1 (half the cores). The owner's to change:
// a larger divisor leaves the PC more room and slows the bots.
const cpuShareDivisor = 2

// maxProcsEnv is the environment variable the Go runtime reads at start
// for the same limit; it wins over -max-procs.
const maxProcsEnv = "GOMAXPROCS"

// Where the applied CPU limit came from.
const (
	procsFromEnv     = "env"
	procsFromFlag    = "flag"
	procsFromDefault = "default"
)

// maxProcsUsage is the -max-procs flag's help text, shared by swarm and ui.
const maxProcsUsage = "most OS threads that run Go code at once, which is the process's CPU cap (about that many cores); the GOMAXPROCS environment variable wins when set; default (0): half the logical CPUs, at least 1"

// addMaxProcsFlag adds -max-procs; 0 is the computed default.
func addMaxProcsFlag(fs *flag.FlagSet, n *int) {
	fs.IntVar(n, "max-procs", 0, maxProcsUsage)
}

// checkMaxProcsFlag validates a -max-procs value; 0 is the default.
func checkMaxProcsFlag(n int) error {
	if n < 0 {
		return fmt.Errorf("-max-procs %d: want 0 (half the cores) or more", n)
	}
	return nil
}

// maxProcs is a resolved CPU limit.
type maxProcs struct {
	n      int    // the limit in force
	source string // procsFromEnv, procsFromFlag or procsFromDefault
	cpus   int    // logical CPUs of the machine
	// envIgnored is set when GOMAXPROCS was set to something that is not a
	// positive number: the runtime ignores it, so does the cap.
	envIgnored bool
	// flagIgnored is set when a -max-procs value lost to GOMAXPROCS.
	flagIgnored bool
}

// resolveMaxProcs picks the CPU limit: a valid GOMAXPROCS env value, else
// the -max-procs flag when above 0, else half of cpus, at least 1. It
// reads no process state, so a test injects all three.
func resolveMaxProcs(flagN int, env string, cpus int) maxProcs {
	r := maxProcs{cpus: cpus}
	if env != "" {
		if n, err := strconv.Atoi(env); err == nil && n > 0 {
			r.n, r.source, r.flagIgnored = n, procsFromEnv, flagN > 0
			return r
		}
		r.envIgnored = true
	}
	if flagN > 0 {
		r.n, r.source = flagN, procsFromFlag
		return r
	}
	r.n, r.source = max(1, cpus/cpuShareDivisor), procsFromDefault
	return r
}

// applyMaxProcs resolves the CPU limit of this process and sets it. A
// valid GOMAXPROCS env value is already in force (the runtime read it at
// start), so it is left alone.
func applyMaxProcs(flagN int, log *slog.Logger) maxProcs {
	mp := resolveMaxProcs(flagN, os.Getenv(maxProcsEnv), runtime.NumCPU())
	if mp.envIgnored {
		log.Warn("GOMAXPROCS is not a positive number: ignored", "value", os.Getenv(maxProcsEnv))
	}
	if mp.flagIgnored {
		log.Warn("GOMAXPROCS wins over -max-procs", "max_procs", flagN, "gomaxprocs", mp.n)
	}
	if mp.source != procsFromEnv {
		runtime.GOMAXPROCS(mp.n)
	}
	return mp
}

// attrs are the start line's fields for the limit.
func (mp maxProcs) attrs() []any {
	return []any{"max_procs", mp.n, "max_procs_source", mp.source, "cpus", mp.cpus}
}

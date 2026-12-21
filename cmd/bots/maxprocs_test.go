package main

import (
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// TestMain pins GOMAXPROCS for the test binary: runUI and runSwarm apply
// the CPU cap, and without the variable set they would change the
// process-wide limit under every later test.
func TestMain(m *testing.M) {
	if os.Getenv(maxProcsEnv) == "" {
		os.Setenv(maxProcsEnv, strconv.Itoa(runtime.GOMAXPROCS(0)))
	}
	os.Exit(m.Run())
}

// TestMaxProcsResolve checks the CPU cap's order: a valid GOMAXPROCS, then
// -max-procs, then half the cores, at least 1.
func TestMaxProcsResolve(t *testing.T) {
	tests := []struct {
		name        string
		flag        int
		env         string
		cpus        int
		want        int
		source      string
		envIgnored  bool
		flagIgnored bool
	}{
		{name: "default of 16", cpus: 16, want: 8, source: "default"},
		{name: "default of 5 rounds down", cpus: 5, want: 2, source: "default"},
		{name: "default of 2", cpus: 2, want: 1, source: "default"},
		{name: "default of 1 stays 1", cpus: 1, want: 1, source: "default"},
		{name: "no cpus stays 1", cpus: 0, want: 1, source: "default"},
		{name: "flag", flag: 4, cpus: 16, want: 4, source: "flag"},
		{name: "flag above the cores is accepted", flag: 32, cpus: 16, want: 32, source: "flag"},
		{name: "env", env: "6", cpus: 16, want: 6, source: "env"},
		{name: "env beats the flag", flag: 4, env: "6", cpus: 16, want: 6, source: "env", flagIgnored: true},
		{name: "text env falls to the default", env: "abc", cpus: 16, want: 8, source: "default", envIgnored: true},
		{name: "zero env falls to the flag", flag: 3, env: "0", cpus: 16, want: 3, source: "flag", envIgnored: true},
		{name: "negative env falls to the default", env: "-2", cpus: 16, want: 8, source: "default", envIgnored: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolveMaxProcs(tt.flag, tt.env, tt.cpus)
			if got.n != tt.want || got.source != tt.source || got.envIgnored != tt.envIgnored || got.flagIgnored != tt.flagIgnored || got.cpus != tt.cpus {
				t.Errorf("resolveMaxProcs(%d, %q, %d) = %+v; want n %d from %s, envIgnored %v, flagIgnored %v",
					tt.flag, tt.env, tt.cpus, got, tt.want, tt.source, tt.envIgnored, tt.flagIgnored)
			}
		})
	}
}

// TestMaxProcsFlag checks -max-procs on swarm and ui: 0 (the computed
// default) unless given, a negative value refused naming the flag.
func TestMaxProcsFlag(t *testing.T) {
	swarm := []string{"-secret-file", "s", "-prefix", "hz", "-bots", "3"}
	ui := []string{"-secret-file", "s"}
	tests := []struct {
		name    string
		args    []string
		want    int
		wantErr string
	}{
		{"default", nil, 0, ""},
		{"given", []string{"-max-procs", "4"}, 4, ""},
		{"negative", []string{"-max-procs", "-1"}, 0, "-max-procs -1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			so, serr := parseSwarmFlags(append(swarm, tt.args...), io.Discard)
			uo, uerr := parseUIFlags(append(ui, tt.args...), io.Discard)
			for _, c := range []struct {
				who string
				got int
				err error
			}{{"swarm", so.maxProcs, serr}, {"ui", uo.maxProcs, uerr}} {
				if tt.wantErr != "" {
					if c.err == nil || !strings.Contains(c.err.Error(), tt.wantErr) {
						t.Errorf("%s: err = %v; want one naming %q", c.who, c.err, tt.wantErr)
					}
				} else if c.err != nil || c.got != tt.want {
					t.Errorf("%s: max procs, err = %d, %v; want %d, nil", c.who, c.got, c.err, tt.want)
				}
			}
		})
	}
}

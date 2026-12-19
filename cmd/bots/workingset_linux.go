//go:build linux

package main

import (
	"os"
	"strconv"
	"strings"
)

// workingSet is the process's resident memory in bytes, from the second field
// of /proc/self/statm (pages); 0 when it cannot be read.
func workingSet() uint64 {
	b, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return 0
	}
	return residentBytes(string(b), uint64(os.Getpagesize()))
}

// residentBytes is the resident pages of a statm line times the page size, 0
// for a line that is not one.
func residentBytes(statm string, page uint64) uint64 {
	f := strings.Fields(statm)
	if len(f) < 2 {
		return 0
	}
	pages, err := strconv.ParseUint(f[1], 10, 64)
	if err != nil {
		return 0
	}
	return pages * page
}

//go:build !linux && !windows

package main

// workingSet is 0: this platform gives no resident memory here.
func workingSet() uint64 { return 0 }

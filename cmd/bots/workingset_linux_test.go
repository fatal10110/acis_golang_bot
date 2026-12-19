//go:build linux

package main

import "testing"

func TestResidentBytes(t *testing.T) {
	tests := []struct {
		name  string
		statm string
		want  uint64
	}{
		{"a statm line", "5000 1250 300 10 0 900 0\n", 1250 * 4096},
		{"empty", "", 0},
		{"one field", "5000", 0},
		{"not a number", "5000 x 3", 0},
	}
	for _, tt := range tests {
		if got := residentBytes(tt.statm, 4096); got != tt.want {
			t.Errorf("%s: residentBytes = %d, want %d", tt.name, got, tt.want)
		}
	}
	if workingSet() == 0 {
		t.Error("workingSet = 0 on a running Linux process")
	}
}

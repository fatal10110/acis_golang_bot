package botclient

import "testing"

// TestWhisperIsCommand holds the exported check to parseCommand's grammar and
// to the two exceptions of Brain.heard: a join of a bot with no party slot and
// a duel of a persona that takes none are chat.
func TestWhisperIsCommand(t *testing.T) {
	tests := []struct {
		text                   string
		slotted, takesDuels, w bool
	}{
		{"follow", false, false, true},
		{"  FOLLOW  ", false, false, true},
		{"assist", false, false, true},
		{"stay", false, false, true},
		{"leave", false, false, true},
		{"logout", false, false, true},
		{"abandon", false, false, true},
		{"invite me", false, false, true},
		{"go gludio_wolves", false, false, true},
		{"craft sword 2", false, false, true},
		{"join", true, false, true},
		{"join", false, false, false},
		{"duel", false, true, true},
		{"duel", false, false, false},
		{"", false, false, false},
		{"hello there", true, true, false},
		{"follow me", true, true, false},
		{"go", true, true, false},
		{"invite you", true, true, false},
	}
	for _, tt := range tests {
		if got := WhisperIsCommand(tt.text, tt.slotted, tt.takesDuels); got != tt.w {
			t.Errorf("WhisperIsCommand(%q, slotted %t, duels %t) = %t, want %t", tt.text, tt.slotted, tt.takesDuels, got, tt.w)
		}
	}
}

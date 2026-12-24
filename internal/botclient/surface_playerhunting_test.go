package botclient

import "testing"

// TestPlayerHuntingSurface holds the exported names to the unexported ones they
// stand for.
func TestPlayerHuntingSurface(t *testing.T) {
	if ChallengeEvery != challengeEvery || ChallengeSameEvery != challengeSameEvery || DeclineHold != declineHold ||
		DuelBlockHold != duelBlockHold || DuelBlockMove != duelBlockMove || DuelRange != duelRange ||
		WhisperLapse != whisperLapse || MarginNormal != marginNormal {
		t.Error("an exported name differs from the one it stands for")
	}
}

package botclient

import "testing"

// TestPartySpelledPlayer holds the exported kind to the kind a player's
// PartySpelled carries (0; 1 and 2 are a pet and a servitor).
func TestPartySpelledPlayer(t *testing.T) {
	if PartySpelledPlayer != 0 || PartySpelledPlayer != partySpelledPlayer {
		t.Fatalf("PartySpelledPlayer = %d, want the kind of a player, 0", PartySpelledPlayer)
	}
}

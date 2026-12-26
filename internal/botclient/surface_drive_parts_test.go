package botclient

import (
	"testing"
	"time"
)

// TestHeldParts: the registry keeps the units of the parts a bot reports it carries, by owner, until
// HeldTTL after the last report; a new report replaces the bot's last, an empty one clears it, and
// the report is the bot's own (the records are copies, so a bot changing its map changes nothing).
func TestHeldParts(t *testing.T) {
	t0 := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	r := NewStoreRegistry([]Point{{}}, nil, 5, 150)
	mine := map[int32]int32{1958: 5}
	r.NoteHeldParts(7, mine, t0)
	r.NoteHeldParts(8, map[int32]int32{1958: 3, 1959: 2}, t0.Add(time.Minute))
	mine[1958] = 99
	if got := r.HeldParts(t0.Add(time.Minute)); got[7][1958] != 5 || got[8][1958] != 3 || got[8][1959] != 2 {
		t.Fatalf("held = %v, want 5 of the part by bot 7, 3 and 2 by bot 8", got)
	}
	r.NoteHeldParts(7, map[int32]int32{1958: 1}, t0.Add(2*time.Minute))
	if got := r.HeldParts(t0.Add(2 * time.Minute)); got[7][1958] != 1 {
		t.Fatalf("held = %v, want the new report to replace the last", got)
	}
	// Bot 8's report ends HeldTTL after it was made; bot 7's renewed one stands.
	if got := r.HeldParts(t0.Add(time.Minute + HeldTTL)); len(got[8]) != 0 || got[7][1958] != 1 {
		t.Fatalf("held = %v, want bot 8's report gone and bot 7's kept", got)
	}
	r.NoteHeldParts(7, nil, t0.Add(HeldTTL))
	if got := r.HeldParts(t0.Add(HeldTTL)); len(got) != 0 {
		t.Fatalf("held = %v, want none after the clear", got)
	}
	// The scrolls' record is another: a parts report touches none of it.
	r.NoteHeld(7, []int32{2203}, t0)
	r.NoteHeldParts(7, map[int32]int32{1958: 4}, t0)
	r.NoteHeldParts(7, nil, t0)
	if got := r.HeldScrolls(t0); got[2203] != 1 {
		t.Fatalf("scrolls = %v, want the scroll kept beside the parts' clear", got)
	}
}

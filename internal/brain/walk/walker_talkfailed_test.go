package walk

import "testing"

// TestClearTalkFailed has the blocked stop of a talk approach set the flag and
// ClearTalkFailed end it, as the NPC visit does once it has planned anew.
func TestClearTalkFailed(t *testing.T) {
	b, _, _ := newRig(t, nil, Point{})
	if b.walk.TalkFailed() {
		t.Fatal("a new walker reports a failed talk approach")
	}
	b.walk.talkBlocked()
	if !b.walk.TalkFailed() {
		t.Fatal("a blocked stop did not set the failed talk approach")
	}
	b.walk.ClearTalkFailed()
	if b.walk.TalkFailed() {
		t.Error("ClearTalkFailed left the failed talk approach")
	}
}

package botclient

import (
	"testing"
	"time"
)

// TestCraftingSurface holds the wrappers the new brain's crafting package reads to what
// they wrap: the cap, the craft order's words, the chat log's Total and the cycle end the
// link keeps.
func TestCraftingSurface(t *testing.T) {
	if CraftCommandCap != craftCommandCap {
		t.Errorf("CraftCommandCap = %d, want %d", CraftCommandCap, craftCommandCap)
	}
	if CraftMaxCount != craftMaxCount {
		t.Errorf("CraftMaxCount = %d, want %d", CraftMaxCount, craftMaxCount)
	}
	c := parseCraft([]string{"Steel", "12"})
	if c.Item() != "Steel" || c.Count() != 12 {
		t.Errorf("parseCraft = %q x%d, want Steel x12", c.Item(), c.Count())
	}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	p := &ChatPolicy{Total: 2, Window: time.Hour}
	l := NewChatLog()
	if l.Full(now, p) {
		t.Fatal("an empty chat log is full")
	}
	l.Count(now, p)
	l.Count(now, p)
	if !l.Full(now, p) || l.Full(now.Add(2*time.Hour), p) {
		t.Errorf("Total 2 within the window: full %v, after it %v; want true and false", l.Full(now, p), l.Full(now.Add(2*time.Hour), p))
	}
	e := NewCraftEnded(CraftCycleEnd{At: now, Outcome: CraftCycleTripped}, now.Add(time.Minute))
	if e.Last().Outcome != CraftCycleTripped || !e.HoldUntil().Equal(now.Add(time.Minute)) {
		t.Errorf("CraftEnded = %+v", e)
	}
	var link botLink
	link.SetCrafter(e)
	if got := link.Crafter(); got != e {
		t.Errorf("link kept %+v, want %+v", got, e)
	}
}

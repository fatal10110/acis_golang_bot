package botmetrics

import (
	"encoding/json"
	"maps"
	"testing"
	"time"
)

// TestRegistryLoot checks that the loot counters sum over the bots, a scroll
// and a wanted item count in their own sets as well as in the first, and
// that an unknown event counts nothing; a removed bot's counts stay.
func TestRegistryLoot(t *testing.T) {
	r := NewRegistry()
	a, b := r.NewBot(), r.NewBot()
	var none *Bot
	none.Loot(LootDropped, true, true)
	a.Loot(LootDropped, false, false)
	b.Loot(LootDropped, true, true)
	a.Loot(LootQueued, false, true)
	b.Loot(LootQueued, true, true)
	a.Loot(LootPicked, true, true)
	b.Loot(LootTimedOut, false, false)
	b.Loot(LootLeft, true, true)
	a.Loot(LootMate, true, true)
	b.Loot("lost", true, true)
	r.Remove(b)
	s := r.Collect(time.Unix(0, 0))

	for _, tc := range []struct {
		name      string
		got, want map[string]uint64
	}{
		{"all", s.LootEvents, map[string]uint64{"dropped": 2, "queued": 2, "picked": 1, "timed_out": 1, "left": 1, "mate": 1}},
		{"scrolls", s.LootScrolls, map[string]uint64{"dropped": 1, "queued": 1, "picked": 1, "timed_out": 0, "left": 1, "mate": 1}},
		{"wanted", s.LootWanted, map[string]uint64{"dropped": 1, "queued": 2, "picked": 1, "timed_out": 0, "left": 1, "mate": 1}},
	} {
		if !maps.Equal(tc.got, tc.want) {
			t.Errorf("%s %v, want %v", tc.name, tc.got, tc.want)
		}
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"loot_total", "loot_scrolls_total", "loot_wanted_total"} {
		if _, ok := fields[name]; !ok {
			t.Errorf("snapshot JSON lacks %s", name)
		}
	}
}

// TestLootEmptySnapshot checks every label is present before any bot counts.
func TestLootEmptySnapshot(t *testing.T) {
	for _, s := range []*Snapshot{NewRegistry().Collect(time.Unix(0, 0)), NewRegistry().Last()} {
		checkLootLabels(t, s)
	}
}

func checkLootLabels(t *testing.T, s *Snapshot) {
	t.Helper()
	for name, m := range map[string]map[string]uint64{"loot": s.LootEvents, "scrolls": s.LootScrolls, "wanted": s.LootWanted} {
		if len(m) != len(lootEvents) {
			t.Errorf("%s labels %v, want the %d events", name, m, len(lootEvents))
		}
	}
}

package datapack

import (
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestShippedRandomSets guards the facts behind reading every member of a
// random maker set as standing (#1648, docs/new-brain/day-night-spots.md) on
// a real datapack (BOT_DATAPACK_XML; skips otherwise): the sets' shapes, that
// a set with off members lies on one territory, the four makers that name
// makers that do not exist, and the member spots' levels. A failure means the
// sets' share is to be measured again.
func TestShippedRandomSets(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatalf("Load(%s): %v", dir, err)
	}
	byName := map[string]*Maker{}
	for _, m := range dp.Spawnlist.Makers {
		byName[strings.ToLower(m.Name)] = m
	}
	var unknown []string
	// set is m and the makers it names, sorted; the server finds a name
	// ignoring case (Npcs.MakerEvent).
	set := func(m *Maker) []string {
		names := []string{m.Name}
		for _, k := range []string{"maker_name1", "maker_name2", "maker_name3"} {
			n := m.Params[k]
			if n == "" {
				continue
			}
			o := byName[strings.ToLower(n)]
			if o == nil {
				unknown = append(unknown, m.Name)
				continue
			}
			names = append(names, o.Name)
		}
		slices.Sort(names)
		return slices.Compact(names)
	}
	type shape struct{ starters, members int }
	shapes := map[shape]int{}
	seen := map[string]bool{}
	members := map[string]bool{}
	for _, m := range dp.Spawnlist.Makers {
		if m.AIType != randomSetMaker {
			continue
		}
		names := set(m)
		if seen[names[0]] {
			continue
		}
		seen[names[0]] = true
		starters := 0
		for _, n := range names {
			o := byName[strings.ToLower(n)]
			if o.Params["on_start_spawn"] != "0" {
				starters++
			}
			if o != m && !slices.Equal(set(o), names) {
				t.Errorf("maker %s names %v, its member %s another set", m.Name, names, n)
			}
			if !slices.Equal(o.Territories, m.Territories) {
				t.Errorf("maker %s and its member %s lie on different territories", m.Name, n)
			}
		}
		shapes[shape{starters, len(names)}]++
		if starters > 0 && starters < len(names) {
			for _, n := range names {
				members[n] = true
			}
		}
	}
	want := map[shape]int{{1, 2}: 196, {1, 3}: 13, {1, 1}: 6, {0, 1}: 2}
	if !maps.Equal(shapes, want) {
		t.Errorf("sets by (starters, members) = %v, want %v", shapes, want)
	}
	slices.Sort(unknown)
	wantUnknown := []string{"t21_244_00901", "t21_244_00902", "t21_244_00903", "t21_244_00904"}
	if got := slices.Compact(unknown); !slices.Equal(got, wantUnknown) {
		t.Errorf("makers naming no maker = %v, want %v", got, wantUnknown)
	}
	spots := 0
	for _, s := range dp.Spots() {
		if !members[s.Maker] {
			continue
		}
		spots++
		if s.MinLevel < 40 {
			t.Errorf("member spot %s of level %d to %d is below level 40", s.Maker, s.MinLevel, s.MaxLevel)
		}
	}
	if spots != 431 {
		t.Errorf("member spots of sets with off members = %d, want 431", spots)
	}
}

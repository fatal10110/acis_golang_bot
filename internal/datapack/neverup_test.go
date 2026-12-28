package datapack

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
)

// TestNeverUpMakers holds that a random set member nobody wakes makes no spot
// and no neighbor (#1645), and that every maker the server can have up stays.
func TestNeverUpMakers(t *testing.T) {
	const random, serialLast = "maker_instant_spawn_random", "maker_instant_spawn_serial_last"
	makers := []struct {
		name, kind, attrs string
		on                int
		params            []string // name, value pairs
		never             bool
	}{
		{name: "boot", kind: random, on: 1, params: []string{"maker_name1", "woken", "maker_name2", "OtherCase"}},
		{name: "woken", kind: random, params: []string{"maker_name1", "chained"}},
		{name: "chained", kind: random},
		{name: "othercase", kind: random},
		{name: "series", kind: serialLast, on: 1, params: []string{"maker_name", "singular"}},
		{name: "singular", kind: random},
		{name: "UnNamed", kind: random, params: []string{"maker_name1", "unnamed", "maker_name2", "nobody_is_called_this"}, never: true},
		{name: "pair_a", kind: random, params: []string{"maker_name1", "pair_b"}, never: true},
		{name: "pair_b", kind: random, params: []string{"maker_name1", "pair_a"}, never: true},
		{name: "script_woken", kind: "frintessa_evilate_maker"},
		{name: "event_param", kind: random, params: []string{"EventName", "extra_mob"}},
		{name: "event_attr", kind: random, attrs: ` event="ssq_event"`},
		{name: "timed", kind: random, attrs: ` spawnTime="siege_warfare_start(1)"`},
	}
	var doc strings.Builder
	doc.WriteString(`<list><territory name="t" minZ="-100" maxZ="100"><node x="0" y="0"/><node x="1000" y="0"/><node x="1000" y="1000"/><node x="0" y="1000"/></territory>`)
	for _, m := range makers {
		// A never-up maker spawns npc 2, so its monsters show in any
		// neighbor list they are read into.
		id := 1
		if m.never {
			id = 2
		}
		fmt.Fprintf(&doc, `<npcmaker name=%q territory="t" maximumNpcs="1"%s><ai type=%q><set name="on_start_spawn" val="%d"/>`, m.name, m.attrs, m.kind, m.on)
		for i := 0; i < len(m.params); i += 2 {
			fmt.Fprintf(&doc, `<set name=%q val=%q/>`, m.params[i], m.params[i+1])
		}
		fmt.Fprintf(&doc, `</ai><npc id="%d" total="1" respawn="10sec"/></npcmaker>`, id)
	}
	doc.WriteString(`</list>`)
	sl, err := LoadSpawnlist(writeXMLFile(t, "a.xml", doc.String()), sharedxml.OnProblem(func(p sharedxml.Problem) { t.Errorf("problem: %s", p) }))
	if err != nil {
		t.Fatalf("LoadSpawnlist: %v", err)
	}
	for i, m := range sl.Makers {
		if m.NeverUp != makers[i].never {
			t.Errorf("maker %s: NeverUp = %v, want %v", m.Name, m.NeverUp, makers[i].never)
		}
	}
	npcs := map[int32]NPC{
		1: {ID: 1, Type: "Monster", Level: 10, AggroRange: 300},
		2: {ID: 2, Type: "Monster", Level: 12, AggroRange: 300},
	}
	spots := (&Datapack{NPCs: npcs, Spawnlist: sl}).Spots()
	var names []string
	for _, s := range spots {
		names = append(names, s.Maker)
		for _, n := range s.Neighbors {
			if n.NPCID == 2 {
				t.Errorf("spot %s: a never-up maker's monsters are its neighbors", s.Maker)
			}
		}
	}
	// timed makes no spot for its spawn time; a Seven Signs maker makes one.
	want := []string{"boot", "woken", "chained", "othercase", "series", "singular", "script_woken", "event_param", "event_attr"}
	if !slices.Equal(names, want) {
		t.Errorf("spots %v, want %v", names, want)
	}
}

// TestShippedNeverUpMakers checks the never-up makers of a real datapack when
// BOT_DATAPACK_XML names its data/xml directory, and skips otherwise: the two
// of t21_244 whose set names makers that do not exist, and no level loses all
// its spots without them.
func TestShippedNeverUpMakers(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatalf("Load(%s): %v", dir, err)
	}
	var never []string
	all := &Spawnlist{}
	for _, m := range dp.Spawnlist.Makers {
		if m.NeverUp {
			never = append(never, m.Name)
		}
		c := *m
		c.NeverUp = false
		all.Makers = append(all.Makers, &c)
	}
	slices.Sort(never)
	if want := []string{"t21_244_00902", "t21_244_00904"}; !slices.Equal(never, want) {
		t.Errorf("never-up makers %v, want %v", never, want)
	}
	with := *dp
	with.Spawnlist = all
	levels := func(spots []Spot) (n [100]int) {
		for _, s := range spots {
			for l := s.MinLevel; l <= s.MaxLevel; l++ {
				n[l]++
			}
		}
		return n
	}
	before, after := levels(with.Spots()), levels(dp.Spots())
	for l := range before {
		if before[l] != after[l] {
			t.Logf("level %d: %d to %d spots", l, before[l], after[l])
		}
		if before[l] > 0 && after[l] == 0 {
			t.Errorf("level %d lost all its spots", l)
		}
	}
}

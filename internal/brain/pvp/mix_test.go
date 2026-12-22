package pvp

import (
	"maps"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// mixRig is a bot of class class with PvPPolicy.GearWeight weight, wired as the
// entry wires it.
func mixRig(t *testing.T, weight float64, class int32, z zones) *rig {
	t.Helper()
	r := newRig(t, botclient.PvPPolicy{GearWeight: weight}, z, Hooks{})
	r.p.Wire()
	r.w.Self.ClassID = class
	return r
}

// TestMixRows: the mix table (docs/pvp/model.md "Row table", "Tests"): a player
// seen 59 minutes ago counts, one seen 61 minutes ago does not, a bot-marked
// player never; nobody seen shares the rows of the bot's tier equally; a persona
// that gives PvP value no weight keeps no table.
func TestMixRows(t *testing.T) {
	row := func(id int32) MixRow {
		r, _ := charmodel.ClassRow(id, false)
		return MixRow{id, r}
	}
	tier := func(t int) map[MixRow]int {
		out := make(map[MixRow]int)
		for _, id := range charmodel.RowClasses(t) {
			r, _ := charmodel.OwnRow(id)
			out[MixRow{id, r}] = 1
		}
		return out
	}
	tests := []struct {
		name   string
		weight float64
		class  int32 // the bot's
		after  time.Duration
		want   map[MixRow]int
	}{
		{name: "Warrior seen 59 min ago, two Mystics 50: all count", weight: 0.5, after: 59 * time.Minute, want: map[MixRow]int{row(1): 1, row(10): 2}},
		{name: "Warrior seen 61 min ago: only the Mystics", weight: 0.5, after: 61 * time.Minute, want: map[MixRow]int{row(10): 2}},
		{name: "all seen over an hour ago, a base class: its tier's rows", weight: 0.5, after: 71 * time.Minute, want: tier(0)},
		{name: "all seen over an hour ago, a Knight: the first professions' rows", weight: 0.5, class: 4, after: 71 * time.Minute, want: tier(1)},
		{name: "all seen over an hour ago, a Hawkeye: the second professions' rows", weight: 0.5, class: 9, after: 71 * time.Minute, want: tier(2)},
		{name: "all seen over an hour ago, a Duelist: the second professions' rows", weight: 0.5, class: 88, after: 71 * time.Minute, want: tier(2)},
		{name: "GearWeight 0: no table", weight: 0, after: time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := mixRig(t, tt.weight, tt.class, zones{})
			r.feed(botclient.CharInfo{ObjectID: 0x1001, Name: "Wolf", ClassID: 1, Pos: Point{Y: 900}}, t0)
			r.feed(botclient.CharInfo{ObjectID: 0x1002, Name: "Owl", ClassID: 10, Pos: Point{Y: 900}}, at(9*time.Minute))
			r.feed(botclient.CharInfo{ObjectID: 0x1003, Name: "Lark", ClassID: 10, Pos: Point{Y: 900}}, at(9*time.Minute))
			r.feed(botclient.CharInfo{ObjectID: 0x1004, Name: "OwlBot", ClassID: 15, Pos: Point{Y: 900}}, at(9*time.Minute))
			// Any event ages the table.
			r.feed(botclient.DeleteObject{ObjectID: 0x7fff}, at(tt.after))
			if tt.weight == 0 {
				if len(r.p.mix.seen) != 0 {
					t.Fatalf("mix table %v, want none", r.p.mix.seen)
				}
				return
			}
			if got := r.p.MixRows(); !maps.Equal(got, tt.want) {
				t.Errorf("mix rows %v, want %v", got, tt.want)
			}
		})
	}
}

// TestMixVersion: the version moves when the rows may have (a player new to the
// table, or playing another class or row or under another name, or one aged
// out) and stays while a player is seen again unchanged, so the gear model's PvP
// side is made again only then.
func TestMixVersion(t *testing.T) {
	r := mixRig(t, 0.5, 0, zones{})
	foe := func(id, class int32) botclient.CharInfo {
		return botclient.CharInfo{ObjectID: id, Name: "Foe", ClassID: class, Pos: Point{Y: 900}}
	}
	steps := []struct {
		name  string
		ev    botclient.Event
		after time.Duration
		moved bool
	}{
		{name: "a mystic seen", ev: foe(0x1000, 10), moved: true},
		{name: "own HP only", ev: botclient.StatusUpdate{ObjectID: selfID, Set: botclient.StatusHP, HP: 7}, after: time.Minute},
		{name: "the mystic seen again", ev: foe(0x1000, 10), after: 2 * time.Minute},
		{name: "the mystic now a fighter", ev: foe(0x1000, 0), after: 3 * time.Minute, moved: true},
		{name: "a second fighter", ev: foe(0x1001, 0), after: 4 * time.Minute, moved: true},
		{name: "both aged out", ev: botclient.DeleteObject{ObjectID: 0x7fff}, after: 65 * time.Minute, moved: true},
	}
	last := r.p.MixVersion()
	for _, s := range steps {
		r.feed(s.ev, at(s.after))
		v := r.p.MixVersion()
		if moved := v != last; moved != s.moved {
			t.Errorf("%s: version moved %v, want %v", s.name, moved, s.moved)
		}
		last = v
	}
}

// TestMixShares: the shares of the mix rows, each of the players playing it, with
// the class template as the reference opponent in the row it plays; a class the
// travel map lacks is left out; none without a travel map.
func TestMixShares(t *testing.T) {
	class := datapack.Class{
		ID: 0, Parent: -1, STR: 40, CON: 40, DEX: 30, INT: 20, WIT: 20, MEN: 39,
		PAtk: 4, PDef: 80, MAtk: 6, MDef: 47, RunSpeed: 120,
		HPTable: []float64{100}, MPTable: []float64{50}, CPTable: []float64{50},
	}
	r := mixRig(t, 0.5, 0, zones{classes: map[int32]datapack.Class{0: class}})
	fighter, _ := charmodel.ClassRow(0, false)
	rows := map[MixRow]int{{0, fighter}: 3, {10, charmodel.Row{ID: "HM"}}: 5}
	got := r.p.MixShares(rows, 20)
	if len(got) != 1 || got[0].Share != 1 || got[0].Opponent.Row != fighter || got[0].Opponent.Level != 20 {
		t.Fatalf("shares %+v, want the fighter's alone, a whole share, at level 20", got)
	}
	r.cfg.Travel = nil
	if got := r.p.MixShares(rows, 20); got != nil {
		t.Errorf("shares %+v without a travel map, want none", got)
	}
}

// TestPvPRows: the engage estimate's PvP row table (docs/pvp/model.md "Row
// table"): per class with a row of its own, its damage, DOT and control steps
// against a player at the highest skill level its tree grants; a bow-paired
// second row keeps its own side's steps; a class without a row of its own adds
// none; empty without a travel map, built again when the bot's level changes.
func TestPvPRows(t *testing.T) {
	const (
		shot, blow, stun = int32(9311), int32(9312), int32(9313)
		th, hk, da       = int32(8), int32(9), int32(6)
	)
	grants := []datapack.SkillGrant{{ID: shot, Level: 1, MinLevel: 1}, {ID: blow, Level: 1, MinLevel: 1}, {ID: stun, Level: 1, MinLevel: 1}}
	z := zones{
		skills: map[datapack.SkillRef]datapack.Skill{
			{ID: shot, Level: 1}: {Name: "shot", Type: "PDAM", Power: 10},
			{ID: blow, Level: 1}: {Name: "blow", Type: "BLOW", Power: 20},
			{ID: stun, Level: 1}: {Name: "stun", Type: "STUN", Effects: []datapack.Effect{{Name: "Stun", Time: 9}}},
		},
		classes: map[int32]datapack.Class{th: {ID: th, Parent: 7, Skills: grants}, hk: {ID: hk, Parent: 7, Skills: grants}, da: {ID: da, Parent: 4, Skills: grants}},
	}
	r := mixRig(t, 0.5, 0, z)
	steps := []botclient.Step{{Skill: shot, Weapons: []string{"BOW"}}, {Skill: blow, Weapons: []string{"DAGGER"}}, {Skill: stun}}
	kits := []map[int32]botclient.ClassKit{{th: {PvP: steps}, hk: {PvP: steps}, da: {PvP: steps}}}
	names := func(t charmodel.RowTable, id string) (out []string) {
		for r, refs := range t {
			if r.ID == id {
				for _, s := range refs {
					out = append(out, s.Skill.Name)
				}
			}
		}
		return out
	}
	table := rowTable(r.cfg.Travel, kits, 40)
	if got := names(table, "TH"); len(got) != 2 || got[0] != "blow" || got[1] != "stun" {
		t.Errorf("TH steps %v, want blow stun", got)
	}
	if got := names(table, "HK"); len(got) != 2 || got[0] != "shot" || got[1] != "stun" {
		t.Errorf("HK steps %v, want shot stun", got)
	}
	if len(table) != 2 {
		t.Errorf("row table %d rows, want TH and HK only: a third profession has no row of its own", len(table))
	}
	if got := rowTable(nil, kits, 40); len(got) != 0 {
		t.Errorf("row table %v without a travel map, want none", got)
	}

	// The table is kept while the level holds and built again when it changes.
	r.w.Self.Level = 40
	r.p.rows, r.p.rowsLevel = charmodel.RowTable{{ID: "X"}: nil}, 40
	if got := r.p.PvPRows(); len(got) != 1 {
		t.Errorf("PvPRows at the level it was built for = %v, want it kept", got)
	}
	r.w.Self.Level = 41
	if got := r.p.PvPRows(); len(got) == 1 || r.p.rowsLevel != 41 {
		t.Errorf("PvPRows at level 41 = %v (built for %d), want the table made again", got, r.p.rowsLevel)
	}
}

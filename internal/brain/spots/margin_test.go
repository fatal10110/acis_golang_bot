package spots

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestSoloHealerMargin checks the margin a healer fits a spot by (FitMargin,
// #996), one row family a block: a human mystic of 15 (glass cannon 3.0), a
// Cleric of 25 (3.0) and an Orc Shaman of 25 (normal 2.0). Playing the support
// preset in no party and knowing its heal, it fits a spot that is not undead by
// 4.0; in a party, on an undead spot, in another preset or before its heal its
// row's margin holds, and a persona's SpotPolicy.Margin replaces the widening.
func TestSoloHealerMargin(t *testing.T) {
	plain := datapack.Spot{Monsters: []datapack.Mob{{NPCID: 20002, Count: 4}}}
	undead := datapack.Spot{Monsters: []datapack.Mob{{NPCID: 20001, Count: 4}}}
	support, farmer := true, false
	for _, row := range []struct {
		name         string
		class, level int32
		heal         int32
		margin       float64
	}{
		{"human mystic 15", 10, 15, 1011, 3},
		{"Cleric 25", 15, 25, 1011, 3},
		{"Orc Shaman 25", 50, 25, botclient.SkillChantLife, 2},
	} {
		for _, tt := range []struct {
			name string
			set  func(r *rig)
			spot datapack.Spot
			want float64
		}{
			{"solo on a plain spot", nil, plain, marginSoloHealer},
			{"solo on an undead spot", nil, undead, row.margin},
			{"in a party", func(r *rig) {
				r.w.Apply(botclient.CharInfo{ObjectID: 0x10000009, Name: "other"}, t0)
				r.w.Apply(botclient.PartySmallWindowAll{LeaderID: 0x10000009, Members: []botclient.PartyMember{{ObjectID: 0x10000009, HP: 100, MaxHP: 100}}}, t0)
			}, plain, row.margin},
			{"the farmer preset", func(r *rig) { r.cfg.SeatsHealer = &farmer }, plain, row.margin},
			{"no preset", func(r *rig) { r.cfg.SeatsHealer = nil }, plain, row.margin},
			{"its heal not known", func(r *rig) { r.w.Apply(botclient.SkillList{}, t0) }, plain, row.margin},
			{"SpotPolicy.Margin", func(r *rig) { r.p.Spots.Margin = 1.25 }, plain, 1.25},
			{"SpotPolicy.Margin below 0", func(r *rig) { r.p.Spots.Margin = -1 }, plain, -1},
		} {
			t.Run(row.name+"/"+tt.name, func(t *testing.T) {
				r := newRig(t, squire14, 0, &datapack.Datapack{NPCs: map[int32]datapack.NPC{20001: {Undead: true}}})
				r.w.Self.ClassID, r.w.Self.Level = row.class, row.level
				r.p.Role = botclient.RoleSupport
				r.cfg.SeatsHealer = &support
				r.w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{{ID: row.heal, Level: 1}}}, t0)
				if tt.set != nil {
					tt.set(r)
				}
				bd := r.built()
				if got := r.spots().FitMargin(&bd, &tt.spot); got != tt.want {
					t.Fatalf("FitMargin = %v, want %v", got, tt.want)
				}
			})
		}
	}
}

// TestFightMemo checks fx2's work (#1388): a pick asks a spot's odds once, the
// memo serves the rest, and it holds for the pick's instant only; outside a
// pick nothing is kept, and a pick inside a pick shares the outer one.
func TestFightMemo(t *testing.T) {
	r := newRig(t, squire14, 3, nil)
	s := r.spots()
	spot := &tiOrcs01
	first := func() [4]float64 {
		m, k, d, _ := s.PackOdds(spot, at(0))
		return [4]float64{m, k, d}
	}

	opened := s.openFights(at(0))
	if !opened || s.openFights(at(0)) {
		t.Fatal("the first open starts the memo and the nested one shares it")
	}
	a := first()
	for range 5 {
		if got := first(); got != a {
			t.Fatalf("odds %v, want the memoed %v", got, a)
		}
	}
	if s.visit.fights.computed != 1 {
		t.Errorf("%d fights computed in a pick asking six times, want 1", s.visit.fights.computed)
	}
	if _, _, _, ok := s.PackOdds(spot, at(time.Second)); !ok || s.visit.fights.computed != 1 {
		t.Errorf("a fight at another instant is not the pick's: %d memoed, want 1 still", s.visit.fights.computed)
	}
	runs := 0
	die := func() (float64, bool) { runs++; return 12, true }
	for range 3 {
		if got, ok := s.LowestDie(spot, 8, at(0), die); got != 12 || !ok {
			t.Fatalf("LowestDie = %v %v", got, ok)
		}
	}
	if runs != 1 {
		t.Errorf("lowest die computed %d times in a pick, want once", runs)
	}
	s.closeFights(false)
	if s.visit.fights == nil {
		t.Fatal("the nested pick closed the outer memo")
	}
	s.closeFights(opened)
	if s.visit.fights != nil {
		t.Fatal("the pick that opened the memo left it open")
	}
	s.LowestDie(spot, 8, at(0), die)
	if runs != 2 {
		t.Errorf("lowest die kept outside a pick: %d runs, want 2", runs)
	}
}

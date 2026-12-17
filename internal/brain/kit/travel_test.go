package kit

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/restart"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	trainerNPC    = int32(30001)
	noPageTrainer = int32(32098) // botclient's noSkillPage: never a bot's trainer
	undeadNPC     = int32(20002)
	livingNPC     = int32(20001)
	chargeSkill   = int32(50)
)

// smallTravelMap is a travel map built from a small datapack: two NPCs that
// teach orcMystic (one of them with no skill page), an undead and a living
// monster, and a charging skill with 3 charges at level 2.
func smallTravelMap() *botclient.TravelMap {
	dp := &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{},
		Restarts:  &restart.Table{},
		NPCs: map[int32]datapack.NPC{
			trainerNPC:    {TeachTo: []int32{orcMystic}},
			noPageTrainer: {TeachTo: []int32{orcMystic}},
			undeadNPC:     {Undead: true},
			livingNPC:     {},
		},
		Skills: map[datapack.SkillRef]datapack.Skill{
			{ID: chargeSkill, Level: 2}: {ID: chargeSkill, MaxCharges: 3},
			{ID: chargeSkill, Level: 1}: {ID: chargeSkill, MaxCharges: 1},
		},
	}
	return botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
}

// TestBuildCacheTrainers checks the class's trainers come from the travel
// map for a persona with a role, without the trainer that has no skill page,
// and a persona with no role gets none.
func TestBuildCacheTrainers(t *testing.T) {
	cfg := &botclient.BrainConfig{Travel: smallTravelMap()}
	p := botclient.DefaultPersona()
	var c BuildCache
	if got := c.Get(orcMystic, 7, &p, cfg).Kit.Trainers; !slices.Equal(got, []int32{trainerNPC}) {
		t.Errorf("trainers of a persona with a role = %v, want [%d]", got, trainerNPC)
	}
	if got := c.Get(orcShaman, 20, &p, cfg).Kit.Trainers; got != nil {
		t.Errorf("trainers of a class nobody teaches = %v, want none", got)
	}
	p.Role = botclient.RoleNone
	if got := c.Get(orcMystic, 7, &p, cfg).Kit.Trainers; got != nil {
		t.Errorf("trainers of a persona with no role = %v, want none", got)
	}
}

// TestFillStepStateTravel checks the two reads FillStepState makes of the
// travel map: the most charges of a ChargeToMax step's skill at the level
// the bot knows it, and whether the target is an undead NPC.
func TestFillStepStateTravel(t *testing.T) {
	travel := smallTravelMap()
	w := fillWorld(t)
	w.Apply(botclient.SkillList{Skills: []botclient.KnownSkill{{ID: chargeSkill, Level: 2}}}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: 4, NPCID: undeadNPC, Pos: botclient.Point{X: 100}, Attackable: true}, t0)
	w.Apply(botclient.NPCInfo{ObjectID: 5, NPCID: livingNPC, Pos: botclient.Point{X: 100}, Attackable: true}, t0)
	charge := []botclient.Step{{Skill: chargeSkill, ChargeToMax: true}}
	plain := []botclient.Step{{Skill: 11}}

	if st := FillStepState(w, travel, StepFeed{}, 2, charge, t0); st.MaxCharges != 3 {
		t.Errorf("MaxCharges with a ChargeToMax step = %d, want 3 (level 2)", st.MaxCharges)
	}
	if st := FillStepState(w, travel, StepFeed{}, 2, plain, t0); st.MaxCharges != 0 {
		t.Errorf("MaxCharges with no ChargeToMax step = %d, want 0", st.MaxCharges)
	}
	if st := FillStepState(w, nil, StepFeed{}, 2, charge, t0); st.MaxCharges != 0 {
		t.Errorf("MaxCharges with no travel map = %d, want 0", st.MaxCharges)
	}
	for _, tc := range []struct {
		name string
		id   int32
		want bool
	}{
		{"an undead NPC", 4, true},
		{"a living NPC", 5, false},
		{"a player", 3, false},
	} {
		if st := FillStepState(w, travel, StepFeed{}, tc.id, plain, t0); st.Undead != tc.want {
			t.Errorf("%s: Undead = %v, want %v", tc.name, st.Undead, tc.want)
		}
	}
}

package combat

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/restart"
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	weakShot   = int32(101)
	strongShot = int32(56)
	soulshotNG = int32(1835)
	openShot   = int32(9000)
	spiritshot = int32(2509)
	openSpell  = int32(9001)
)

// orderMap is a travel map whose template 20001 has maxHP HP and physical
// skills, strongShot of twice weakShot's damage (388 and 194 on it at the
// rig's 200 P.Atk, 523 and 329 with a soulshot), openShot as weakShot, and a
// soulshot.
func orderMap(maxHP float64) *botclient.TravelMap {
	// The template's stats scale its base HP.
	mob, _ := orderDatapack(1000).MonsterOf(20001)
	return orderDatapack(maxHP * 1000 / mob.MaxHP)
}

func orderDatapack(hp float64) *botclient.TravelMap {
	shot := func(id int32, power float64) datapack.Skill {
		return datapack.Skill{ID: id, Type: "PDAM", Power: power, HitTime: time.Second, ReuseDelay: 13 * time.Second, MPConsume: 10, CastRange: 600}
	}
	return botclient.NewTravelMap(&datapack.Datapack{
		Restarts: &restart.Table{}, Spawnlist: &datapack.Spawnlist{},
		NPCs: map[int32]datapack.NPC{20001: {Type: "Monster", Level: 30, Combat: datapack.Combat{HP: hp, PDef: 100, MDef: 100}}},
		Skills: map[datapack.SkillRef]datapack.Skill{
			{ID: weakShot, Level: 1}:   shot(weakShot, 100),
			{ID: strongShot, Level: 1}: shot(strongShot, 400),
			{ID: openShot, Level: 1}:   shot(openShot, 100),
			{ID: openSpell, Level: 1}:  {ID: openSpell, Type: "MDAM", Magic: true, Power: 18, HitTime: time.Second, ReuseDelay: 13 * time.Second, CastRange: 600},
		},
		EtcItems: map[int32]datapack.EtcItem{
			soulshotNG: {ID: soulshotNG, Kind: datapack.EtcSoulshot},
			spiritshot: {ID: spiritshot, Kind: datapack.EtcSpiritshot},
		},
	}, botclient.SupplyConfig{})
}

// orderRig is a Rogue fighting the monster of orderMap(hp) with the switch
// on.
func orderRig(t testing.TB, hp float64) *rig {
	p := &botclient.Persona{BlacklistFor: time.Minute, AttackOrder: true}
	r := newRig(t, nil, Point{}, p, orderMap(hp), Hooks{})
	r.w.Self.ClassID, r.w.Self.Level = 7, 30
	r.w.Self.PAtk, r.w.Self.PAtkSpd = 200, 333
	r.w.Self.MAtk, r.w.Self.CastSpd = 100, 333
	r.mob(mobID, Point{X: 100})
	r.w.Target = mobID
	r.know(weakShot, strongShot, openShot, openSpell)
	return r
}

func skillsOf(rot []botclient.Step) []int32 {
	out := make([]int32, len(rot))
	for i, s := range rot {
		out[i] = s.Skill
	}
	return out
}

// charged turns auto use on for a stack of each of the shots ids.
func charged(ids ...int32) func(r *rig) {
	return func(r *rig) {
		r.w.Inventory.Items, r.w.Inventory.AutoShots = map[int32]botclient.Item{}, map[int32]bool{}
		for i, id := range ids {
			r.w.Inventory.Items[int32(i+1)] = botclient.Item{ObjectID: int32(i + 1), TemplateID: id, Count: 10}
			r.w.Inventory.AutoShots[id] = true
		}
	}
}

// TestOrderAgainst checks the attack order chosen per monster (#1605): the
// step that kills sooner goes first among the steps that may lead, and the
// row stays as it is wherever the model has nothing to say.
func TestOrderAgainst(t *testing.T) {
	row := []botclient.Step{{Skill: weakShot}, {Skill: strongShot}}
	for _, tt := range []struct {
		name  string
		hp    float64
		rot   []botclient.Step
		setup func(r *rig)
		want  []int32
	}{
		{"the strong one kills at once", 300, row, nil, []int32{strongShot, weakShot}},
		{"both are needed either way", 500, row, nil, []int32{weakShot, strongShot}},
		{"no steps", 300, nil, nil, []int32{}},
		{"switch off", 300, row, func(r *rig) { r.p.AttackOrder = false }, []int32{weakShot, strongShot}},
		{"a player", 300, row, func(r *rig) { r.w.Objects[mobID].Kind = botclient.KindPlayer }, []int32{weakShot, strongShot}},
		{"no object", 300, row, func(r *rig) { delete(r.w.Objects, mobID) }, []int32{weakShot, strongShot}},
		{"a class without an ordered row", 300, row, func(r *rig) { r.w.Self.ClassID = 8 }, []int32{weakShot, strongShot}},
		{"no template", 300, row, func(r *rig) { r.w.Objects[mobID].NPCID = 777 }, []int32{weakShot, strongShot}},
		{"no travel map", 300, row, func(r *rig) { r.c.travel = nil }, []int32{weakShot, strongShot}},
		{"over the MP reserve", 300, row, func(r *rig) { r.build.Thresholds.MPReserve = 95 }, []int32{weakShot, strongShot}},
		{"no soulshot, both are needed", 450, row, nil, []int32{weakShot, strongShot}},
		{"a charged soulshot, the strong one kills at once", 450, row, charged(soulshotNG), []int32{strongShot, weakShot}},
		{"a spiritshot is no soulshot", 450, row, charged(spiritshot), []int32{weakShot, strongShot}},
		{"charges held", 300, []botclient.Step{{Skill: weakShot}, {Skill: strongShot, Charges: 2}}, func(r *rig) { r.w.Self.Charges = 2 }, []int32{strongShot, weakShot}},
		{"charges short", 300, []botclient.Step{{Skill: weakShot}, {Skill: strongShot, Charges: 2}}, nil, []int32{weakShot, strongShot}},
		{
			"the opener is played before the lead", 500,
			[]botclient.Step{{Skill: 7, Target: botclient.TargetSelf}, {Skill: openShot, Opener: true}, {Skill: weakShot}, {Skill: strongShot}},
			nil,
			[]int32{7, openShot, strongShot, weakShot},
		},
		{"the persona's own attack skills", 300, row, func(r *rig) { r.p.AttackSkills = []int32{weakShot, strongShot} }, []int32{weakShot, strongShot}},
		// The spell opens: without a spiritshot it leaves the target HP only
		// the strong one takes at once, with a shot on it the weak one would.
		{
			"a soulshot does not charge a spell", 500,
			[]botclient.Step{{Skill: openSpell, Opener: true}, {Skill: weakShot}, {Skill: strongShot}},
			charged(soulshotNG),
			[]int32{openSpell, strongShot, weakShot},
		},
		{
			"a spiritshot charges a spell", 500,
			[]botclient.Step{{Skill: openSpell, Opener: true}, {Skill: weakShot}, {Skill: strongShot}},
			charged(soulshotNG, spiritshot),
			[]int32{openSpell, weakShot, strongShot},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := orderRig(t, tt.hp)
			if tt.setup != nil {
				tt.setup(r)
			}
			given := slices.Clone(tt.rot)
			if got := skillsOf(r.c.orderAgainst(mobID, tt.rot)); !slices.Equal(got, tt.want) {
				t.Errorf("order %v, want %v", got, tt.want)
			}
			if !slices.Equal(skillsOf(tt.rot), skillsOf(given)) {
				t.Errorf("the kit's rotation was changed to %v", skillsOf(tt.rot))
			}
		})
	}
}

// TestOrderKept checks the order is chosen once a target and rotation, chosen
// again once the target died or left or the build's rotation is another, and
// that the kept one costs no allocation.
func TestOrderKept(t *testing.T) {
	r := orderRig(t, 300)
	row := []botclient.Step{{Skill: weakShot}, {Skill: strongShot}}
	led := []int32{strongShot, weakShot}
	check := func(name string, rot []botclient.Step, want []int32) {
		t.Helper()
		if got := skillsOf(r.c.orderAgainst(mobID, rot)); !slices.Equal(got, want) {
			t.Fatalf("%s: order %v, want %v", name, got, want)
		}
	}
	check("first", row, led)
	// The object's template is read only when the order is chosen.
	r.w.Objects[mobID].NPCID = 777
	check("kept", row, led)
	if n := testing.AllocsPerRun(100, func() { r.c.orderAgainst(mobID, row) }); n != 0 {
		t.Errorf("the kept order allocates %v times", n)
	}
	r.c.ForgetOnce(mob2ID)
	check("another died", row, led)
	r.c.ForgetOnce(mobID)
	check("forgotten", row, []int32{weakShot, strongShot})
	r.w.Objects[mobID].NPCID = 20001
	// Kept too: nothing led is a choice.
	check("kept as the row", row, []int32{weakShot, strongShot})
	check("another rotation", slices.Clone(row), led)
	check("a longer one", append(slices.Clone(row), botclient.Step{Skill: 9}), []int32{strongShot, weakShot, 9})
	longer := []botclient.Step{{Skill: weakShot}, {Skill: strongShot}, {Skill: 9}}
	check("its head alone", longer[:1], []int32{weakShot})
	check("then all of it", longer, []int32{strongShot, weakShot, 9})
	// Another target chooses its own.
	r.mob(mob2ID, Point{X: 200})
	r.w.Objects[mob2ID].NPCID = 777
	if got := skillsOf(r.c.orderAgainst(mob2ID, longer)); !slices.Equal(got, []int32{weakShot, strongShot, 9}) {
		t.Errorf("another target: order %v", got)
	}
}

// TestFightLeads checks the fight casts the step the order leads with.
func TestFightLeads(t *testing.T) {
	r := orderRig(t, 300)
	r.build.Kit.Rotation = []botclient.Step{{Skill: weakShot}, {Skill: strongShot}}
	if a := r.c.Fight(mobID, at(time.Second)); a.Kind() != botclient.ActCast || a.Skill() != strongShot {
		t.Errorf("Fight = kind %v skill %d, want a cast of %d", a.Kind(), a.Skill(), strongShot)
	}
}

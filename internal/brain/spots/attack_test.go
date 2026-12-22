package spots

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The classes and skills of the sustain tests (kits_second.go, kits_nukers.go,
// kits_profession.go): the rows whose rotation opens with a drain gated on the
// bot's own HP.
const (
	classSorcerer      int32 = 12
	classPhantomRanger int32 = 37
	classSpellhowler   int32 = 40

	skillProminence   int32 = 1230
	skillHurricane    int32 = 1239
	skillStunningShot int32 = 101
)

// sustainSkills are the skills of the sustain-step tests, each at level 1: the
// drains the sorcerer, the spellhowler and the phantom ranger cast under their
// own HP gate (SelfHPBelow), and the attacks they kill with.
var sustainSkills = map[int32]datapack.Skill{
	botclient.SkillVampiricTouch: {Type: "DRAIN", OperateType: "ACTIVE", Power: 40, HitTime: 4 * time.Second, ReuseDelay: 12 * time.Second, MPConsume: 30},
	botclient.SkillVampiricClaw:  {Type: "DRAIN", OperateType: "ACTIVE", Power: 45, HitTime: 4 * time.Second, ReuseDelay: 10 * time.Second, MPConsume: 30},
	botclient.SkillDrainHealth:   {Type: "DRAIN", OperateType: "ACTIVE", Power: 50, HitTime: 2 * time.Second, ReuseDelay: 13 * time.Second, MPConsume: 29},
	skillProminence:              {Type: "MDAM", OperateType: "ACTIVE", Power: 52, HitTime: 4 * time.Second, ReuseDelay: 6 * time.Second, MPInitialConsume: 7, MPConsume: 28},
	skillHurricane:               {Type: "MDAM", OperateType: "ACTIVE", Power: 52, HitTime: 4 * time.Second, ReuseDelay: 6 * time.Second, MPInitialConsume: 7, MPConsume: 28},
	skillStunningShot:            {Type: "PDAM", OperateType: "ACTIVE", Power: 1200, HitTime: 2 * time.Second, ReuseDelay: 13 * time.Second, MPInitialConsume: 9, MPConsume: 35},
}

// sustainNuke and sustainShot are Prominence's (or Hurricane's) and Stunning
// Shot's attacks in sustainSkills, each cast's MP its initial plus its consume.
// The shot is a physical skill: it carries its critical rate (0 here).
var (
	sustainNuke = charmodel.Attack{Magic: true, Power: 52, HitTime: 4 * time.Second, Reuse: 6 * time.Second, MPCost: 35}
	sustainShot = charmodel.Attack{Power: 1200, HitTime: 2 * time.Second, Reuse: 13 * time.Second, MPCost: 44}
)

// sustainCases are the rows whose rotation opens with a sustain step and the
// attack each kills with, knowing known (#712): SN's Prominence past Vampiric
// Touch under 60 % HP, SH's Hurricane past Vampiric Claw and Touch, PR's
// Stunning Shot past Drain Health under 60 %; one that knows only its sustain
// step melees.
var sustainCases = []struct {
	name  string
	class int32
	known []int32
	want  charmodel.Attack
	skill bool
}{
	{"SN: Prominence, not Vampiric Touch", classSorcerer, []int32{botclient.SkillVampiricTouch, skillProminence}, sustainNuke, true},
	{"SH: Hurricane, not Vampiric Claw or Touch", classSpellhowler, []int32{botclient.SkillVampiricClaw, botclient.SkillVampiricTouch, skillHurricane}, sustainNuke, true},
	{"PR: Stunning Shot, not Drain Health", classPhantomRanger, []int32{botclient.SkillDrainHealth, skillStunningShot}, sustainShot, true},
	{"SN knowing only Vampiric Touch: melee", classSorcerer, []int32{botclient.SkillVampiricTouch}, charmodel.Attack{}, false},
	{"PR knowing only Drain Health: melee", classPhantomRanger, []int32{botclient.SkillDrainHealth}, charmodel.Attack{}, false},
}

// sustainRig is a level 40 Damage bot of class knowing known, its travel map
// holding sustainSkills (nil for none).
func sustainRig(t *testing.T, class int32, known []int32, skills map[int32]datapack.Skill) *rig {
	t.Helper()
	dp := &datapack.Datapack{Skills: map[datapack.SkillRef]datapack.Skill{}}
	for id, sk := range skills {
		dp.Skills[datapack.SkillRef{ID: id, Level: 1}] = sk
	}
	r := newRig(t, squire6, 0, dp)
	r.w.Self.ClassID, r.w.Self.Level = class, 40
	r.p.Role = botclient.RoleDamage
	for _, id := range known {
		r.w.Skills[id] = botclient.KnownSkill{ID: id, Level: 1}
	}
	return r
}

// TestSpotAttackSkipsSustainSteps checks that the solo spot fit (spotAttack)
// times the attack the gear model does (#676): a step gated on the bot's own HP
// is passed over, so the fit times Prominence, Hurricane and Stunning Shot, and
// a bot knowing only its sustain step is priced by its melee (#712).
func TestSpotAttackSkipsSustainSteps(t *testing.T) {
	for _, tt := range sustainCases {
		t.Run(tt.name, func(t *testing.T) {
			r := sustainRig(t, tt.class, tt.known, sustainSkills)
			bd := r.built()
			a, ok, priced := r.spots().spotAttack(&bd)
			if a != tt.want || ok != tt.skill || !priced {
				t.Errorf("spotAttack = %+v, %v, %v; want %+v, %v, priced", a, ok, priced, tt.want, tt.skill)
			}
		})
	}
}

// TestSpotAttackSustainUnpriced checks spotAttack without a travel map (as
// TestLiveFarmMage's brain): a known attack step leaves the fit unpriced, to
// the level, but a sustain step alone does not, as the bot melees until hurt.
func TestSpotAttackSustainUnpriced(t *testing.T) {
	for _, tt := range []struct {
		name   string
		known  []int32
		priced bool
	}{
		{"Vampiric Touch and Prominence: unpriced", []int32{botclient.SkillVampiricTouch, skillProminence}, false},
		{"only Vampiric Touch: melee, priced", []int32{botclient.SkillVampiricTouch}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := sustainRig(t, classSorcerer, tt.known, sustainSkills)
			r.cfg.Travel = nil
			bd := r.built()
			if a, ok, priced := r.spots().spotAttack(&bd); ok || priced != tt.priced {
				t.Errorf("spotAttack = %+v, %v, %v; want no attack, priced %v", a, ok, priced, tt.priced)
			}
		})
	}
}

// TestKillAttack holds the attack a rotation step kills with and the steps it
// passes over: a sustain step, an undead-only one, a skill that deals no
// damage (no power, a buff's type). A physical skill carries its critical rate,
// a blow its landing rate too; a magic skill neither; each cast costs its
// initial MP and its consume.
func TestKillAttack(t *testing.T) {
	timed := func(a charmodel.Attack, sk datapack.Skill) charmodel.Attack { return a.Timed(sk) }
	pdam := datapack.Skill{Type: "PDAM", Power: 100, HitTime: time.Second, ReuseDelay: 3 * time.Second, BaseCritRate: 8, MPInitialConsume: 2, MPConsume: 5}
	blow := datapack.Skill{Type: "BLOW", Power: 300, HitTime: time.Second, ReuseDelay: 4 * time.Second, BaseCritRate: 40, BaseLandRate: 20, MPConsume: 9}
	nuke := datapack.Skill{Type: "MDAM", Power: 60, HitTime: 3 * time.Second, ReuseDelay: 5 * time.Second, MPInitialConsume: 4, MPConsume: 21}
	drain := datapack.Skill{Type: "DRAIN", Power: 30, HitTime: 2 * time.Second, MPConsume: 11}
	for _, tt := range []struct {
		name string
		st   botclient.Step
		sk   datapack.Skill
		want charmodel.Attack
		ok   bool
	}{
		{
			"a physical skill: its critical rate",
			botclient.Step{},
			pdam,
			timed(charmodel.Attack{Power: 100, MPCost: 7, CritRate: 8}, pdam), true,
		},
		{
			"a blow: its critical and landing rates",
			botclient.Step{},
			blow,
			timed(charmodel.Attack{Power: 300, MPCost: 9, Blow: true, CritRate: 40, LandRate: 20}, blow), true,
		},
		{
			"a magic skill: no rates",
			botclient.Step{},
			nuke,
			timed(charmodel.Attack{Magic: true, Power: 60, MPCost: 25}, nuke), true,
		},
		{
			"a drain casts as magic",
			botclient.Step{},
			drain,
			timed(charmodel.Attack{Magic: true, Power: 30, MPCost: 11}, drain), true,
		},
		{"a sustain step is passed over", botclient.Step{SelfHPBelow: 60}, drain, charmodel.Attack{}, false},
		{"an undead-only step is passed over", botclient.Step{Undead: true}, nuke, charmodel.Attack{}, false},
		{"no power", botclient.Step{}, datapack.Skill{Type: "PDAM"}, charmodel.Attack{}, false},
		{"a skill that deals no damage", botclient.Step{}, datapack.Skill{Type: "BUFF", Power: 10}, charmodel.Attack{}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := killAttack(tt.st, tt.sk)
			if got != tt.want || ok != tt.ok {
				t.Errorf("killAttack = %+v, %v; want %+v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

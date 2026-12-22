package spots

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// t0 is the fixed start of every test's clock; no test waits on the wall
// clock.
var t0 = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

func at(d time.Duration) time.Time { return t0.Add(d) }

const (
	selfID = int32(0x10000001)
	// lesserHealing is the Lesser Healing Potion (skill 2031: 16 HP every 2
	// seconds, 7 times).
	lesserHealing int32 = 1060
	// toadNPC is the template of the fixture's giant toads.
	toadNPC int32 = 20000
)

// The combat stats of the monsters the fixture's packs hold (npcs
// 20000-20999.xml).
var (
	werewolfHunter    = datapack.Combat{HP: 163, PAtk: 21, PDef: 55, AtkSpd: 247.42, Crit: 1, STR: 40, CON: 43, DEX: 30}
	werewolfChieftain = datapack.Combat{HP: 199, PAtk: 25.2, PDef: 60, AtkSpd: 247.42, Crit: 1, STR: 40, CON: 43, DEX: 30}
	goblinScout       = datapack.Combat{HP: 125, PAtk: 15.12, PDef: 55, AtkSpd: 247.42, Crit: 1, STR: 40, CON: 43, DEX: 30}
	orcFighter        = datapack.Combat{HP: 163, PAtk: 18.48, PDef: 61, AtkSpd: 247.42, Crit: 4, STR: 40, CON: 43, DEX: 30}
	orcLieutenant     = datapack.Combat{HP: 185, PAtk: 19.32, PDef: 70, AtkSpd: 247.42, Crit: 4, STR: 40, CON: 43, DEX: 30}
	giantToad         = datapack.Combat{HP: 80, PAtk: 10.92, PDef: 48, AtkSpd: 247.42, Crit: 8, STR: 40, CON: 43, DEX: 30}
)

// The pack spots of #294 (spawnlist 16_25.xml, 17_25.xml): the werewolves of
// gludio31_1625_10m1 that killed a level 14 fighter, the orcs of
// gludio31_1625_01m1 it farmed until its potions ran out, and the toads of
// gludio32_1725_27m1 and gludio32_1725_28m1 a level 6 one farms.
var (
	tiWolves = datapack.Spot{
		MinLevel: 10, MaxLevel: 12, AggroLevel: 12, Aggressive: 10, AggroRange: 1000, ClanRange: 300, RunSpeed: 118.8, Area: 1.08e7,
		Mobs: []datapack.Mob{{Level: 10, Count: 5, Combat: werewolfHunter}, {Level: 12, Count: 5, Combat: werewolfChieftain}},
	}
	tiOrcs01 = datapack.Spot{
		MinLevel: 8, MaxLevel: 11, AggroLevel: 11, Aggressive: 11, AggroRange: 1000, ClanRange: 300, RunSpeed: 108.9, Area: 1.297e7,
		Mobs: []datapack.Mob{{Level: 8, Count: 3, Combat: goblinScout}, {Level: 10, Count: 4, Combat: orcFighter}, {Level: 11, Count: 4, Combat: orcLieutenant}},
	}
	tiToads27 = datapack.Spot{
		MinLevel: 5, MaxLevel: 5, AggroLevel: 5, Aggressive: 5, AggroRange: 1000, ClanRange: 300, RunSpeed: 99, Area: 3.15e6,
		Mobs: []datapack.Mob{{Level: 5, Count: 5, Combat: giantToad}},
	}
)

// squire is a human fighter (class 0, row HF, margin 2) of level in Squire's
// Sword, Shirt and Pants, as its UserInfo carries it, unbuffed.
type squire struct {
	level, pAtk, pDef, evasion, accuracy, atkSpd, maxHP int32
}

var (
	squire14 = squire{level: 14, pAtk: 7, pDef: 99, evasion: 46, accuracy: 46, atkSpd: 416, maxHP: 520}
	hurt14   = squire{level: 14, pAtk: 7, pDef: 86, evasion: 46, accuracy: 46, atkSpd: 416, maxHP: 385}
	squire6  = squire{level: 6, pAtk: 6, pDef: 79, evasion: 38, accuracy: 38, atkSpd: 416, maxHP: 221}
	weak6    = squire{level: 6, pAtk: 2, pDef: 42, evasion: -1, accuracy: -1, atkSpd: 170, maxHP: 221}
)

// rig is one bot's spots over a fixture: the world, the persona, the
// configuration and the hooks the test sets before it calls the value.
type rig struct {
	t     *testing.T
	w     *botclient.World
	p     *botclient.Persona
	cfg   *botclient.BrainConfig
	hooks Hooks
	build kit.BuildCache
	// s is built by value on first use, so a test sets hooks first.
	s *Spots
}

// newRig is a bot of the default persona, a squire carrying potions Lesser
// Healing Potions, playing spots on a travel map built from dp.
func newRig(t *testing.T, sq squire, potions int32, dp *datapack.Datapack, spots ...datapack.Spot) *rig {
	t.Helper()
	p := botclient.DefaultPersona()
	p.IdleChance = 0
	p.Potions = []int32{lesserHealing}
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: selfID}, t0)
	self := &w.Self
	self.Level, self.PAtk, self.PDef, self.Evasion, self.Accuracy, self.PAtkSpd = sq.level, sq.pAtk, sq.pDef, sq.evasion, sq.accuracy, sq.atkSpd
	self.HP, self.MaxHP = sq.maxHP, sq.maxHP
	if potions > 0 {
		w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000011, TemplateID: lesserHealing, Count: potions}}}, t0)
	}
	if dp == nil {
		dp = &datapack.Datapack{}
	}
	if dp.Spawnlist == nil {
		dp.Spawnlist = &datapack.Spawnlist{}
	}
	if dp.EtcItems == nil {
		dp.EtcItems = map[int32]datapack.EtcItem{}
	}
	if dp.Skills == nil {
		dp.Skills = map[datapack.SkillRef]datapack.Skill{}
	}
	dp.EtcItems[lesserHealing] = datapack.EtcItem{Kind: datapack.EtcPotion, Skills: []datapack.SkillRef{{ID: 2031, Level: 1}}}
	dp.Skills[datapack.SkillRef{ID: 2031, Level: 1}] = datapack.Skill{Effects: []datapack.Effect{{Name: "HealOverTime", StackType: botclient.HpRecover, Value: 16, Count: 7, Time: 2}}}
	cfg := &botclient.BrainConfig{Persona: p, Travel: botclient.NewTravelMap(dp, botclient.SupplyConfig{}), Spots: botclient.NewSpotRegistry(spots, 1)}
	r := &rig{t: t, w: w, p: &cfg.Persona, cfg: cfg}
	*r.p = p
	return r
}

// spots is the value of the rig, built on the first call. Its profile is the
// squire's stats as UserInfo reports them.
func (r *rig) spots() *Spots {
	if r.s != nil {
		return r.s
	}
	if r.hooks.Profile == nil {
		r.hooks.Profile = r.spotsProfile
	}
	r.s = New(Deps{
		World: r.w, Persona: r.p, Cfg: r.cfg, Hooks: r.hooks,
		Build: func() facts.Build { return r.build.Get(r.w.Self.ClassID, r.w.Self.Level, r.p, r.cfg) },
	})
	return r.s
}

// built is the bot's build now.
func (r *rig) built() facts.Build {
	return r.build.Get(r.w.Self.ClassID, r.w.Self.Level, r.p, r.cfg)
}

// spotsProfile is the squire's stats as UserInfo reports them.
func (r *rig) spotsProfile() charmodel.Profile {
	self := &r.w.Self
	return charmodel.Profile{
		MaxHP: float64(self.MaxHP), PAtk: float64(self.PAtk), PAtkSpd: float64(self.PAtkSpd),
		Accuracy: float64(self.Accuracy), Evasion: float64(self.Evasion), PDef: float64(self.PDef),
	}
}

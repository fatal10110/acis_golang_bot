package death

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const lesserHealing int32 = 1060

// The packs of the spots' own fixtures (#294): the werewolves that killed a
// level 14 squire, and the toads a level 6 one farms, with their combat stats.
var (
	werewolfHunter    = datapack.Combat{HP: 163, PAtk: 21, PDef: 55, AtkSpd: 247.42, Crit: 1, STR: 40, CON: 43, DEX: 30}
	werewolfChieftain = datapack.Combat{HP: 199, PAtk: 25.2, PDef: 60, AtkSpd: 247.42, Crit: 1, STR: 40, CON: 43, DEX: 30}
	giantToad         = datapack.Combat{HP: 80, PAtk: 10.92, PDef: 48, AtkSpd: 247.42, Crit: 8, STR: 40, CON: 43, DEX: 30}

	wolvesPack = []datapack.Mob{{Level: 10, Count: 5, Combat: werewolfHunter}, {Level: 12, Count: 5, Combat: werewolfChieftain}}
	toadsPack  = []datapack.Mob{{Level: 5, Count: 5, Combat: giantToad}}
)

func wolvesSpot() datapack.Spot {
	return datapack.Spot{
		Maker: "wolves", MinLevel: 10, MaxLevel: 12, AggroLevel: 12, Aggressive: 10, AggroRange: 1000, ClanRange: 300,
		RunSpeed: 118.8, Area: 1.08e7, Mobs: wolvesPack,
	}
}

func toadsSpot() datapack.Spot {
	return datapack.Spot{
		Maker: "toads", MinLevel: 5, MaxLevel: 5, AggroLevel: 5, Aggressive: 5, AggroRange: 1000, ClanRange: 300,
		RunSpeed: 99, Area: 3.15e6, Mobs: toadsPack,
	}
}

// squire is a human fighter (class 0, margin 2) of level 14 or 6 as its
// UserInfo carries it, unbuffed.
type squire struct {
	level, pAtk, pDef, evasion, accuracy, atkSpd, maxHP int32
}

var (
	squire14 = squire{level: 14, pAtk: 7, pDef: 99, evasion: 46, accuracy: 46, atkSpd: 416, maxHP: 520}
	weak6    = squire{level: 6, pAtk: 2, pDef: 42, evasion: -1, accuracy: -1, atkSpd: 170, maxHP: 221}
)

// judgeRig is a bot of the default persona and the squire's stats, carrying
// potions Lesser Healing Potions, whose Death has a real spots value to judge
// a fight by (the breaker held after one death to a monster no spot below
// spawns).
func judgeRig(t *testing.T, sq squire, potions int32, set func(*rig)) *rig {
	t.Helper()
	r := newRig(t)
	p := botclient.DefaultPersona()
	p.IdleChance = 0
	p.Potions = []int32{lesserHealing}
	r.cfg.Persona = p
	r.persona = &r.cfg.Persona
	r.persona.Spots.DeathWindow, r.persona.Spots.DeathRun = time.Hour, 1
	self := &r.w.Self
	self.Level, self.ClassID, self.PAtk, self.PDef = sq.level, 0, sq.pAtk, sq.pDef
	self.Evasion, self.Accuracy, self.PAtkSpd, self.HP, self.MaxHP = sq.evasion, sq.accuracy, sq.atkSpd, sq.maxHP, sq.maxHP
	if potions > 0 {
		r.w.Apply(botclient.ItemList{Items: []botclient.Item{{ObjectID: 0x30000011, TemplateID: lesserHealing, Count: potions}}}, t0)
	}
	dp := &datapack.Datapack{
		Spawnlist: &datapack.Spawnlist{},
		EtcItems:  map[int32]datapack.EtcItem{lesserHealing: {Kind: datapack.EtcPotion, Skills: []datapack.SkillRef{{ID: 2031, Level: 1}}}},
		Skills: map[datapack.SkillRef]datapack.Skill{
			{ID: 2031, Level: 1}: {Effects: []datapack.Effect{{Name: "HealOverTime", StackType: botclient.HpRecover, Value: 16, Count: 7, Time: 2}}},
		},
	}
	r.cfg.Travel = botclient.NewTravelMap(dp, botclient.SupplyConfig{})
	var cache kit.BuildCache
	r.build = func() facts.Build { return cache.Get(r.w.Self.ClassID, r.w.Self.Level, r.persona, r.cfg) }
	if set != nil {
		set(r)
	}
	r.spots = spots.New(spots.Deps{
		World: r.w, Persona: r.persona, Cfg: r.cfg, Build: r.build,
		Hooks: spots.Hooks{Profile: func() charmodel.Profile {
			s := &r.w.Self
			return charmodel.Profile{
				MaxHP: float64(s.MaxHP), PAtk: float64(s.PAtk), PAtkSpd: float64(s.PAtkSpd),
				Accuracy: float64(s.Accuracy), Evasion: float64(s.Evasion), PDef: float64(s.PDef),
			}
		}},
	})
	r.rebuild()
	r.settle()
	return r
}

// TestBarsJudgesTheFight holds the judgment of a spot the breaker holds the
// bot to, once the bot died to a monster of no spot below: the spot its stats
// clear by its margin is not barred, the one they do not is; SpotPolicy.Margin
// replaces the row's margin and earnMargin stands for none; the spot's
// Monsters, the pack the bot fights at it, replace its Mobs; and the leader's
// crew (Hooks.Crew) changes the answer.
func TestBarsJudgesTheFight(t *testing.T) {
	both := func() datapack.Spot { // easy Mobs, hard Monsters
		s := wolvesSpot()
		s.Maker, s.Monsters, s.Mobs = "both", wolvesPack, toadsPack
		return s
	}
	crew := func(r *rig) {
		own := charmodel.Profile{
			MaxHP: float64(r.w.Self.MaxHP), PAtk: float64(r.w.Self.PAtk), PAtkSpd: float64(r.w.Self.PAtkSpd),
			Accuracy: float64(r.w.Self.Accuracy), Evasion: float64(r.w.Self.Evasion), PDef: float64(r.w.Self.PDef),
		}
		r.hooks.Crew = func(time.Time) spots.Crew {
			return spots.Crew{Attackers: []charmodel.CrewAttacker{{Profile: own}}}
		}
	}
	wolves, toads, mixed := wolvesSpot(), toadsSpot(), both()
	for _, tt := range []struct {
		name    string
		sq      squire
		potions int32
		set     func(*rig) // before the Death is made
		after   func(*rig) // after
		spot    datapack.Spot
		barred  bool
	}{
		{"a spot the stats clear", squire14, 13, nil, nil, wolves, false},
		{"a spot they do not clear", squire14, 0, nil, nil, wolves, true},
		{"stats not in yet", squire{level: 14, pAtk: 7, pDef: 99, atkSpd: 0, maxHP: 520}, 13, nil, nil, wolves, true},
		{"no monster with stats", squire14, 13, nil, nil, datapack.Spot{Maker: "empty", MinLevel: 11, MaxLevel: 13}, true},
		{"SpotPolicy.Margin replaces the row's", squire14, 0, func(r *rig) { r.persona.Spots.Margin = 1.25 }, nil, wolves, false},
		{"no margin is earnMargin: clears", squire14, 0, func(r *rig) { r.persona.Spots.Margin = -1 }, nil, wolves, false},
		{"no margin is earnMargin, not zero", weak6, 12, func(r *rig) { r.persona.Spots.Margin = -1 }, nil, toads, true},
		{"the Monsters replace the Mobs", squire14, 3, nil, nil, mixed, true},
		{"the same Mobs without Monsters clear", squire14, 3, nil, nil, toads, false},
		{"alone, short of the margin", squire14, 3, nil, nil, wolves, true},
		{"with a crew attacker", squire14, 3, nil, crew, wolves, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := judgeRig(t, tt.sq, tt.potions, tt.set)
			if tt.after != nil {
				tt.after(r)
			}
			r.killedBy(boarID, boarNPC, t0)
			if !r.d.Broke(at(time.Minute)) {
				t.Fatal("the breaker does not hold after the death")
			}
			if got := r.d.Bars(&tt.spot, at(time.Minute)); got != tt.barred {
				t.Errorf("Bars = %v, want %v", got, tt.barred)
			}
		})
	}
}

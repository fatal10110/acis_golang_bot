// Package charmodel predicts what a character fights with: its final stats
// from its class, level, gear, passive and set skills and dyes, a monster's
// final stats from its template, and from both how long a fight takes and
// what a build is worth to a role.
//
// The stat pipeline and the combat formulas are the server's own
// (acis_golang/shared); the fight model written over them is the bot's. It
// knows nothing of the wire or the brain: the brain maps what UserInfo
// reports into a Profile and calibrates the model with it.
package charmodel

import (
	"time"

	"github.com/fatal10110/acis_golang/shared/skill/creaturestat"
	"github.com/fatal10110/acis_golang/shared/skill/stat"
	"github.com/fatal10110/acis_golang/shared/skill/statbonus"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Profile is a character's or a monster's final combat stats, in the units
// UserInfo reports them: critical rate in per mille, speeds as the client
// shows them.
type Profile struct {
	MaxHP, MaxMP float64
	PAtk, MAtk   float64
	// PAtkSpd is the attack speed, MAtkSpd the cast speed.
	PAtkSpd, MAtkSpd float64
	Critical         float64
	Accuracy         float64
	Evasion          float64
	PDef, MDef       float64
	RunSpeed         float64
	WeightLimit      float64
	// STR and DEX are the final base stats, which a physical skill's
	// critical (STR) and a blow's landing (DEX) roll on; 0 for a profile
	// that has none (a monster's). Calibration leaves them as modeled.
	STR, DEX int
	// BowReuse is the worn bow's reuse delay (BowReuse) before attack speed
	// scales it, which every plain shot waits after it lands
	// (swingInterval); 0 for any other weapon and a profile built without
	// the weapon. A monster's is its right hand's (Combat.BowReuse).
	// Calibration leaves it as modeled.
	BowReuse time.Duration
	// Dual is whether the worn weapon is a dual sword or dual fists
	// (DualSwing), whose swing finishes at three quarters of the attack
	// time (swingInterval); false for any other weapon and a profile built
	// without the weapon. A monster's is its right hand's (Combat.Dual).
	// Calibration leaves it as modeled.
	Dual bool
	// ReuseRate and MagicReuseRate are the reuse-rate stats (pReuse,
	// mReuse) that scale a physical and a magic skill's reuse (castPeriod),
	// BlowRate the blowRate stat that scales a blow's landing
	// (BlowLandRate); each 0 where nothing modifies it, which reads as 1.
	// UserInfo carries none of them (Unreported), and Calibration leaves
	// them as modeled.
	ReuseRate, MagicReuseRate, BlowRate float64
	// Weapon is the kind of weapon the side attacks with (WeaponKind; a
	// monster's is its right hand's, Combat.Weapon), "" for fists and for a
	// servitor. WeaponVuln is what it takes
	// from each kind, from its passives, sets and effects. Calibration
	// leaves both as modeled.
	Weapon     string
	WeaponVuln WeaponVulns
}

// rate is a multiplier stat of a Profile, 1 for one nothing modifies.
func rate(v float64) float64 {
	if v == 0 {
		return 1
	}
	return v
}

// modified is a multiplier stat's value as a Profile holds it: 0 for 1.
func modified(v float64) float64 {
	if v == 1 {
		return 0
	}
	return v
}

// Unreported reports whether a stat function of the server's stat name
// changes something of a Profile that UserInfo does not report: what a bot
// models from its skills (WithUnreported).
func Unreported(name string) bool {
	switch name {
	case stat.PReuse.Name(), stat.MagicReuseRate.Name(), stat.BlowRate.Name():
		return true
	}
	return isWeaponVuln(name)
}

// WithUnreported is p, a profile UserInfo reported, with the stats UserInfo
// does not report (Unreported) as b's model has them.
func WithUnreported(p Profile, b Build) Profile {
	m := Model(b)
	p.ReuseRate, p.MagicReuseRate, p.BlowRate = m.ReuseRate, m.MagicReuseRate, m.BlowRate
	p.Weapon, p.WeaponVuln = m.Weapon, m.WeaponVuln
	return p
}

// maxDyeStat caps what dyes add to one base stat (the server grants no
// more, henna/list.go).
const maxDyeStat = 5

// Attrs are the six base stats.
type Attrs struct {
	STR, CON, DEX, INT, WIT, MEN int
}

// Build is everything the model derives a character's profile from.
type Build struct {
	Class datapack.Class
	Level int
	// Mage selects the mystic's smaller armor penalties on P.Def (the
	// server's ClassMage; see MageClass).
	Mage bool
	// Worn are the equipped items: the weapon (rhand or lrhand), armor and
	// jewelry. An empty right hand fights with the creature defaults; pass
	// the class's fists to model them exactly.
	Worn []datapack.Item
	// Enchant is the enchant level of each of Worn, by index; an item past
	// its end is +0.
	Enchant []int
	// Expertise is the level of the Expertise skill (239): the highest item
	// grade worn without the server's grade penalty, 0 for no grade. An item
	// above it is penalized, so a build in graded gear sets it.
	Expertise int
	// Funcs are the stat functions always in force: the learned passive
	// skills' (masteries, Spellcraft) and the complete sets' skills'.
	// Functions of a condition the model cannot judge (OtherCond) are left
	// out; <using kind> conditions are judged against Worn.
	Funcs []datapack.StatFunc
	// Dyes are the base stat changes of the drawn hennas, summed; each stat
	// counts at most +5, as on the server.
	Dyes Attrs
}

// MageClass reports whether class id is of one of the four mystic lines
// (player/race.go ClassMage): its root, followed through Parent in
// classes, is 10, 25, 38 or 49.
func MageClass(classes map[int32]datapack.Class, id int32) bool {
	for range len(classes) + 1 {
		c, ok := classes[id]
		if !ok {
			return false
		}
		if c.Parent < 0 {
			return id == 10 || id == 25 || id == 38 || id == 49
		}
		id = c.Parent
	}
	return false
}

// Model derives b's profile through the server's stat pipeline
// (skill/creaturestat): the class base or the weapon's value, the armor and
// jewelry added to it, each worn item's enchant gain, the finalize step by
// base stats and level, then the passive and set skills, and the penalties of
// gear above the player's grade (b.Expertise).
func Model(b Build) Profile {
	p, _ := derive(b)
	return p
}

// derive is Model with the player it built.
func derive(b Build) (Profile, creaturestat.Plain[creaturestat.PlayerFacts]) {
	cl := b.Class
	level := max(b.Level, 1)
	pl, _, err := creaturestat.NewPlainPlayer(creaturestat.PlayerInput{
		Template: creaturestat.PlayerTemplate{
			STR: cl.STR, CON: cl.CON, DEX: cl.DEX, INT: cl.INT, WIT: cl.WIT, MEN: cl.MEN,
			PAtk: cl.PAtk, PDef: cl.PDef, MAtk: cl.MAtk, MDef: cl.MDef, RunSpeed: int(cl.RunSpeed),
		},
		Level:     level,
		MageClass: b.Mage,
		Henna: creaturestat.PlayerHenna{
			STR: min(b.Dyes.STR, maxDyeStat), CON: min(b.Dyes.CON, maxDyeStat), DEX: min(b.Dyes.DEX, maxDyeStat),
			INT: min(b.Dyes.INT, maxDyeStat), WIT: min(b.Dyes.WIT, maxDyeStat), MEN: min(b.Dyes.MEN, maxDyeStat),
		},
		Worn:   playerWorn(b.Worn, b.Enchant),
		Skills: playerSkills(b),
		// The only conditions handed over are <using kind>, which ask what
		// is worn; a situation is what lets the pipeline ask them.
		Situation: &creaturestat.PlayerSituation{},
	})
	if err != nil {
		// Unreachable: the adapters hand over no two items of one position,
		// no skill twice and no function the pipeline cannot build.
		return Profile{}, pl
	}

	c, f := pl.Chain, pl.Facts
	p := Profile{
		PAtk:        creaturestat.PlayerPAtk(c, f, nil),
		MAtk:        creaturestat.PlayerMAtk(c, f, nil, nil),
		PAtkSpd:     float64(creaturestat.PlayerAttackSpeed(c, f)),
		MAtkSpd:     float64(creaturestat.PlayerCastSpeed(c, f)),
		Critical:    creaturestat.PlayerCriticalRate(c, f, nil),
		Accuracy:    float64(creaturestat.PlayerAccuracy(c, f)),
		Evasion:     float64(creaturestat.PlayerEvasion(c, f, nil)),
		PDef:        creaturestat.PlayerPDef(c, f, nil),
		MDef:        creaturestat.PlayerMDef(c, f, nil, nil),
		RunSpeed:    creaturestat.PlayerRunSpeed(c, f),
		WeightLimit: float64(creaturestat.PlayerWeightLimit(c, f, 1, nil)),
		STR:         creaturestat.PlayerAttribute(c, f, stat.StatSTR),
		DEX:         creaturestat.PlayerAttribute(c, f, stat.StatDEX),
		BowReuse:    BowReuse(b.Worn),
		Dual:        DualSwing(b.Worn),
		// The server reads each from 1 (cast/player_actor.go ReuseRate,
		// creature/formula.go ResolveBlowInput).
		ReuseRate:      modified(creaturestat.PlayerStat(c, f, stat.PReuse, 1, nil, nil)),
		MagicReuseRate: modified(creaturestat.PlayerStat(c, f, stat.MagicReuseRate, 1, nil, nil)),
		BlowRate:       modified(creaturestat.PlayerStat(c, f, stat.BlowRate, 1, nil, nil)),
		Weapon:         WeaponKind(b.Worn),
		WeaponVuln: weaponVulns(func(s stat.Stat) float64 {
			return creaturestat.PlayerStat(c, f, s, 1, nil, nil)
		}),
	}
	// A class without a level table leaves the maximum 0, which calibrates
	// nothing; the pipeline would read it as 1.
	if base := tableAt(cl.HPTable, level); base > 0 {
		p.MaxHP = creaturestat.PlayerMaxHP(c, f, base)
	}
	if base := tableAt(cl.MPTable, level); base > 0 {
		p.MaxMP = creaturestat.PlayerMaxMP(c, f, base)
	}
	return p, pl
}

// DualSwing is whether the weapon among worn is a dual sword or dual
// fists, which swing twice in one attack (attack/controller.go DoAttack,
// the WeaponDual and WeaponDualFist case).
func DualSwing(worn []datapack.Item) bool {
	for _, it := range worn {
		if isWeapon(it) && (it.Kind == "DUAL" || it.Kind == "DUALFIST") {
			return true
		}
	}
	return false
}

// BowReuse is the reuse delay of the bow among worn, 0 when the weapon is
// not a bow: the server waits it out after a bow shot only
// (attack/controller.go DoAttack, the WeaponBow case).
func BowReuse(worn []datapack.Item) time.Duration {
	for _, it := range worn {
		if isWeapon(it) && it.Kind == "BOW" {
			return it.Reuse
		}
	}
	return 0
}

// Monster derives an NPC's final stats from its template's bases, base
// stats and level, then its passive skills (Combat.Passives), through the
// server's NPC finals (skill/creaturestat): an NPC wears no equipment
// penalties. MaxMP and WeightLimit are 0: the template's MP is not read and a
// monster carries nothing. BowReuse is the reuse of the bow in its right hand
// (Combat.BowReuse), Dual whether that hand holds a dual weapon
// (Combat.Dual). A template with a passive the pipeline cannot build, which
// the server refuses to spawn, has the zero profile. The result is memoized
// by what the pipeline reads of n (monster_memo.go), so it costs a lookup
// after its first call.
func Monster(n datapack.NPC) Profile {
	return memoProfile(n)
}

// MonsterFighter is n as a side of a fight: Monster's profile, its level,
// CON and MEN, and the multiplier stats its passives give (Fighter.Mul: its
// vulnerabilities to stun, root, poison and the rest). A template the
// pipeline cannot build has the zero profile.
func MonsterFighter(n datapack.NPC) Fighter {
	f, _, err := monster(n)
	if err != nil {
		return Fighter{}
	}
	return f
}

// monster is MonsterFighter with what it leaves out: unevaluated counts the
// passive functions under a data condition, which the model asks of no
// monster (no shipped template passive carries one).
func monster(n datapack.NPC) (p Fighter, unevaluated int, err error) {
	s := n.Combat
	m, skipped, err := creaturestat.NewPlainNPC(creaturestat.NPCInput{
		Numbers: creaturestat.NPCNumbers{
			MaxHP: s.HP, PAtk: s.PAtk, PDef: s.PDef, MAtk: s.MAtk, MDef: s.MDef,
			CritRate: s.Crit, AttackSpeed: s.AtkSpd, RunSpeed: n.RunSpeed,
		},
		Level: n.Level,
		STR:   statbonus.ClampIndex(s.STR), CON: statbonus.ClampIndex(s.CON), DEX: statbonus.ClampIndex(s.DEX),
		INT: statbonus.ClampIndex(s.INT), WIT: statbonus.ClampIndex(s.WIT), MEN: statbonus.ClampIndex(s.MEN),
		Passives: s.Passives,
	})
	if err != nil {
		return Fighter{}, 0, err
	}
	c, f := m.Chain, m.Facts
	calc := func(s stat.Stat) float64 { return creaturestat.Calc(c, s, f, 1, nil, nil) }
	out := Fighter{Level: n.Level, CON: n.Combat.CON, MEN: n.Combat.MEN, Mul: muls(calc)}
	out.Profile = Profile{
		MaxHP:      creaturestat.NPCMaxHP(c, f),
		PAtk:       creaturestat.NPCPAtk(c, f, nil),
		MAtk:       creaturestat.NPCMAtk(c, f, nil, nil),
		PAtkSpd:    float64(creaturestat.NPCAttackSpeed(c, f)),
		MAtkSpd:    float64(creaturestat.NPCMagicAttackSpeed(c, f)),
		Critical:   creaturestat.NPCCriticalRate(c, f, nil),
		Accuracy:   float64(creaturestat.NPCAccuracy(c, f)),
		Evasion:    float64(creaturestat.NPCEvasion(c, f, nil)),
		PDef:       creaturestat.NPCPDef(c, f, 1, nil),
		MDef:       creaturestat.NPCMDef(c, f, 1, nil, nil),
		RunSpeed:   float64(creaturestat.NPCRunSpeed(c, f)),
		BowReuse:   s.BowReuse,
		Dual:       s.Dual,
		Weapon:     s.Weapon,
		WeaponVuln: weaponVulns(calc),
	}
	return out, len(skipped), nil
}

func isWeapon(it datapack.Item) bool {
	return it.Type == "Weapon" && (it.BodyPart == "rhand" || it.BodyPart == "lrhand")
}

// tableAt is a class's per-level table at level, 0 past its end.
func tableAt(t []float64, level int) float64 {
	if level < 1 || level > len(t) {
		return 0
	}
	return t[level-1]
}

package datapack

import (
	"fmt"
	"slices"
	"time"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	"github.com/fatal10110/acis_golang/shared/model/item"
	"github.com/fatal10110/acis_golang/shared/model/npc"
	"github.com/fatal10110/acis_golang/shared/model/skill"
	"github.com/fatal10110/acis_golang/shared/model/spawn"
)

// NPC is what bots derive from the server's NPC template (npc.Template,
// npcs/*.xml): the part they plan with.
type NPC struct {
	ID   int32
	Name string
	// Alias is the template's alias attribute, empty when absent: what
	// names a Seven Signs dungeon gatekeeper's side (enter_catacomb1,
	// exit_necropolis2, ...).
	Alias string
	// Type is the template's instance type, such as "Monster", "RaidBoss",
	// "GrandBoss", "Folk" or "Merchant".
	Type  string
	Level int
	// Exp is the exp a kill of the NPC rewards before the server's rates,
	// the party bonus and the level falloff (the template's RewardExp).
	Exp float64
	// AggroRange is the distance at which the NPC attacks on sight; 0 means
	// it is passive.
	AggroRange int
	// RunSpeed is the template's run speed (runSpd), 1 when absent.
	RunSpeed float64
	// ClanRange is how far around it an attacked NPC calls the members of
	// its clan to join the fight (the server's makesClanCalls and
	// forEachClanMember, npc/clan.go); 0 for an NPC of no clan.
	ClanRange int
	// RightHand is the item template id in its right hand (rHand), 0 for
	// none; Load resolves it into Combat.BowReuse.
	RightHand int32
	// Combat is what the NPC fights with.
	Combat Combat
	// Undead is whether its race is undead (the server's npc.RaceUndead):
	// what a skill of datapack target UNDEAD needs of a living target
	// (handler/target/cast_rejection.go undeadCastRejection).
	Undead bool
	// CorpseTime is how long the NPC's corpse stays after death (corpseTime,
	// 7 s when absent): the window a spoiler has to sweep it.
	CorpseTime time.Duration
	// TeachTo are the class IDs a trainer teaches skills to (<teachTo
	// classes>), in file order; nil for an NPC that teaches none.
	TeachTo []int32
	// Drops are its drop categories (<drops><category>) in file order; nil
	// for an NPC that drops nothing.
	Drops []DropCategory
	// Privates are the escorts its template spawns with (<privates>
	// <private>) in file order; nil for an NPC with none. A spawnlist entry's
	// own Spawn.Privates replace them.
	Privates []Private
}

// The drop types of a template's <drops> are the server's.
type (
	// DropKind is a drop category's type attribute.
	DropKind = item.DropKind
	// DropCategory is one <category> of an NPC's <drops>: one roll of
	// Chance percent that, when it hits, yields one of Drops.
	DropCategory = item.DropCategory
	// Drop is one <drop> of a category: an item, its quantity range and
	// its chance in percent within the category.
	Drop = item.Drop
)

// The drop category types.
const (
	DropKindDrop     = item.DropNormal
	DropKindSpoil    = item.DropSpoil
	DropKindHerb     = item.DropHerb
	DropKindCurrency = item.DropCurrency
)

// Private is one <private> escort row of an NPC template or a spawnlist
// entry: the escort's template, how many of it spawn (weight) and its own
// respawn delay (0 when absent on a spawnlist entry).
type Private = spawn.Private

// Combat is an NPC template's base combat stats, at the server's defaults
// where the template leaves one out: before the server's stat pipeline
// finalizes them (hostile_stats.go defaultBuiltin: max HP by CON, P.Atk by
// STR and level, P.Def by level, attack speed and critical rate by DEX).
type Combat struct {
	HP, PAtk, PDef, MAtk, MDef float64
	// AtkSpd is the base physical attack speed, Crit the base critical rate.
	AtkSpd, Crit float64
	// STR to MEN are the six base stats.
	STR, CON, DEX, INT, WIT, MEN int
	// BowReuse is the reuse delay of the bow in the NPC's right hand, 0
	// when it holds no bow: what the server waits out after each of its
	// shots before attack speed scales it (npc/hostile_attack.go
	// WeaponReuseDelay, attack/controller.go scaledBowReuse). Load sets
	// it (armNPCs); LoadNPCs alone, with no item views, leaves it 0.
	BowReuse time.Duration
	// Dual is whether the weapon in the NPC's right hand is a dual sword or
	// dual fists, whose swing lands two hits and finishes at three quarters
	// of the attack time (npc/hostile_attack.go AttackType,
	// attack/controller.go DoAttack). Load sets it (armNPCs); LoadNPCs
	// alone leaves it false.
	Dual bool
	// Weapon is the kind (weapon_type) of the weapon in the NPC's right
	// hand, "" for none: the attack type a target's weapon vulnerability
	// meets (npc/hostile_attack.go AttackType). Load sets it (armNPCs);
	// LoadNPCs alone leaves it "".
	Weapon string
	// Passives are the template's passive skills, in its order, as the
	// server's pipeline applies them to the stats above (hostile.go
	// attachPassives, summon/live.go attachTemplatePassives); an entry the
	// skill table lacks is left out, as there. Nil for none.
	Passives []*skill.Definition
}

// armNPCs sets the Combat.Weapon of every NPC in npcs whose RightHand is a
// weapon in items, and the Combat.BowReuse or Combat.Dual of a bow or a dual
// weapon. As the server's
// resolveHeld (npc/hostile_held.go) arms an NPC only with a weapon
// template, an unknown id, or an armor or etc item, leaves it unarmed: no
// weapon kind, bow reuse or dual swing.
func armNPCs(npcs map[int32]NPC, items map[int32]Item) {
	for id, n := range npcs {
		if n.RightHand == 0 {
			continue
		}
		it, ok := items[n.RightHand]
		if !ok || it.Type != "Weapon" {
			continue
		}
		n.Combat.Weapon = it.Kind
		switch it.Kind {
		case "BOW":
			n.Combat.BowReuse = it.Reuse
		case "DUAL", "DUALFIST":
			n.Combat.Dual = true
		}
		npcs[id] = n
	}
}

// LoadNPCs reads the NPC templates under dir with the server's loader
// (sharedxml.LoadNPCTemplates) and derives an NPC from each. As on the
// server, a file that is not well-formed or a template missing or mangling a
// value the loader requires fails the load, and a drop of an item items
// lacks and a skill skills lacks are left out and reported to a
// sharedxml.OnProblem in opts. An id declared twice keeps its last
// declaration.
func LoadNPCs(dir string, items *item.Table, skills *skill.Table, opts ...sharedxml.Option) (map[int32]NPC, error) {
	templates, err := sharedxml.LoadNPCTemplates(dir, items, skills, opts...)
	if err != nil {
		return nil, fmt.Errorf("datapack: %w", err)
	}
	all := templates.All()
	npcs := make(map[int32]NPC, len(all))
	passives := make(map[skill.Ref]*skill.Definition)
	for _, t := range all {
		n := npcView(t)
		n.Combat.Passives = passiveSkills(t.Passives, skills, passives)
		npcs[int32(t.ID)] = n
	}
	return npcs, nil
}

// passiveSkills are the definitions of refs that skills holds; nil for none.
// Each is kept in kept as a copy of its own: a pointer into the table would
// hold every definition of it in memory, and the table is not kept.
func passiveSkills(refs []skill.Ref, skills *skill.Table, kept map[skill.Ref]*skill.Definition) []*skill.Definition {
	if len(refs) == 0 || skills == nil {
		return nil
	}
	out := make([]*skill.Definition, 0, len(refs))
	for _, ref := range refs {
		c, ok := kept[ref]
		if !ok {
			def, found := skills.Definition(ref)
			if !found {
				continue
			}
			own := *def
			c, kept[ref] = &own, &own
		}
		out = append(out, c)
	}
	return slices.Clip(out)
}

// npcView derives the NPC of one template. Combat.BowReuse and Combat.Dual
// need the item views: armNPCs sets them.
func npcView(t *npc.Template) NPC {
	n := NPC{
		ID:         int32(t.ID),
		Name:       t.Name,
		Alias:      t.Alias,
		Type:       t.Type,
		Level:      t.Level,
		Exp:        t.RewardExp,
		AggroRange: t.AggroRange,
		RunSpeed:   t.RunSpeed,
		ClanRange:  t.ClanRange,
		Combat: Combat{
			HP: t.HPMax, PAtk: t.PAtk, PDef: t.PDef, MAtk: t.MAtk, MDef: t.MDef,
			AtkSpd: t.AtkSpd, Crit: t.CritRate,
			STR: t.STR, CON: t.CON, DEX: t.DEX, INT: t.INT, WIT: t.WIT, MEN: t.MEN,
		},
		Undead:     t.Race == npc.RaceUndead,
		CorpseTime: time.Duration(t.CorpseTime) * time.Second,
		Drops:      t.Drops,
	}
	// An id no item can have arms nothing, as on the server.
	if hand := int32(t.RightHand); int(hand) == t.RightHand {
		n.RightHand = hand
	}
	for _, id := range t.TeachTo {
		n.TeachTo = append(n.TeachTo, int32(id))
	}
	for _, p := range t.Privates {
		n.Privates = append(n.Privates, Private{NPCID: int32(p.NpcID), Weight: p.Weight, RespawnDelay: p.RespawnDelay})
	}
	return n
}
